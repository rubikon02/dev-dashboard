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
	"syscall"
	"time"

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

// FindGH locates the GitHub CLI binary on PATH or default Winget install path.
func FindGH() string {
	if p, err := exec.LookPath("gh"); err == nil {
		return p
	}
	def := `C:\Program Files\GitHub CLI\gh.exe`
	if _, err := os.Stat(def); err == nil {
		return def
	}
	return ""
}

// PublishToGitHub initializes git if needed, commits if empty, creates a GitHub repo via gh CLI, and pushes.
func PublishToGitHub(ctx context.Context, projectPath, repoName string, isPrivate bool, githubUsername string) (types.GitInfo, error) {
	ghPath := FindGH()
	if ghPath == "" {
		return InspectRepo(ctx, projectPath, githubUsername), errors.New("GitHub CLI (gh) not found")
	}

	// Verify auth status first
	authCmd := exec.CommandContext(ctx, ghPath, "auth", "status")
	authCmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := authCmd.Run(); err != nil {
		return InspectRepo(ctx, projectPath, githubUsername), errors.New("GitHub CLI is not authenticated — run `gh auth login` in terminal first")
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
	}

	name := strings.TrimSpace(repoName)
	if name == "" {
		name = filepath.Base(projectPath)
	}
	visFlag := "--private"
	if !isPrivate {
		visFlag = "--public"
	}

	cctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, ghPath, "repo", "create", name, visFlag, "--source", projectPath, "--remote", "origin", "--push")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return InspectRepo(ctx, projectPath, githubUsername), fmt.Errorf("gh repo create failed: %s", msg)
	}
	return InspectRepo(ctx, projectPath, githubUsername), nil
}
