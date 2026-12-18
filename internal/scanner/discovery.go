package scanner

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"

	"dev-dashboard/internal/config"
	"dev-dashboard/internal/types"
)

// DetectSelfProjectPath resolves the running binary or working directory to protect dev-dashboard from self-deletion.
func DetectSelfProjectPath() string {
	candidates := []string{}
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Dir(exe))
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, wd)
	}
	for _, start := range candidates {
		cur := filepath.Clean(start)
		for i := 0; i < 6; i++ {
			if isDevDashboardRoot(cur) {
				return cur
			}
			parent := filepath.Dir(cur)
			if parent == cur {
				break
			}
			cur = parent
		}
	}
	return ""
}

func isDevDashboardRoot(dir string) bool {
	goMod := filepath.Join(dir, "go.mod")
	if data, err := os.ReadFile(goMod); err == nil {
		if strings.Contains(string(data), "module dev-dashboard") {
			return true
		}
	}
	return false
}

// DiscoveredDir is an intermediate candidate directory before disk walk and git inspection.
type DiscoveredDir struct {
	Name               string
	Path               string
	RootDir            string
	ParentGroup        string
	IsSelf             bool
	IsContainer        bool
	SuggestedContainer bool
	SuggestedTool      bool
	Stacks             []string
	UnityVersion       string
	UnityProjectPath   string
	RecommendedIDE     string
}

// DiscoverProjects finds all projects and loose files across configured RootDirs.
func DiscoverProjects(cfg types.AppConfig, selfPath string) ([]DiscoveredDir, []types.LooseFile, error) {
	containerSet := make(map[string]bool, len(cfg.ContainerDirs))
	for _, c := range cfg.ContainerDirs {
		containerSet[config.NormalizePath(c)] = true
	}
	normSelf := ""
	if selfPath != "" {
		normSelf = config.NormalizePath(selfPath)
	}

	var projects []DiscoveredDir
	var allLoose []types.LooseFile

	for _, root := range cfg.RootDirs {
		cleanedRoot := filepath.Clean(root)
		if !dirExists(cleanedRoot) {
			continue
		}
		dirs, loose, err := ListRootEntries(cleanedRoot)
		if err != nil {
			continue
		}
		allLoose = append(allLoose, loose...)

		for _, dirPath := range dirs {
			norm := config.NormalizePath(dirPath)
			if containerSet[norm] {
				subDirs, _, err := ListRootEntries(dirPath)
				if err == nil && len(subDirs) > 0 {
					groupName := filepath.Base(dirPath)
					for _, sub := range subDirs {
						projects = append(projects, inspectDiscoveredDir(sub, cleanedRoot, groupName, normSelf))
					}
					continue
				}
			}
			projects = append(projects, inspectDiscoveredDir(dirPath, cleanedRoot, "", normSelf))
		}
	}

	return projects, allLoose, nil
}

func inspectDiscoveredDir(dirPath, rootDir, parentGroup, normSelf string) DiscoveredDir {
	name := filepath.Base(dirPath)
	norm := config.NormalizePath(dirPath)
	isSelf := normSelf != "" && norm == normSelf

	stacks, unityVer, unityProjPath := detectStacks(dirPath)

	hasRootGit := dirExists(filepath.Join(dirPath, ".git"))
	suggestedContainer := false
	if !hasRootGit && len(stacks) == 0 && parentGroup == "" {
		// Suggest container only if root has no git/project markers AND has immediate subdirs containing .git or Unity project.
		if subDirs, _, err := ListRootEntries(dirPath); err == nil && len(subDirs) > 0 {
			for _, sub := range subDirs {
				if dirExists(filepath.Join(sub, ".git")) || fileExists(filepath.Join(sub, "ProjectSettings", "ProjectVersion.txt")) {
					suggestedContainer = true
					break
				}
			}
		}
	}

	suggestedTool := detectSuggestedTool(name, dirPath, hasRootGit, stacks)

	return DiscoveredDir{
		Name:               name,
		Path:               dirPath,
		RootDir:            rootDir,
		ParentGroup:        parentGroup,
		IsSelf:             isSelf,
		SuggestedContainer: suggestedContainer,
		SuggestedTool:      suggestedTool,
		Stacks:             stacks,
		UnityVersion:       unityVer,
		UnityProjectPath:   unityProjPath,
		RecommendedIDE:     recommendIDE(stacks, unityVer != ""),
	}
}

func detectSuggestedTool(name, dirPath string, hasGit bool, stacks []string) bool {
	lower := strings.ToLower(name)
	if strings.HasPrefix(name, ".") {
		return true
	}
	if !hasGit && len(stacks) == 0 {
		if fileExists(filepath.Join(dirPath, "bin", "go.exe")) {
			return true
		}
		if entries, err := os.ReadDir(dirPath); err == nil && len(entries) == 0 {
			return true
		}
		if lower == "datagrip" || lower == "scripts" || lower == "pc-setup" {
			return true
		}
	}
	if lower == "flutter" && fileExists(filepath.Join(dirPath, "bin", "flutter.bat")) {
		return true
	}
	return false
}

func detectStacks(dirPath string) (stacks []string, unityVersion string, unityProjPath string) {
	seen := map[string]bool{}
	add := func(s string) {
		if !seen[s] {
			seen[s] = true
			stacks = append(stacks, s)
		}
	}

	checkDir := func(p string) {
		if ver := readUnityVersion(filepath.Join(p, "ProjectSettings", "ProjectVersion.txt")); ver != "" {
			add("unity")
			if unityVersion == "" {
				unityVersion = ver
				unityProjPath = p
			}
		}
		if fileExists(filepath.Join(p, "package.json")) {
			add("node")
			if pkgBytes, err := os.ReadFile(filepath.Join(p, "package.json")); err == nil && len(pkgBytes) < 200*1024 {
				txt := strings.ToLower(string(pkgBytes))
				if strings.Contains(txt, `"next"`) {
					add("nextjs")
				}
				if strings.Contains(txt, `"react"`) {
					add("react")
				}
				if strings.Contains(txt, `"typescript"`) || fileExists(filepath.Join(p, "tsconfig.json")) {
					add("typescript")
				}
			}
		}
		if fileExists(filepath.Join(p, "go.mod")) {
			add("go")
		}
		if fileExists(filepath.Join(p, "Cargo.toml")) {
			add("rust")
		}
		if fileExists(filepath.Join(p, "pubspec.yaml")) {
			add("flutter")
		}
		if fileExists(filepath.Join(p, "pyproject.toml")) || fileExists(filepath.Join(p, "requirements.txt")) || dirExists(filepath.Join(p, ".venv")) || dirExists(filepath.Join(p, "venv")) || hasExtInDir(p, ".py") {
			add("python")
		}
		if hasExtInDir(p, ".sln", ".csproj") {
			add("dotnet")
		}
		if fileExists(filepath.Join(p, "pom.xml")) || fileExists(filepath.Join(p, "build.gradle")) || fileExists(filepath.Join(p, "build.gradle.kts")) {
			add("java")
		}
		if fileExists(filepath.Join(p, "CMakeLists.txt")) {
			add("cpp")
		}
		if fileExists(filepath.Join(p, "docker-compose.yml")) || fileExists(filepath.Join(p, "docker-compose.yaml")) || fileExists(filepath.Join(p, "Dockerfile")) {
			add("docker")
		}
		if hasExtInDir(p, ".tex") {
			add("latex")
		}
		if fileExists(filepath.Join(p, "wails.json")) {
			add("wails")
		}
	}

	checkDir(dirPath)

	// Check immediate subdirectories (depth 1) for nested project markers like platformowka\My project or bookit-server\backend
	if entries, err := os.ReadDir(dirPath); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			subName := e.Name()
			if subName == ".git" || subName == "node_modules" || subName == ".venv" || subName == "venv" || subName == "Library" || subName == "dist" || subName == "build" || subName == ".next" {
				continue
			}
			checkDir(filepath.Join(dirPath, subName))
		}
	}

	return stacks, unityVersion, unityProjPath
}

func readUnityVersion(versionFile string) string {
	f, err := os.Open(versionFile)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "m_EditorVersion:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "m_EditorVersion:"))
		}
	}
	return ""
}

func recommendIDE(stacks []string, hasUnity bool) string {
	if hasUnity {
		return "unity"
	}
	for _, s := range stacks {
		switch s {
		case "dotnet":
			return "rider"
		case "flutter":
			return "studio"
		case "java":
			return "idea"
		case "python":
			return "antigravity-ide"
		case "node", "react", "nextjs", "typescript", "go", "rust":
			return "antigravity-ide"
		}
	}
	return "antigravity-ide"
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func dirExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

func hasExtInDir(dir string, exts ...string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		lower := strings.ToLower(e.Name())
		for _, ext := range exts {
			if strings.HasSuffix(lower, ext) {
				return true
			}
		}
	}
	return false
}
