package scanner

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"dev-dashboard/internal/types"
)

// InspectProjectHealth checks package versions, Python venv validity, and Unity editor availability.
func InspectProjectHealth(projectPath, unityVersion string, detectedIDEs []types.DetectedIDE) types.ProjectHealth {
	clean := filepath.Clean(projectPath)
	out := types.ProjectHealth{
		Frameworks:       []string{},
		Details:          map[string]string{},
		PythonVenvStatus: "none",
		Warnings:         []string{},
	}

	// 1. Node / JS package.json + lockfile
	pkgDir := findFileUpToDepth1(clean, "package.json")
	if pkgDir != "" {
		out.PackageManager = detectNodePM(pkgDir)
		if data, err := os.ReadFile(filepath.Join(pkgDir, "package.json")); err == nil && len(data) < 512*1024 {
			var pkg struct {
				Dependencies    map[string]string `json:"dependencies"`
				DevDependencies map[string]string `json:"devDependencies"`
			}
			if json.Unmarshal(data, &pkg) == nil {
				merged := map[string]string{}
				for k, v := range pkg.DevDependencies {
					merged[k] = v
				}
				for k, v := range pkg.Dependencies {
					merged[k] = v
				}
				for _, fw := range []struct {
					pkg   string
					label string
				}{
					{"next", "Next.js"},
					{"react", "React"},
					{"vite", "Vite"},
					{"typescript", "TypeScript"},
					{"tailwindcss", "Tailwind"},
					{"svelte", "Svelte"},
					{"vue", "Vue"},
					{"astro", "Astro"},
				} {
					if ver, ok := merged[fw.pkg]; ok {
						out.Frameworks = append(out.Frameworks, fw.label+" "+ver)
						out.Details[fw.label] = ver
					}
				}
			}
		}
		if !dirExists(filepath.Join(pkgDir, "node_modules")) {
			out.Warnings = append(out.Warnings, "node_modules not installed (run "+out.PackageManager+" install)")
		}
	}

	// 2. Python .venv / venv check
	for _, venvName := range []string{".venv", "venv"} {
		cfgPath := filepath.Join(clean, venvName, "pyvenv.cfg")
		if fileExists(cfgPath) {
			status, detail := checkPyvenvCfg(clean, venvName, cfgPath)
			out.PythonVenvStatus = status
			out.PythonVenvDetail = detail
			if status == "broken" {
				out.Warnings = append(out.Warnings, "Python "+venvName+" looks broken: "+detail)
			}
			break
		}
	}

	// 3. Go version
	if goModDir := findFileUpToDepth1(clean, "go.mod"); goModDir != "" {
		if ver := readGoModVersion(filepath.Join(goModDir, "go.mod")); ver != "" {
			out.Frameworks = append(out.Frameworks, "Go "+ver)
			out.Details["Go"] = ver
		}
	}

	// 4. Unity version match against installed editors
	if unityVersion != "" {
		out.Details["Unity"] = unityVersion
		out.Frameworks = append(out.Frameworks, "Unity "+unityVersion)
		for _, ide := range detectedIDEs {
			if ide.Found && ide.Kind == "unity" && ide.Version == unityVersion {
				out.UnityEditorInstalled = true
				break
			}
		}
		if !out.UnityEditorInstalled {
			out.Warnings = append(out.Warnings, "Unity "+unityVersion+" is not installed locally")
		}
	}

	return out
}

func findFileUpToDepth1(root, filename string) string {
	if fileExists(filepath.Join(root, filename)) {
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
		if shouldSkipEnvDir(e.Name()) {
			continue
		}
		sub := filepath.Join(root, e.Name())
		if fileExists(filepath.Join(sub, filename)) {
			return sub
		}
	}
	return ""
}

func detectNodePM(dir string) string {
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

func checkPyvenvCfg(projectPath, venvName, cfgPath string) (status, detail string) {
	f, err := os.Open(cfgPath)
	if err != nil {
		return "broken", "cannot read pyvenv.cfg"
	}
	defer f.Close()

	var homeDir, ver string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(strings.ToLower(line), "home") {
			if eq := strings.Index(line, "="); eq >= 0 {
				homeDir = strings.TrimSpace(line[eq+1:])
			}
		} else if strings.HasPrefix(strings.ToLower(line), "version") {
			if eq := strings.Index(line, "="); eq >= 0 {
				ver = strings.TrimSpace(line[eq+1:])
			}
		}
	}

	venvPy := filepath.Join(projectPath, venvName, "Scripts", "python.exe")
	if !fileExists(venvPy) {
		return "broken", "missing " + venvName + `\Scripts\python.exe`
	}
	if homeDir != "" {
		basePy := filepath.Join(homeDir, "python.exe")
		if !fileExists(basePy) {
			return "broken", "base Python missing at " + basePy
		}
	}
	if ver != "" {
		return "ok", "Python " + ver + " (" + venvName + ")"
	}
	return "ok", venvName + " ready"
}

func readGoModVersion(goModPath string) string {
	f, err := os.Open(goModPath)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "go ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "go "))
		}
	}
	return ""
}
