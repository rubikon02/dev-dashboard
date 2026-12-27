package gitops

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"dev-dashboard/internal/sysproc"
	"dev-dashboard/internal/types"
)

// GetWorkingChanges returns modified, staged, and untracked files for a git repository.
func GetWorkingChanges(ctx context.Context, repoPath string) ([]types.WorkingChange, error) {
	out, err := runGit(ctx, 5*time.Second, repoPath, "status", "--porcelain", "--untracked-files=normal")
	if err != nil {
		return nil, err
	}
	changes := make([]types.WorkingChange, 0)
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		line := sc.Text()
		if len(line) < 4 {
			continue
		}
		xy := line[:2]
		filePath := strings.TrimSpace(line[3:])
		filePath = strings.Trim(filePath, `"`)
		changes = append(changes, types.WorkingChange{
			Code:   strings.TrimSpace(xy),
			Path:   filePath,
			Staged: xy[0] != ' ' && xy[0] != '?',
		})
	}
	return changes, nil
}

// QuickCommitAndPush stages changes (if stageAll), commits with message, and pushes to remote.
func QuickCommitAndPush(ctx context.Context, repoPath, message string, stageAll bool, githubUsername string) (types.GitInfo, error) {
	if stageAll {
		if _, err := runGit(ctx, 15*time.Second, repoPath, "add", "-A"); err != nil {
			return InspectRepo(ctx, repoPath, githubUsername), fmt.Errorf("git add failed: %w", err)
		}
	}

	// Only commit if there are staged changes
	if _, diffErr := runGit(ctx, 5*time.Second, repoPath, "diff", "--cached", "--quiet"); diffErr != nil {
		msg := strings.TrimSpace(message)
		if msg == "" {
			msg = "chore: backup local changes"
		}
		if _, err := runGit(ctx, 15*time.Second, repoPath, "commit", "-m", msg); err != nil {
			return InspectRepo(ctx, repoPath, githubUsername), fmt.Errorf("git commit failed: %w", err)
		}
	}

	return PushOnly(ctx, repoPath, githubUsername)
}

// PushOnly pushes current branch (setting upstream if needed) and refreshes GitInfo.
func PushOnly(ctx context.Context, repoPath, githubUsername string) (types.GitInfo, error) {
	cur := InspectRepo(ctx, repoPath, githubUsername)
	if !cur.HasGit {
		return cur, errors.New("not a git repository")
	}
	if !cur.HasRemote {
		return cur, errors.New("no remote origin configured")
	}
	var pushErr error
	if cur.Upstream == "" && cur.CurrentBranch != "" && !cur.IsDetachedHead {
		_, pushErr = runGit(ctx, 45*time.Second, repoPath, "push", "-u", cur.RemoteName, cur.CurrentBranch)
	} else {
		_, pushErr = runGit(ctx, 45*time.Second, repoPath, "push")
	}
	updated := InspectRepo(ctx, repoPath, githubUsername)
	return updated, pushErr
}

// InitGitRepo runs `git init -b main` in projectPath.
func InitGitRepo(ctx context.Context, projectPath, githubUsername string) (types.GitInfo, error) {
	if _, err := runGit(ctx, 5*time.Second, projectPath, "init", "-b", "main"); err != nil {
		return InspectRepo(ctx, projectPath, githubUsername), err
	}
	return InspectRepo(ctx, projectPath, githubUsername), nil
}

// FindGH locates the GitHub CLI binary on PATH or common platform install paths.
func FindGH() string {
	if p, err := exec.LookPath("gh"); err == nil {
		return p
	}
	candidates := []string{
		`C:\Program Files\GitHub CLI\gh.exe`,
		"/opt/homebrew/bin/gh",
		"/usr/local/bin/gh",
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return ""
}

// PublishToGitHub initializes git if needed, commits if empty, creates a GitHub repo via gh CLI, and pushes.
func PublishToGitHub(ctx context.Context, projectPath, repoName string, isPrivate bool, githubUsername string) (types.GitInfo, error) {
	return PublishToGitHubWithOptions(ctx, types.PublishRepoOptions{
		ProjectPath: projectPath,
		RepoName:    repoName,
		IsPrivate:   isPrivate,
	}, "", githubUsername)
}

// PublishToGitHubWithOptions optionally writes .gitignore/README.md, initializes git, creates the GitHub repo,
// pushes, and applies description/topics/tab settings.
func PublishToGitHubWithOptions(ctx context.Context, opts types.PublishRepoOptions, gitignoreContent string, githubUsername string) (types.GitInfo, error) {
	projectPath := opts.ProjectPath
	ghPath := FindGH()
	if ghPath == "" {
		return InspectRepo(ctx, projectPath, githubUsername), errors.New("GitHub CLI (gh) not found")
	}

	// Verify auth status first
	authCmd := exec.CommandContext(ctx, ghPath, "auth", "status")
	sysproc.HideWindow(authCmd)
	if err := authCmd.Run(); err != nil {
		return InspectRepo(ctx, projectPath, githubUsername), errors.New("GitHub CLI is not authenticated — run `gh auth login` in terminal first")
	}

	if opts.GenerateGitignore && strings.TrimSpace(gitignoreContent) != "" {
		giPath := filepath.Join(projectPath, ".gitignore")
		if _, err := os.Stat(giPath); os.IsNotExist(err) {
			if writeErr := os.WriteFile(giPath, []byte(gitignoreContent), 0o644); writeErr != nil {
				return InspectRepo(ctx, projectPath, githubUsername), fmt.Errorf("failed to write .gitignore: %w", writeErr)
			}
		}
	}

	if strings.TrimSpace(opts.ReadmeContent) != "" {
		rdPath := filepath.Join(projectPath, "README.md")
		if writeErr := os.WriteFile(rdPath, []byte(opts.ReadmeContent), 0o644); writeErr != nil {
			return InspectRepo(ctx, projectPath, githubUsername), fmt.Errorf("failed to write README.md: %w", writeErr)
		}
	}

	if _, err := os.Stat(filepath.Join(projectPath, ".git")); err != nil {
		if _, initErr := InitGitRepo(ctx, projectPath, githubUsername); initErr != nil {
			return InspectRepo(ctx, projectPath, githubUsername), initErr
		}
	}

	// Ensure at least one commit exists before pushing
	if _, err := runGit(ctx, 5*time.Second, projectPath, "rev-parse", "--verify", "HEAD"); err != nil {
		if _, addErr := runGit(ctx, 15*time.Second, projectPath, "add", "-A"); addErr != nil {
			return InspectRepo(ctx, projectPath, githubUsername), addErr
		}
		if _, commitErr := runGit(ctx, 15*time.Second, projectPath, "commit", "-m", "chore: initial commit"); commitErr != nil {
			return InspectRepo(ctx, projectPath, githubUsername), fmt.Errorf("initial commit failed: %w", commitErr)
		}
	} else if strings.TrimSpace(opts.ReadmeContent) != "" {
		// Commit newly written README.md if repo already had commits
		_, _ = runGit(ctx, 10*time.Second, projectPath, "add", "README.md")
		if _, diffErr := runGit(ctx, 5*time.Second, projectPath, "diff", "--cached", "--quiet"); diffErr != nil {
			_, _ = runGit(ctx, 15*time.Second, projectPath, "commit", "-m", "docs: add README.md")
		}
	}

	name := strings.TrimSpace(opts.RepoName)
	if name == "" {
		name = filepath.Base(projectPath)
	}
	visFlag := "--private"
	if !opts.IsPrivate {
		visFlag = "--public"
	}

	args := []string{"repo", "create", name, visFlag, "--source", projectPath, "--remote", "origin", "--push"}
	if desc := strings.TrimSpace(opts.Description); desc != "" {
		args = append(args, "--description", desc)
	}

	cctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, ghPath, args...)
	sysproc.HideWindow(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return InspectRepo(ctx, projectPath, githubUsername), fmt.Errorf("gh repo create failed: %s", msg)
	}

	info := InspectRepo(ctx, projectPath, githubUsername)
	fullName := ""
	if info.Owner != "" && info.RepoName != "" {
		fullName = info.Owner + "/" + info.RepoName
	}
	if fullName != "" && (len(opts.Topics) > 0 || opts.DisableWiki || opts.DisableProjects || opts.DisableIssues) {
		upd := types.GitHubRepoUpdate{
			FullName:     fullName,
			Topics:       opts.Topics,
			UpdateTopics: len(opts.Topics) > 0,
		}
		f := false
		if opts.DisableWiki {
			upd.HasWiki = &f
		}
		if opts.DisableProjects {
			upd.HasProjects = &f
		}
		if opts.DisableIssues {
			upd.HasIssues = &f
		}
		_ = UpdateGitHubRepo(ctx, upd)
	}
	return info, nil
}
