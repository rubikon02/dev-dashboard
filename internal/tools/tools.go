package tools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"dev-dashboard/internal/gitops"
	"dev-dashboard/internal/sysproc"
	"dev-dashboard/internal/types"
)

var (
	ghAccountRe = regexp.MustCompile(`(?i)Logged in to github\.com account\s+([^\s(]+)`)
	ghScopesRe  = regexp.MustCompile(`(?i)Token scopes:\s*(.+)`)
	scopeTokRe  = regexp.MustCompile(`'([^']+)'`)
)

// DetectEnvironmentStatus probes git, gh CLI, and supported AI CLIs concurrently.
func DetectEnvironmentStatus(ctx context.Context, preferredAI, customAICmd string) types.EnvironmentStatus {
	var (
		gitStatus    types.ToolStatus
		ghStatus     types.ToolStatus
		geminiStatus types.ToolStatus
		claudeStatus types.ToolStatus
		codexStatus  types.ToolStatus
		wg           sync.WaitGroup
	)

	wg.Add(5)
	go func() {
		defer wg.Done()
		gitStatus = probeGit(ctx)
	}()
	go func() {
		defer wg.Done()
		ghStatus = probeGH(ctx)
	}()
	go func() {
		defer wg.Done()
		geminiStatus = probeAICLI(ctx, "gemini", "Gemini CLI", aiCLICandidates("gemini"))
	}()
	go func() {
		defer wg.Done()
		claudeStatus = probeAICLI(ctx, "claude", "Claude Code", aiCLICandidates("claude"))
	}()
	go func() {
		defer wg.Done()
		codexStatus = probeAICLI(ctx, "codex", "Codex CLI", aiCLICandidates("codex"))
	}()
	wg.Wait()

	toolList := []types.ToolStatus{gitStatus, ghStatus, geminiStatus, claudeStatus, codexStatus}
	activeAI := SelectActiveAICLI(preferredAI, customAICmd, toolList)
	hasRepoScope := false
	for _, sc := range ghStatus.Scopes {
		if sc == "repo" || sc == "public_repo" {
			hasRepoScope = true
			break
		}
	}

	return types.EnvironmentStatus{
		Tools:              toolList,
		ActiveAICLI:        activeAI,
		GitHubReady:        ghStatus.Ready,
		GitHubUser:         ghStatus.Account,
		GitHubHasRepoScope: hasRepoScope,
	}
}

// SelectActiveAICLI resolves which AI CLI should be used based on preference and detected tools.
func SelectActiveAICLI(preferred, customCmd string, list []types.ToolStatus) string {
	pref := strings.ToLower(strings.TrimSpace(preferred))
	if pref == "custom" && strings.TrimSpace(customCmd) != "" {
		return "custom"
	}
	installed := map[string]bool{}
	for _, t := range list {
		if t.Kind == "ai" && t.Installed {
			installed[t.ID] = true
		}
	}
	if pref != "" && pref != "auto" && installed[pref] {
		return pref
	}
	for _, id := range []string{"gemini", "claude", "codex"} {
		if installed[id] {
			return id
		}
	}
	return ""
}

// ParseGHAuthStatus extracts account name and token scopes from `gh auth status` output.
func ParseGHAuthStatus(out string) (account string, scopes []string) {
	scopes = make([]string, 0)
	if m := ghAccountRe.FindStringSubmatch(out); len(m) > 1 {
		account = strings.TrimSpace(m[1])
	}
	if m := ghScopesRe.FindStringSubmatch(out); len(m) > 1 {
		for _, sm := range scopeTokRe.FindAllStringSubmatch(m[1], -1) {
			if len(sm) > 1 && strings.TrimSpace(sm[1]) != "" {
				scopes = append(scopes, strings.TrimSpace(sm[1]))
			}
		}
	}
	return account, scopes
}

// CleanMarkdownOutput removes accidental outer markdown fences around generated README output.
func CleanMarkdownOutput(s string) string {
	t := strings.TrimSpace(s)
	if strings.HasPrefix(t, "```") {
		nl := strings.IndexByte(t, '\n')
		if nl > 0 {
			header := strings.ToLower(strings.TrimSpace(t[3:nl]))
			if header == "" || header == "markdown" || header == "md" {
				body := strings.TrimSpace(t[nl+1:])
				if strings.HasSuffix(body, "```") {
					body = strings.TrimSpace(strings.TrimSuffix(body, "```"))
					return body + "\n"
				}
			}
		}
	}
	if t == "" {
		return ""
	}
	return t + "\n"
}

// RunAICLI executes the chosen AI CLI in headless read-only mode, piping prompt via stdin.
func RunAICLI(ctx context.Context, preferredAI, customCmd, workDir, prompt string) (string, string, error) {
	status := DetectEnvironmentStatus(ctx, preferredAI, customCmd)
	selected := status.ActiveAICLI
	if selected == "" {
		return "", "", errors.New("no AI CLI detected (install Gemini CLI, Claude Code, or Codex CLI, or configure a custom command in Settings)")
	}

	var binPath string
	var args []string
	useStdin := true

	switch selected {
	case "gemini":
		binPath = findBin("gemini", aiCLICandidates("gemini"))
		if binPath == "" {
			return "", selected, errors.New("gemini CLI not found")
		}
		args = []string{
			"-p", "Follow the instructions provided on stdin and output ONLY the final README.md Markdown.",
			"--approval-mode", "plan",
			"--output-format", "text",
		}
	case "claude":
		binPath = findBin("claude", aiCLICandidates("claude"))
		if binPath == "" {
			return "", selected, errors.New("claude CLI not found")
		}
		args = []string{
			"-p", "Follow the instructions provided on stdin and output ONLY the final README.md Markdown.",
			"--output-format", "text",
		}
	case "codex":
		binPath = findBin("codex", aiCLICandidates("codex"))
		if binPath == "" {
			return "", selected, errors.New("codex CLI not found")
		}
		args = []string{"exec", "-"}
	case "custom":
		parts := strings.Fields(strings.TrimSpace(customCmd))
		if len(parts) == 0 {
			return "", selected, errors.New("custom AI CLI command is empty")
		}
		binPath = parts[0]
		for _, a := range parts[1:] {
			if strings.Contains(a, "{prompt}") {
				a = strings.ReplaceAll(a, "{prompt}", prompt)
				useStdin = false
			}
			args = append(args, a)
		}
	default:
		return "", selected, fmt.Errorf("unsupported AI CLI %q", selected)
	}

	cctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()

	cmd := buildHiddenCommand(cctx, binPath, args...)
	if workDir != "" {
		if info, err := os.Stat(workDir); err == nil && info.IsDir() {
			cmd.Dir = workDir
		}
	}
	if useStdin {
		cmd.Stdin = strings.NewReader(prompt)
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg == "" {
			msg = err.Error()
		}
		if len(msg) > 400 {
			msg = msg[:400] + "..."
		}
		return "", selected, fmt.Errorf("%s failed: %s", selected, msg)
	}

	cleaned := CleanMarkdownOutput(stdout.String())
	if strings.TrimSpace(cleaned) == "" {
		return "", selected, fmt.Errorf("%s returned empty output", selected)
	}
	return cleaned, selected, nil
}

func probeGit(ctx context.Context) types.ToolStatus {
	ts := types.ToolStatus{
		ID:     "git",
		Name:   "Git",
		Kind:   "vcs",
		Scopes: []string{},
	}
	bin, err := exec.LookPath("git")
	if err != nil {
		ts.Detail = "Install Git for Windows to enable repository tracking and backups."
		return ts
	}
	ts.Installed = true
	ts.Path = bin
	if out, err := runProbe(ctx, bin, "--version"); err == nil {
		ts.Version = firstLine(out)
	}
	nameOut, _ := runProbe(ctx, bin, "config", "--global", "user.name")
	emailOut, _ := runProbe(ctx, bin, "config", "--global", "user.email")
	name := strings.TrimSpace(nameOut)
	email := strings.TrimSpace(emailOut)
	if name != "" || email != "" {
		if email != "" {
			ts.Account = fmt.Sprintf("%s <%s>", name, email)
		} else {
			ts.Account = name
		}
		ts.Ready = true
	} else {
		ts.Ready = true
		ts.Detail = "Global git user.name / user.email not set."
	}
	return ts
}

func probeGH(ctx context.Context) types.ToolStatus {
	ts := types.ToolStatus{
		ID:     "gh",
		Name:   "GitHub CLI (gh)",
		Kind:   "github",
		Scopes: []string{},
	}
	bin := gitops.FindGH()
	if bin == "" {
		ts.Detail = "Install GitHub CLI (winget install GitHub.cli) and run `gh auth login`."
		return ts
	}
	ts.Installed = true
	ts.Path = bin
	if out, err := runProbe(ctx, bin, "--version"); err == nil {
		ts.Version = firstLine(out)
	}
	out, err := runProbeCombined(ctx, bin, "auth", "status")
	account, scopes := ParseGHAuthStatus(out)
	ts.Account = account
	ts.Scopes = scopes
	if err == nil && account != "" {
		ts.Ready = true
		hasRepo := false
		for _, sc := range scopes {
			if sc == "repo" || sc == "public_repo" {
				hasRepo = true
				break
			}
		}
		if !hasRepo {
			ts.Detail = "Missing 'repo' scope — run `gh auth refresh -s repo`."
		}
	} else {
		ts.Detail = "Not authenticated — run `gh auth login` in terminal."
	}
	return ts
}

func probeAICLI(ctx context.Context, id, name string, fallbacks []string) types.ToolStatus {
	ts := types.ToolStatus{
		ID:     id,
		Name:   name,
		Kind:   "ai",
		Scopes: []string{},
	}
	bin := findBin(id, fallbacks)
	if bin == "" {
		ts.Detail = fmt.Sprintf("%s not found on PATH.", name)
		return ts
	}
	ts.Installed = true
	ts.Ready = true
	ts.Path = bin
	if out, err := runProbe(ctx, bin, "--version"); err == nil {
		ts.Version = firstLine(out)
	}
	return ts
}

func findBin(name string, fallbacks []string) string {
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	for _, f := range fallbacks {
		if f == "" {
			continue
		}
		if _, err := os.Stat(f); err == nil {
			return f
		}
	}
	return ""
}

func aiCLICandidates(name string) []string {
	home, _ := os.UserHomeDir()
	var out []string
	if appData := os.Getenv("APPDATA"); appData != "" {
		out = append(out, filepath.Join(appData, "npm", name+".cmd"))
	}
	if localApp := os.Getenv("LOCALAPPDATA"); localApp != "" {
		out = append(out,
			filepath.Join(localApp, "Programs", name, name+".exe"),
			filepath.Join(localApp, "pnpm", name+".cmd"),
		)
	}
	if home != "" {
		out = append(out,
			filepath.Join(home, ".local", "bin", name),
			filepath.Join(home, ".local", "bin", name+".exe"),
			filepath.Join(home, ".npm-global", "bin", name),
			filepath.Join(home, ".bun", "bin", name),
			filepath.Join(home, ".volta", "bin", name),
			filepath.Join(home, ".local", "share", "mise", "shims", name),
		)
		// Also probe ~/.nvm/versions/node/*/bin/<name>
		if matches, err := filepath.Glob(filepath.Join(home, ".nvm", "versions", "node", "*", "bin", name)); err == nil {
			out = append(out, matches...)
		}
	}
	// macOS / Linux common install prefixes
	out = append(out,
		"/opt/homebrew/bin/"+name,
		"/usr/local/bin/"+name,
	)
	return out
}

func buildHiddenCommand(ctx context.Context, bin string, args ...string) *exec.Cmd {
	ext := strings.ToLower(filepath.Ext(bin))
	var cmd *exec.Cmd
	if ext == ".cmd" || ext == ".bat" {
		cmdArgs := append([]string{"/c", bin}, args...)
		cmd = exec.CommandContext(ctx, "cmd.exe", cmdArgs...)
	} else {
		cmd = exec.CommandContext(ctx, bin, args...)
	}
	sysproc.HideWindow(cmd)
	return cmd
}

func runProbe(ctx context.Context, bin string, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := buildHiddenCommand(cctx, bin, args...)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	err := cmd.Run()
	return stdout.String(), err
}

func runProbeCombined(ctx context.Context, bin string, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := buildHiddenCommand(cctx, bin, args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func firstLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			return t
		}
	}
	return ""
}
