//go:build windows

package launcher

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"dev-dashboard/internal/types"
)

// DetectIDEs probes standard Windows paths, JetBrains Toolbox, and Unity Hub editors.
func DetectIDEs(customPaths map[string]string) []types.DetectedIDE {
	localAppData := os.Getenv("LOCALAPPDATA")
	var ides []types.DetectedIDE

	add := func(id, name, kind, version string, candidates ...string) {
		if customPaths != nil {
			if cp := strings.TrimSpace(customPaths[id]); cp != "" {
				if _, err := os.Stat(cp); err == nil {
					ides = append(ides, types.DetectedIDE{ID: id, Name: name, Kind: kind, Path: cp, Version: version, Found: true})
					return
				}
			}
		}
		for _, c := range candidates {
			if c == "" {
				continue
			}
			if !strings.ContainsAny(c, `\/`) {
				if p, err := exec.LookPath(c); err == nil {
					ides = append(ides, types.DetectedIDE{ID: id, Name: name, Kind: kind, Path: p, Version: version, Found: true})
					return
				}
			} else if _, err := os.Stat(c); err == nil {
				ides = append(ides, types.DetectedIDE{ID: id, Name: name, Kind: kind, Path: c, Version: version, Found: true})
				return
			}
		}
		ides = append(ides, types.DetectedIDE{ID: id, Name: name, Kind: kind, Version: version, Found: false})
	}

	add("explorer", "File Explorer", "system", "", "explorer.exe")
	if wt, err := exec.LookPath("wt.exe"); err == nil {
		ides = append(ides, types.DetectedIDE{ID: "terminal", Name: "Windows Terminal", Kind: "system", Path: wt, Found: true})
	} else {
		add("terminal", "PowerShell", "system", "", "powershell.exe")
	}

	add("antigravity-ide", "Antigravity IDE", "editor", "",
		"antigravity-ide.cmd",
		filepath.Join(localAppData, "Programs", "Antigravity IDE", "bin", "antigravity-ide.cmd"),
		filepath.Join(localAppData, "Programs", "Antigravity IDE", "Antigravity IDE.exe"),
	)
	add("antigravity", "Antigravity", "editor", "",
		filepath.Join(localAppData, "Programs", "antigravity", "Antigravity.exe"),
	)
	add("vscode", "VS Code", "editor", "",
		"code.cmd",
		filepath.Join(localAppData, "Programs", "Microsoft VS Code", "bin", "code.cmd"),
	)
	add("cursor", "Cursor", "editor", "",
		"cursor.cmd",
		filepath.Join(localAppData, "Programs", "cursor", "Cursor.exe"),
	)

	// JetBrains Toolbox scripts
	jbDir := filepath.Join(localAppData, "JetBrains", "Toolbox", "scripts")
	jbSpecs := []struct {
		id     string
		name   string
		script string
	}{
		{"rider", "JetBrains Rider", "Rider.cmd"},
		{"webstorm", "WebStorm", "webstorm.cmd"},
		{"pycharm", "PyCharm", "pycharm.cmd"},
		{"idea", "IntelliJ IDEA", "idea.cmd"},
		{"clion", "CLion", "clion.cmd"},
		{"datagrip", "DataGrip", "datagrip.cmd"},
		{"studio", "Android Studio", "studio.cmd"},
	}
	for _, jb := range jbSpecs {
		add(jb.id, jb.name, "jetbrains", "", filepath.Join(jbDir, jb.script))
	}

	// Unity Editors under C:\Program Files\Unity\Hub\Editor\*
	unityEditorRoot := `C:\Program Files\Unity\Hub\Editor`
	if entries, err := os.ReadDir(unityEditorRoot); err == nil {
		var versions []string
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			exe := filepath.Join(unityEditorRoot, e.Name(), "Editor", "Unity.exe")
			if _, err := os.Stat(exe); err == nil {
				versions = append(versions, e.Name())
			}
		}
		sort.Sort(sort.Reverse(sort.StringSlice(versions)))
		for _, ver := range versions {
			exe := filepath.Join(unityEditorRoot, ver, "Editor", "Unity.exe")
			ides = append(ides, types.DetectedIDE{
				ID:      "unity:" + ver,
				Name:    "Unity " + ver,
				Kind:    "unity",
				Path:    exe,
				Version: ver,
				Found:   true,
			})
		}
	}

	return ides
}

// PickJetBrainsForStacks selects the best available JetBrains IDE for the detected project stacks.
func PickJetBrainsForStacks(stacks []string, ides []types.DetectedIDE) (types.DetectedIDE, bool) {
	foundMap := map[string]types.DetectedIDE{}
	for _, ide := range ides {
		if ide.Found && ide.Kind == "jetbrains" {
			foundMap[ide.ID] = ide
		}
	}
	tryOrder := []string{}
	for _, s := range stacks {
		switch s {
		case "unity", "dotnet":
			tryOrder = append(tryOrder, "rider")
		case "flutter":
			tryOrder = append(tryOrder, "studio", "idea")
		case "java":
			tryOrder = append(tryOrder, "idea")
		case "python":
			tryOrder = append(tryOrder, "pycharm")
		case "cpp":
			tryOrder = append(tryOrder, "clion")
		case "node", "react", "nextjs", "typescript":
			tryOrder = append(tryOrder, "webstorm")
		}
	}
	tryOrder = append(tryOrder, "idea", "webstorm", "rider", "pycharm", "clion", "studio")
	for _, id := range tryOrder {
		if ide, ok := foundMap[id]; ok {
			return ide, true
		}
	}
	return types.DetectedIDE{}, false
}

// LaunchProject opens a project in the specified tool (or auto-matched Unity / JetBrains IDE).
func LaunchProject(projectPath, unityProjectPath, unityVersion string, stacks []string, toolID string, ides []types.DetectedIDE) error {
	cleanProj := filepath.Clean(projectPath)
	if _, err := os.Stat(cleanProj); err != nil {
		return fmt.Errorf("project path not accessible: %w", err)
	}

	if toolID == "explorer" {
		return startDetached("explorer.exe", cleanProj)
	}

	if toolID == "terminal" {
		for _, ide := range ides {
			if ide.ID == "terminal" && ide.Found {
				if strings.EqualFold(filepath.Base(ide.Path), "wt.exe") {
					return startDetached(ide.Path, "-d", cleanProj)
				}
				return startDetached(ide.Path, "-NoExit", "-Command", fmt.Sprintf("Set-Location -LiteralPath '%s'", strings.ReplaceAll(cleanProj, "'", "''")))
			}
		}
		return startDetached("powershell.exe", "-NoExit", "-Command", fmt.Sprintf("Set-Location -LiteralPath '%s'", strings.ReplaceAll(cleanProj, "'", "''")))
	}

	if toolID == "jetbrains-auto" {
		jb, ok := PickJetBrainsForStacks(stacks, ides)
		if !ok {
			return errors.New("no JetBrains IDE detected")
		}
		return launchExecutable(jb.Path, cleanProj)
	}

	if toolID == "unity" || strings.HasPrefix(toolID, "unity:") {
		targetProj := cleanProj
		if unityProjectPath != "" {
			targetProj = filepath.Clean(unityProjectPath)
		}
		var chosen types.DetectedIDE
		wantVer := unityVersion
		if strings.HasPrefix(toolID, "unity:") {
			wantVer = strings.TrimPrefix(toolID, "unity:")
		}
		for _, ide := range ides {
			if ide.Found && ide.Kind == "unity" {
				if wantVer != "" && ide.Version == wantVer {
					chosen = ide
					break
				}
				if chosen.Path == "" {
					chosen = ide
				}
			}
		}
		if chosen.Path == "" {
			return errors.New("no Unity Editor installation found")
		}
		return startDetached(chosen.Path, "-projectPath", targetProj)
	}

	for _, ide := range ides {
		if ide.ID == toolID {
			if !ide.Found {
				return fmt.Errorf("%s is not installed (configure path in Settings)", ide.Name)
			}
			return launchExecutable(ide.Path, cleanProj)
		}
	}
	return fmt.Errorf("unknown tool %q", toolID)
}

// OpenURL opens an http/https URL in the user's default browser cleanly.
func OpenURL(rawURL string) error {
	trimmed := strings.TrimSpace(rawURL)
	if !strings.HasPrefix(trimmed, "https://") && !strings.HasPrefix(trimmed, "http://") {
		return errors.New("refusing to open non-http(s) URL")
	}
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", trimmed)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}

func launchExecutable(exePath, targetPath string) error {
	lower := strings.ToLower(exePath)
	if strings.HasSuffix(lower, ".cmd") || strings.HasSuffix(lower, ".bat") {
		cmd := exec.Command("cmd.exe", "/c", exePath, targetPath)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		return cmd.Start()
	}
	return startDetached(exePath, targetPath)
}

func startDetached(exe string, args ...string) error {
	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: false}
	return cmd.Start()
}
