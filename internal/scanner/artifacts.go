package scanner

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"dev-dashboard/internal/types"
)

func classifyArtifactDir(name string, parentDir string) (kind string, safeDefault bool, note string, ok bool) {
	lower := strings.ToLower(name)
	switch lower {
	case "node_modules":
		return "node", true, "Reinstallable via npm/pnpm/bun", true
	case ".next", ".nuxt", ".turbo", ".parcel-cache", ".vite", ".svelte-kit":
		return "node", true, "Framework build cache", true
	case "dist":
		// Only treat dist as artifact if package.json or pyproject.toml exists alongside
		if fileExists(filepath.Join(parentDir, "package.json")) || fileExists(filepath.Join(parentDir, "pyproject.toml")) {
			return "build", true, "Build output directory", true
		}
		return "", false, "", false
	case "library":
		if dirExists(filepath.Join(parentDir, "ProjectSettings")) || dirExists(filepath.Join(parentDir, "Assets")) {
			return "unity", true, "Unity cache (rebuilt automatically on open)", true
		}
		return "", false, "", false
	case "temp", "logs":
		if dirExists(filepath.Join(parentDir, "ProjectSettings")) {
			return "unity", true, "Unity temporary/log folder", true
		}
		return "", false, "", false
	case "obj":
		if dirExists(filepath.Join(parentDir, "ProjectSettings")) || hasExtInDir(parentDir, ".csproj", ".sln") {
			return "dotnet", true, "Intermediate compiler objects", true
		}
		return "", false, "", false
	case "bin":
		if dirExists(filepath.Join(parentDir, "ProjectSettings")) || hasExtInDir(parentDir, ".csproj", ".sln") {
			return "dotnet", true, ".NET build output", true
		}
		return "", false, "", false
	case "usersettings":
		if dirExists(filepath.Join(parentDir, "ProjectSettings")) {
			return "unity", false, "Unity local editor preferences", true
		}
		return "", false, "", false
	case "builds":
		if dirExists(filepath.Join(parentDir, "ProjectSettings")) {
			return "unity", false, "Compiled Unity game builds", true
		}
		return "", false, "", false
	case "build":
		if fileExists(filepath.Join(parentDir, "pubspec.yaml")) ||
			fileExists(filepath.Join(parentDir, "package.json")) ||
			fileExists(filepath.Join(parentDir, "CMakeLists.txt")) ||
			fileExists(filepath.Join(parentDir, "build.gradle")) ||
			fileExists(filepath.Join(parentDir, "build.gradle.kts")) ||
			hasExtInDir(parentDir, ".tex") {
			return "build", true, "Build output directory", true
		}
		return "", false, "", false
	case ".venv", "venv":
		if fileExists(filepath.Join(parentDir, "pyvenv.cfg")) ||
			fileExists(filepath.Join(filepath.Dir(filepath.Join(parentDir, name)), name, "pyvenv.cfg")) {
			return "python", true, "Python virtual environment", true
		}
		return "", false, "", false
	case "__pycache__", ".pytest_cache", ".mypy_cache", ".ruff_cache":
		return "python", true, "Python cache", true
	case "target":
		if fileExists(filepath.Join(parentDir, "Cargo.toml")) || fileExists(filepath.Join(parentDir, "pom.xml")) {
			return "rust", true, "Compiled build target", true
		}
		return "", false, "", false
	case ".gradle", ".dart_tool":
		return "flutter", true, "Toolchain cache", true
	case ".cache":
		return "build", true, "Tool cache directory", true
	}
	return "", false, "", false
}

// IsSensitiveName returns true for secrets, environment files, and local databases.
func IsSensitiveName(relPath string) bool {
	lower := strings.ToLower(filepath.ToSlash(relPath))
	base := filepath.Base(lower)
	if base == ".env" || strings.HasPrefix(base, ".env.") {
		return true
	}
	for _, ext := range []string{".key", ".pem", ".p12", ".pfx", ".sqlite", ".sqlite3", ".db", ".kdbx"} {
		if strings.HasSuffix(base, ext) {
			return true
		}
	}
	if strings.Contains(base, "secret") || strings.Contains(base, "credential") || strings.Contains(base, "token") {
		return true
	}
	return false
}

// GetProjectArtifacts inspects Smart Artifacts and (if git repo) git-ignored/untracked heavy items.
func GetProjectArtifacts(ctx context.Context, projectPath string) (types.ProjectArtifacts, error) {
	out := types.ProjectArtifacts{
		ProjectPath:    filepath.Clean(projectPath),
		SmartArtifacts: []types.ArtifactEntry{},
		GitIgnored:     []types.ArtifactEntry{},
	}

	walkRes, err := ScanProjectFast(ctx, projectPath, 4, false, 16)
	if err != nil {
		return out, err
	}
	if walkRes.Artifacts != nil {
		out.SmartArtifacts = walkRes.Artifacts
	}
	for _, a := range out.SmartArtifacts {
		if a.SafeDefault {
			out.TotalSmartBytes += a.Bytes
		}
	}

	if dirExists(filepath.Join(projectPath, ".git")) {
		ignored := scanGitIgnored(ctx, projectPath)
		if ignored != nil {
			out.GitIgnored = ignored
		}
	}
	return out, nil
}

func scanGitIgnored(ctx context.Context, repoPath string) []types.ArtifactEntry {
	cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	cmd := exec.CommandContext(cctx, "git", "-c", "core.quotepath=false", "-C", repoPath, "status", "--porcelain", "--ignored=matching", "--untracked-files=normal")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never")
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return []types.ArtifactEntry{}
	}

	entries := make([]types.ArtifactEntry, 0)
	scanner := bufio.NewScanner(&stdout)
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) < 4 {
			continue
		}
		code := line[:2]
		if code != "!!" {
			continue
		}
		rel := strings.TrimSpace(line[3:])
		rel = strings.Trim(rel, `"`)
		relNative := filepath.FromSlash(strings.TrimSuffix(rel, "/"))
		full := filepath.Join(repoPath, relNative)

		info, err := os.Stat(full)
		if err != nil {
			continue
		}
		sensitive := IsSensitiveName(relNative)
		var sizeBytes, files int64
		modTime := info.ModTime()
		if info.IsDir() {
			if wr, err := ScanProjectFast(ctx, full, 1, false, 8); err == nil {
				sizeBytes = wr.Bytes
				files = wr.Files
				if !wr.LastModified.IsZero() {
					modTime = wr.LastModified
				}
			}
		} else {
			sizeBytes = info.Size()
			files = 1
		}

		entries = append(entries, types.ArtifactEntry{
			Name:        filepath.Base(full),
			Path:        full,
			RelPath:     relNative,
			Kind:        "gitignored",
			Bytes:       sizeBytes,
			Files:       files,
			ModTime:     modTime,
			SafeDefault: !sensitive,
			IsSensitive: sensitive,
			Note:        gitIgnoredNote(sensitive),
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Bytes > entries[j].Bytes
	})
	return entries
}

func gitIgnoredNote(sensitive bool) string {
	if sensitive {
		return "Protected: sensitive config/secret/database file"
	}
	return "Ignored by .gitignore"
}
