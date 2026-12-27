package updater

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"dev-dashboard/internal/gitops"
	"dev-dashboard/internal/launcher"
	"dev-dashboard/internal/sysproc"
	"dev-dashboard/internal/types"
)

const (
	CurrentVersion = "0.1.0"
	RepoOwner      = "rubikon02"
	RepoName       = "dev-dashboard"
)

type ghReleaseResp struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	Body        string `json:"body"`
	HTMLURL     string `json:"html_url"`
	PublishedAt string `json:"published_at"`
	Assets      []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
		Size               int64  `json:"size"`
	} `json:"assets"`
}

// CheckForUpdates queries GitHub Releases for the latest version (falls back to `gh api` when authenticated).
func CheckForUpdates(ctx context.Context) types.UpdateInfo {
	info := types.UpdateInfo{
		CurrentVersion: CurrentVersion,
		CanSelfUpdate:  runtime.GOOS == "windows",
	}

	rel, err := fetchLatestRelease(ctx)
	if err != nil {
		info.Error = err.Error()
		return info
	}

	latest := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	info.LatestVersion = latest
	info.ReleaseURL = rel.HTMLURL
	info.ReleaseNotes = rel.Body
	info.PublishedAt = rel.PublishedAt
	info.HasUpdate = IsNewerVersion(latest, CurrentVersion)

	name, url, size := pickPlatformAsset(rel, runtime.GOOS, runtime.GOARCH)
	info.AssetName = name
	info.AssetURL = url
	info.AssetSize = size
	return info
}

// IsNewerVersion compares dotted semantic version strings (e.g. "0.2.0" > "0.1.0").
func IsNewerVersion(latest, current string) bool {
	lParts := parseVer(latest)
	cParts := parseVer(current)
	for i := 0; i < 3; i++ {
		if lParts[i] != cParts[i] {
			return lParts[i] > cParts[i]
		}
	}
	return false
}

func parseVer(v string) [3]int {
	v = strings.TrimSpace(strings.TrimPrefix(strings.ToLower(v), "v"))
	if idx := strings.IndexAny(v, "-+"); idx >= 0 {
		v = v[:idx]
	}
	var out [3]int
	parts := strings.Split(v, ".")
	for i := 0; i < len(parts) && i < 3; i++ {
		if n, err := strconv.Atoi(parts[i]); err == nil && n >= 0 {
			out[i] = n
		}
	}
	return out
}

func pickPlatformAsset(rel ghReleaseResp, goos, goarch string) (name, url string, size int64) {
	for _, a := range rel.Assets {
		low := strings.ToLower(a.Name)
		switch goos {
		case "windows":
			if strings.HasSuffix(low, ".exe") && !strings.Contains(low, "installer") {
				return a.Name, a.BrowserDownloadURL, a.Size
			}
		case "darwin":
			if strings.Contains(low, "macos") || strings.Contains(low, "darwin") {
				if strings.Contains(low, goarch) || !strings.Contains(low, "amd64") && !strings.Contains(low, "arm64") {
					return a.Name, a.BrowserDownloadURL, a.Size
				}
			}
		case "linux":
			if strings.Contains(low, "linux") {
				return a.Name, a.BrowserDownloadURL, a.Size
			}
		}
	}
	return "", "", 0
}

func fetchLatestRelease(ctx context.Context) (ghReleaseResp, error) {
	cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	apiURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/latest", RepoOwner, RepoName)
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, apiURL, nil)
	if err == nil {
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("User-Agent", "dev-dashboard/"+CurrentVersion)
		client := &http.Client{Timeout: 8 * time.Second}
		if resp, doErr := client.Do(req); doErr == nil {
			defer resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				var rel ghReleaseResp
				if decErr := json.NewDecoder(io.LimitReader(resp.Body, 2*1024*1024)).Decode(&rel); decErr == nil {
					return rel, nil
				}
			}
			// Fall back to gh CLI when repo is private or API rate-limited
		}
	}

	if ghPath := gitops.FindGH(); ghPath != "" {
		endpoint := fmt.Sprintf("repos/%s/%s/releases/latest", RepoOwner, RepoName)
		cmd := exec.CommandContext(cctx, ghPath, "api", "-H", "Accept: application/vnd.github+json", endpoint)
		sysproc.HideWindow(cmd)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err == nil {
			var rel ghReleaseResp
			if json.Unmarshal(stdout.Bytes(), &rel) == nil && rel.TagName != "" {
				return rel, nil
			}
		}
	}
	return ghReleaseResp{}, errors.New("no published GitHub release found (or offline)")
}

// IsTrustedDownloadURL allows only HTTPS GitHub release URLs.
func IsTrustedDownloadURL(rawURL string) bool {
	low := strings.ToLower(strings.TrimSpace(rawURL))
	return strings.HasPrefix(low, "https://github.com/") ||
		strings.HasPrefix(low, "https://objects.githubusercontent.com/") ||
		strings.HasPrefix(low, "https://release-assets.githubusercontent.com/")
}

// ApplyUpdate downloads and swaps the Windows executable in place (returns true when the app should exit to finish updating).
// On macOS/Linux (or when no direct binary asset is present), opens the release page in the default browser.
func ApplyUpdate(ctx context.Context, info types.UpdateInfo) (shouldQuit bool, err error) {
	if runtime.GOOS != "windows" || strings.TrimSpace(info.AssetURL) == "" {
		target := strings.TrimSpace(info.ReleaseURL)
		if target == "" {
			target = fmt.Sprintf("https://github.com/%s/%s/releases/latest", RepoOwner, RepoName)
		}
		return false, launcher.OpenURL(target)
	}
	if !IsTrustedDownloadURL(info.AssetURL) {
		return false, errors.New("refusing to download update from untrusted URL")
	}

	exePath, err := os.Executable()
	if err != nil {
		return false, err
	}
	exePath, err = filepath.EvalSymlinks(exePath)
	if err != nil {
		exePath, _ = os.Executable()
	}
	newPath := exePath + ".new"
	bakPath := exePath + ".bak"

	cctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, info.AssetURL, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("User-Agent", "dev-dashboard/"+CurrentVersion)
	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return false, fmt.Errorf("download failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("download returned HTTP %d", resp.StatusCode)
	}

	out, err := os.Create(newPath)
	if err != nil {
		return false, fmt.Errorf("cannot write update file: %w", err)
	}
	n, cpErr := io.Copy(out, resp.Body)
	closeErr := out.Close()
	if cpErr != nil || closeErr != nil || n < 1024*1024 {
		_ = os.Remove(newPath)
		return false, errors.New("downloaded update binary is incomplete or corrupted")
	}

	// Detached PowerShell swap script: wait for current PID to exit, replace exe, relaunch.
	pid := os.Getpid()
	psScript := fmt.Sprintf(
		"Wait-Process -Id %d -ErrorAction SilentlyContinue; Start-Sleep -Milliseconds 400; "+
			"if (Test-Path -LiteralPath '%s') { Remove-Item -LiteralPath '%s' -Force -ErrorAction SilentlyContinue }; "+
			"if (Test-Path -LiteralPath '%s') { Move-Item -LiteralPath '%s' -Destination '%s' -Force }; "+
			"Move-Item -LiteralPath '%s' -Destination '%s' -Force; "+
			"Start-Process -FilePath '%s'",
		pid,
		escapePS(bakPath), escapePS(bakPath),
		escapePS(exePath), escapePS(exePath), escapePS(bakPath),
		escapePS(newPath), escapePS(exePath),
		escapePS(exePath),
	)
	cmd := exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", psScript)
	sysproc.HideWindow(cmd)
	if err := cmd.Start(); err != nil {
		return false, fmt.Errorf("failed to launch updater helper: %w", err)
	}
	return true, nil
}

func escapePS(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}
