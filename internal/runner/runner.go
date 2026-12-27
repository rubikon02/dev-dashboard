package runner

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"dev-dashboard/internal/config"
	"dev-dashboard/internal/sysproc"
	"dev-dashboard/internal/types"
)

var (
	urlDetectRe    = regexp.MustCompile(`https?://(?:localhost|127\.0\.0\.1|\[::1\]|0\.0\.0\.0):\d{2,5}(?:/[^\s"'<>]*)?`)
	htmlCommentRe  = regexp.MustCompile(`<!--[\s\S]*?-->`)
	htmlTitleRe    = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	whitespaceRe   = regexp.MustCompile(`\s+`)
)

var systemProcessNames = map[string]bool{
	"svchost.exe":               true,
	"vmms.exe":                  true,
	"spoolsv.exe":               true,
	"onedrive.sync.service.exe": true,
	"tailscaled.exe":            true,
	"system":                    true,
	"lsass.exe":                 true,
	"services.exe":              true,
	"wininit.exe":               true,
}

var chainStopNames = map[string]bool{
	"explorer.exe": true,
	"services.exe": true,
	"svchost.exe":  true,
	"wininit.exe":  true,
}

type procMeta struct {
	PID            int
	PPID           int
	Name           string
	ExecutablePath string
	CommandLine    string
}

// DetectScripts discovers runnable dev/build/test scripts in projectPath (or immediate subfolder).
func DetectScripts(projectPath string) []types.RunnableScript {
	clean := filepath.Clean(projectPath)
	scripts := make([]types.RunnableScript, 0)

	// 1. Wails
	if fileExists(filepath.Join(clean, "wails.json")) {
		scripts = append(scripts, types.RunnableScript{
			ID:      "wails:dev",
			Name:    "wails dev",
			Command: "wails dev",
			Source:  "wails",
		})
	}

	// 2. Docker Compose
	if fileExists(filepath.Join(clean, "docker-compose.yml")) || fileExists(filepath.Join(clean, "docker-compose.yaml")) {
		scripts = append(scripts,
			types.RunnableScript{ID: "docker:up", Name: "docker compose up", Command: "docker compose up", Source: "docker"},
			types.RunnableScript{ID: "docker:down", Name: "docker compose down", Command: "docker compose down", Source: "docker"},
		)
	}

	// 3. package.json scripts
	if pkgDir := findPkgDir(clean); pkgDir != "" {
		pm := detectPM(pkgDir)
		if data, err := os.ReadFile(filepath.Join(pkgDir, "package.json")); err == nil && len(data) < 512*1024 {
			var pkg struct {
				Scripts map[string]string `json:"scripts"`
			}
			if json.Unmarshal(data, &pkg) == nil {
				priority := []string{"dev", "start", "preview", "build", "test", "lint"}
				seen := map[string]bool{}
				addScript := func(name string) {
					cmdStr, ok := pkg.Scripts[name]
					if !ok || seen[name] {
						return
					}
					seen[name] = true
					relPrefix := ""
					if pkgDir != clean {
						if rel, err := filepath.Rel(clean, pkgDir); err == nil && rel != "." {
							relPrefix = `cd /d "` + rel + `" && `
						}
					}
					scripts = append(scripts, types.RunnableScript{
						ID:      "node:" + name,
						Name:    pm + " run " + name,
						Command: relPrefix + pm + " run " + name + "  # " + cmdStr,
						Source:  pm,
					})
				}
				for _, pName := range priority {
					addScript(pName)
				}
				var rest []string
				for k := range pkg.Scripts {
					if !seen[k] {
						rest = append(rest, k)
					}
				}
				sort.Strings(rest)
				for _, k := range rest {
					addScript(k)
				}
			}
		}
	}

	// 4. Go module
	if fileExists(filepath.Join(clean, "go.mod")) && fileExists(filepath.Join(clean, "main.go")) {
		scripts = append(scripts, types.RunnableScript{
			ID:      "go:run",
			Name:    "go run .",
			Command: "go run .",
			Source:  "go",
		})
	}

	return scripts
}

type managedProcess struct {
	mu   sync.Mutex
	info types.RunningProcessInfo
	cmd  *exec.Cmd
}

// Manager supervises dev server / script child processes launched from Dev Dashboard.
type Manager struct {
	mu     sync.RWMutex
	procs  map[string]*managedProcess // key: normalized projectPath
	emitFn func(types.RunningProcessInfo)
}

// NewManager creates a process Manager.
func NewManager(emitFn func(types.RunningProcessInfo)) *Manager {
	return &Manager{
		procs:  map[string]*managedProcess{},
		emitFn: emitFn,
	}
}

// ListRunning returns snapshots of all tracked processes (running or recently stopped).
func (m *Manager) ListRunning() []types.RunningProcessInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]types.RunningProcessInfo, 0, len(m.procs))
	for _, mp := range m.procs {
		mp.mu.Lock()
		cp := mp.info
		cp.RecentLines = append([]string(nil), mp.info.RecentLines...)
		mp.mu.Unlock()
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].StartedAt > out[j].StartedAt
	})
	return out
}

// StartScript runs a detected script in projectPath and streams logs + detected localhost URLs.
func (m *Manager) StartScript(projectPath, scriptID string) (types.RunningProcessInfo, error) {
	clean := filepath.Clean(projectPath)
	norm := config.NormalizePath(clean)

	scripts := DetectScripts(clean)
	var chosen *types.RunnableScript
	for i := range scripts {
		if scripts[i].ID == scriptID {
			chosen = &scripts[i]
			break
		}
	}
	if chosen == nil {
		return types.RunningProcessInfo{}, fmt.Errorf("script %q not found in %s", scriptID, clean)
	}

	// Stop existing process for same project first
	_ = m.StopProject(clean)

	execCmdStr := chosen.Command
	if idx := strings.Index(execCmdStr, "  # "); idx >= 0 {
		execCmdStr = execCmdStr[:idx]
	}

	cmd := buildShellCommand(execCmdStr)
	cmd.Dir = clean
	sysproc.HideWindow(cmd)
	cmd.Env = append(os.Environ(), "FORCE_COLOR=0", "NO_COLOR=1")

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return types.RunningProcessInfo{}, err
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return types.RunningProcessInfo{}, err
	}

	if err := cmd.Start(); err != nil {
		return types.RunningProcessInfo{}, err
	}

	mp := &managedProcess{
		cmd: cmd,
		info: types.RunningProcessInfo{
			ProjectPath: clean,
			ProjectName: filepath.Base(clean),
			ScriptID:    chosen.ID,
			ScriptName:  chosen.Name,
			Command:     execCmdStr,
			PID:         cmd.Process.Pid,
			Status:      "running",
			RecentLines: []string{},
			StartedAt:   time.Now().Format(time.RFC3339),
		},
	}

	m.mu.Lock()
	m.procs[norm] = mp
	m.mu.Unlock()

	m.emitSnapshot(mp)

	var pipeWg sync.WaitGroup
	pipeWg.Add(2)
	readStream := func(r io.Reader) {
		defer pipeWg.Done()
		sc := bufio.NewScanner(r)
		buf := make([]byte, 0, 64*1024)
		sc.Buffer(buf, 256*1024)
		for sc.Scan() {
			line := sc.Text()
			mp.mu.Lock()
			mp.info.RecentLines = append(mp.info.RecentLines, line)
			if len(mp.info.RecentLines) > 200 {
				mp.info.RecentLines = mp.info.RecentLines[len(mp.info.RecentLines)-200:]
			}
			if mp.info.DetectedURL == "" {
				if found := urlDetectRe.FindString(line); found != "" {
					found = strings.ReplaceAll(found, "0.0.0.0", "localhost")
					found = strings.ReplaceAll(found, "[::1]", "localhost")
					mp.info.DetectedURL = found
				}
			}
			mp.mu.Unlock()
			m.emitSnapshot(mp)
		}
	}

	go readStream(stdoutPipe)
	go readStream(stderrPipe)

	go func() {
		pipeWg.Wait()
		waitErr := cmd.Wait()
		mp.mu.Lock()
		if mp.info.Status == "running" {
			if waitErr != nil {
				mp.info.Status = "error"
				mp.info.ExitError = waitErr.Error()
			} else {
				mp.info.Status = "stopped"
			}
		}
		mp.mu.Unlock()
		m.emitSnapshot(mp)
	}()

	mp.mu.Lock()
	snap := mp.info
	mp.mu.Unlock()
	return snap, nil
}

// StopProject kills the running process tree for projectPath via `taskkill /F /T /PID`.
func (m *Manager) StopProject(projectPath string) error {
	norm := config.NormalizePath(projectPath)
	m.mu.RLock()
	mp := m.procs[norm]
	m.mu.RUnlock()
	if mp == nil {
		return nil
	}
	mp.mu.Lock()
	pid := mp.info.PID
	wasRunning := mp.info.Status == "running"
	mp.info.Status = "stopped"
	mp.mu.Unlock()

	if wasRunning && pid > 0 {
		_ = KillPID(pid)
	}
	m.emitSnapshot(mp)
	return nil
}

// StopAll stops all running managed child processes cleanly on shutdown.
func (m *Manager) StopAll() {
	m.mu.RLock()
	paths := make([]string, 0, len(m.procs))
	for _, mp := range m.procs {
		paths = append(paths, mp.info.ProjectPath)
	}
	m.mu.RUnlock()
	for _, p := range paths {
		_ = m.StopProject(p)
	}
}

func (m *Manager) emitSnapshot(mp *managedProcess) {
	if m.emitFn == nil {
		return
	}
	mp.mu.Lock()
	cp := mp.info
	cp.RecentLines = append([]string(nil), mp.info.RecentLines...)
	mp.mu.Unlock()
	m.emitFn(cp)
}

// ListActiveDevPorts discovers listening localhost TCP ports, resolves owning processes/projects,
// and classifies them into web/api/tcp/system via fast HTTP probing.
func ListActiveDevPorts(ctx context.Context, projects []types.Project, rootDirs []string) ([]types.ListeningPort, error) {
	cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	rawPorts, err := listRawListeningPorts(cctx)
	if err != nil {
		return []types.ListeningPort{}, err
	}

	procTable := resolveProcessTable(cctx)
	seen := map[string]bool{}
	ports := make([]types.ListeningPort, 0, len(rawPorts))

	for _, rp := range rawPorts {
		key := fmt.Sprintf("%d:%d", rp.port, rp.pid)
		if seen[key] {
			continue
		}
		seen[key] = true

		pm := procTable[rp.pid]
		procName := pm.Name
		if procName == "" {
			procName = rp.fallbackName
		}
		if procName == "" {
			procName = fmt.Sprintf("PID %d", rp.pid)
		}
		projName, projPath := matchProjectFromProcessChain(rp.pid, procTable, projects, rootDirs)
		cmdLine := pm.CommandLine
		if len(cmdLine) > 260 {
			cmdLine = cmdLine[:260] + "…"
		}

		ports = append(ports, types.ListeningPort{
			Port:        rp.port,
			Address:     rp.address,
			PID:         rp.pid,
			ProcessName: procName,
			URL:         fmt.Sprintf("http://localhost:%d", rp.port),
			Kind:        "tcp",
			ProjectName: projName,
			ProjectPath: projPath,
			Executable:  pm.ExecutablePath,
			CommandLine: cmdLine,
		})
	}

	// Parallel HTTP/HTML probing with bounded concurrency
	client := &http.Client{Timeout: 400 * time.Millisecond}
	sem := make(chan struct{}, 10)
	var wg sync.WaitGroup
	for i := range ports {
		lowerName := strings.ToLower(ports[i].ProcessName)
		if systemProcessNames[lowerName] {
			ports[i].Kind = "system"
			continue
		}
		lowerCmd := strings.ToLower(ports[i].CommandLine)
		if (lowerName == "chrome.exe" || lowerName == "msedge.exe") && strings.Contains(lowerCmd, "--remote-debugging-port") {
			ports[i].Kind = "api"
			ports[i].PageTitle = "DevTools Protocol"
			continue
		}

		wg.Add(1)
		sem <- struct{}{}
		go func(idx int) {
			defer wg.Done()
			defer func() { <-sem }()
			probeListeningPort(cctx, client, &ports[idx])
		}(i)
	}
	wg.Wait()

	kindRank := func(k string) int {
		switch k {
		case "web":
			return 0
		case "api":
			return 1
		case "tcp":
			return 2
		case "system":
			return 3
		default:
			return 4
		}
	}
	sort.Slice(ports, func(i, j int) bool {
		ri, rj := kindRank(ports[i].Kind), kindRank(ports[j].Kind)
		if ri != rj {
			return ri < rj
		}
		hi, hj := ports[i].ProjectPath != "", ports[j].ProjectPath != ""
		if hi != hj {
			return hi
		}
		return ports[i].Port < ports[j].Port
	})
	return ports, nil
}

func probeListeningPort(ctx context.Context, client *http.Client, lp *types.ListeningPort) {
	urls := []string{fmt.Sprintf("http://127.0.0.1:%d/", lp.Port)}
	if strings.Contains(lp.Address, "::1") {
		urls = append(urls, fmt.Sprintf("http://[::1]:%d/", lp.Port))
	}

	var lastErr error
	for _, u := range urls {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("User-Agent", "DevDashboard/1.0")
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		ct := resp.Header.Get("Content-Type")
		bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
		_ = resp.Body.Close()

		lp.HTTPStatus = resp.StatusCode
		if semi := strings.Index(ct, ";"); semi >= 0 {
			lp.ContentType = strings.TrimSpace(ct[:semi])
		} else {
			lp.ContentType = strings.TrimSpace(ct)
		}
		lp.Kind = classifyHTTPProbe(resp.StatusCode, ct, nil)
		if lp.Kind == "web" {
			lp.PageTitle = extractHTMLTitle(string(bodyBytes))
		}
		return
	}
	lp.Kind = classifyHTTPProbe(0, "", lastErr)
}

func classifyHTTPProbe(status int, contentType string, err error) string {
	if err != nil {
		return "tcp"
	}
	ct := strings.ToLower(contentType)
	if (strings.Contains(ct, "text/html") || strings.Contains(ct, "application/xhtml")) && status < 500 {
		return "web"
	}
	return "api"
}

func extractHTMLTitle(body string) string {
	if body == "" {
		return ""
	}
	cleaned := htmlCommentRe.ReplaceAllString(body, "")
	m := htmlTitleRe.FindStringSubmatch(cleaned)
	if len(m) < 2 {
		return ""
	}
	title := html.UnescapeString(m[1])
	title = strings.TrimSpace(whitespaceRe.ReplaceAllString(title, " "))
	runes := []rune(title)
	if len(runes) > 64 {
		return string(runes[:64]) + "…"
	}
	return title
}

type rawListeningPort struct {
	port         int
	address      string
	pid          int
	fallbackName string
}

func normalizeForMatch(s string) string {
	return strings.ToLower(strings.ReplaceAll(s, "/", `\`))
}

func containsPathWithBoundary(haystack, needle string) bool {
	if needle == "" || haystack == "" {
		return false
	}
	idx := 0
	for {
		pos := strings.Index(haystack[idx:], needle)
		if pos < 0 {
			return false
		}
		end := idx + pos + len(needle)
		if end == len(haystack) {
			return true
		}
		ch := haystack[end]
		if ch == '\\' || ch == '"' || ch == '\'' || ch == ' ' || ch == '\t' || ch == ',' || ch == ';' || ch == ')' {
			return true
		}
		idx += pos + 1
	}
}

func matchProjectFromProcessChain(pid int, procs map[int]procMeta, projects []types.Project, rootDirs []string) (string, string) {
	type normProj struct {
		name string
		path string
		norm string
	}
	sortedProjects := make([]normProj, 0, len(projects))
	for _, p := range projects {
		if p.Path == "" {
			continue
		}
		clean := filepath.Clean(p.Path)
		sortedProjects = append(sortedProjects, normProj{
			name: p.Name,
			path: clean,
			norm: strings.TrimRight(normalizeForMatch(clean), `\`),
		})
	}
	sort.Slice(sortedProjects, func(i, j int) bool {
		return len(sortedProjects[i].norm) > len(sortedProjects[j].norm)
	})

	normRoots := make([]struct {
		raw  string
		norm string
	}, 0, len(rootDirs))
	for _, r := range rootDirs {
		if strings.TrimSpace(r) == "" {
			continue
		}
		clean := strings.TrimRight(filepath.Clean(r), `\`)
		normRoots = append(normRoots, struct {
			raw  string
			norm string
		}{raw: clean, norm: strings.ToLower(strings.ReplaceAll(clean, "/", `\`)) + `\`})
	}

	curPID := pid
	for hop := 0; hop < 5 && curPID > 4; hop++ {
		pm, ok := procs[curPID]
		if !ok {
			break
		}
		if hop > 0 && chainStopNames[strings.ToLower(pm.Name)] {
			break
		}
		exeNorm := normalizeForMatch(pm.ExecutablePath)
		cmdNorm := normalizeForMatch(pm.CommandLine)

		// 1. Check known scanned projects (longest prefix wins)
		for _, sp := range sortedProjects {
			if containsPathWithBoundary(exeNorm, sp.norm) || containsPathWithBoundary(cmdNorm, sp.norm) {
				return sp.name, sp.path
			}
		}

		// 2. Fallback: extract `<rootDir>\<folder>` directly
		for _, nr := range normRoots {
			for _, src := range []string{exeNorm, cmdNorm} {
				pos := strings.Index(src, nr.norm)
				if pos < 0 {
					continue
				}
				rest := src[pos+len(nr.norm):]
				sep := strings.IndexAny(rest, `\"' `)
				if sep < 0 {
					sep = len(rest)
				}
				folder := strings.TrimSpace(rest[:sep])
				if folder != "" {
					// Preserve original casing from raw string when possible
					rawSrc := pm.ExecutablePath
					if src == cmdNorm {
						rawSrc = pm.CommandLine
					}
					rawNorm := strings.ReplaceAll(rawSrc, "/", `\`)
					if pos+len(nr.norm)+len(folder) <= len(rawNorm) {
						origFolder := rawNorm[pos+len(nr.norm) : pos+len(nr.norm)+len(folder)]
						return origFolder, filepath.Join(nr.raw, origFolder)
					}
					return folder, filepath.Join(nr.raw, folder)
				}
			}
		}

		if pm.PPID == curPID {
			break
		}
		curPID = pm.PPID
	}
	return "", ""
}

func findPkgDir(root string) string {
	if fileExists(filepath.Join(root, "package.json")) {
		return root
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		n := strings.ToLower(e.Name())
		if n == ".git" || n == "node_modules" || n == ".next" || n == "dist" {
			continue
		}
		sub := filepath.Join(root, e.Name())
		if fileExists(filepath.Join(sub, "package.json")) {
			return sub
		}
	}
	return ""
}

func detectPM(dir string) string {
	if fileExists(filepath.Join(dir, "pnpm-lock.yaml")) {
		return "pnpm"
	}
	if fileExists(filepath.Join(dir, "bun.lockb")) || fileExists(filepath.Join(dir, "bun.lock")) {
		return "bun"
	}
	if fileExists(filepath.Join(dir, "yarn.lock")) {
		return "yarn"
	}
	return "npm"
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}
