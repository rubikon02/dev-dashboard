package gitops

import (
	"bytes"
	"context"
	"encoding/json"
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

// ListGitHubRepos lists repositories for the authenticated user (or specified owner) via gh CLI and maps local clones.
func ListGitHubRepos(ctx context.Context, username string, localProjects []types.Project) ([]types.GitHubRepo, error) {
	ghPath := FindGH()
	if ghPath == "" {
		return []types.GitHubRepo{}, errors.New("GitHub CLI (gh) not found")
	}

	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	args := []string{
		"repo", "list",
		"--limit", "200",
		"--json", "name,nameWithOwner,description,url,sshUrl,isPrivate,isArchived,pushedAt,diskUsage,primaryLanguage",
	}
	if strings.TrimSpace(username) != "" {
		args = []string{
			"repo", "list", strings.TrimSpace(username),
			"--limit", "200",
			"--json", "name,nameWithOwner,description,url,sshUrl,isPrivate,isArchived,pushedAt,diskUsage,primaryLanguage",
		}
	}

	cmd := exec.CommandContext(cctx, ghPath, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return []types.GitHubRepo{}, fmt.Errorf("gh repo list failed: %s", msg)
	}

	var raw []struct {
		Name            string `json:"name"`
		NameWithOwner   string `json:"nameWithOwner"`
		Description     string `json:"description"`
		URL             string `json:"url"`
		SSHURL          string `json:"sshUrl"`
		IsPrivate       bool   `json:"isPrivate"`
		IsArchived      bool   `json:"isArchived"`
		PushedAt        string `json:"pushedAt"`
		DiskUsage       int64  `json:"diskUsage"`
		PrimaryLanguage *struct {
			Name string `json:"name"`
		} `json:"primaryLanguage"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &raw); err != nil {
		return []types.GitHubRepo{}, err
	}

	localByRemote := map[string]string{}
	for _, p := range localProjects {
		if p.Git.NormalizedRemote != "" {
			localByRemote[p.Git.NormalizedRemote] = p.Path
		}
	}

	out := make([]types.GitHubRepo, 0, len(raw))
	for _, r := range raw {
		norm, _, _, _, _, _ := ParseRemoteURL(r.URL, username)
		lang := ""
		if r.PrimaryLanguage != nil {
			lang = r.PrimaryLanguage.Name
		}
		out = append(out, types.GitHubRepo{
			Name:            r.Name,
			FullName:        r.NameWithOwner,
			Description:     r.Description,
			URL:             r.URL,
			SSHURL:          r.SSHURL,
			IsPrivate:       r.IsPrivate,
			IsArchived:      r.IsArchived,
			PushedAt:        r.PushedAt,
			DiskUsageKB:     r.DiskUsage,
			PrimaryLanguage: lang,
			ClonedLocalPath: localByRemote[norm],
		})
	}
	return out, nil
}

// CloneRepo clones remoteURL into targetRootDir/folderName safely.
func CloneRepo(ctx context.Context, remoteURL, targetRootDir, folderName string, allowedRoots []string) (string, error) {
	cleanRoot := filepath.Clean(strings.TrimSpace(targetRootDir))
	allowed := false
	for _, r := range allowedRoots {
		if strings.EqualFold(filepath.Clean(r), cleanRoot) {
			allowed = true
			break
		}
	}
	if !allowed {
		return "", fmt.Errorf("target folder %q is not a configured workspace root", cleanRoot)
	}

	name := strings.TrimSpace(folderName)
	name = strings.TrimSuffix(name, ".git")
	if name == "" || strings.ContainsAny(name, `\/:*?"<>|`) {
		return "", fmt.Errorf("invalid target folder name %q", folderName)
	}

	dest := filepath.Join(cleanRoot, name)
	if _, err := os.Stat(dest); err == nil {
		return "", fmt.Errorf("destination %q already exists", dest)
	}

	cctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "git", "clone", remoteURL, dest)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("git clone failed: %s", msg)
	}
	return dest, nil
}
