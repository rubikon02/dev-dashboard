//go:build !windows

package launcher

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"dev-dashboard/internal/types"
)

// DetectIDEs probes installed editors, IDEs, and Unity versions on macOS and Linux.
func DetectIDEs(customPaths map[string]string) []types.DetectedIDE {
	var ides []types.DetectedIDE
	isMac := runtime.GOOS == "darwin"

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
			if !strings.ContainsRune(c, '/') {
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

	if isMac {
		add("explorer", "Finder", "system", "", "/usr/bin/open")
		if _, err := os.Stat("/Applications/iTerm.app"); err == nil {
			ides = append(ides, types.DetectedIDE{ID: "terminal", Name: "iTerm", Kind: "system", Path: "/Applications/iTerm.app", Found: true})
		} else {
			add("terminal", "Terminal", "system", "", "/System/Applications/Utilities/Terminal.app")
		}
		add("antigravity-ide", "Antigravity IDE", "editor", "",
			"/Applications/Antigravity IDE.app",
			"antigravity-ide",
		)
		add("antigravity", "Antigravity", "editor", "",
			"/Applications/Antigravity.app",
			"antigravity",
		)
		add("vscode", "VS Code", "editor", "",
			"/Applications/Visual Studio Code.app",
			"code",
		)
		add("cursor", "Cursor", "editor", "",
			"/Applications/Cursor.app",
			"cursor",
		)
		jbApps := []struct{ id, name, app string }{
			{"rider", "JetBrains Rider", "Rider.app"},
			{"webstorm", "WebStorm", "WebStorm.app"},
			{"pycharm", "PyCharm", "PyCharm.app"},
			{"idea", "IntelliJ IDEA", "IntelliJ IDEA.app"},
			{"clion", "CLion", "CLion.app"},
			{"datagrip", "DataGrip", "DataGrip.app"},
			{"studio", "Android Studio", "Android Studio.app"},
		}
		home, _ := os.UserHomeDir()
		for _, jb := range jbApps {
			add(jb.id, jb.name, "jetbrains", "",
				filepath.Join("/Applications", jb.app),
				filepath.Join(home, "Applications", jb.app),
				jb.id,
			)
		}
		unityRoot := "/Applications/Unity/Hub/Editor"
		if entries, err := os.ReadDir(unityRoot); err == nil {
			var versions []string
			for _, e := range entries {
				if !e.IsDir() {
					continue
				}
				exe := filepath.Join(unityRoot, e.Name(), "Unity.app", "Contents", "MacOS", "Unity")
				if _, err := os.Stat(exe); err == nil {
					versions = append(versions, e.Name())
				}
			}
			sort.Sort(sort.Reverse(sort.StringSlice(versions)))
			for _, ver := range versions {
				exe := filepath.Join(unityRoot, ver, "Unity.app", "Contents", "MacOS", "Unity")
				ides = append(ides, types.DetectedIDE{ID: "unity:" + ver, Name: "Unity " + ver, Kind: "unity", Path: exe, Version: ver, Found: true})
			}
		}
	} else {
		add("explorer", "File Manager", "system", "", "xdg-open")
		add("terminal", "Terminal", "system", "", "x-terminal-emulator", "gnome-terminal", "konsole", "xfce4-terminal", "kitty", "alacritty", "wezterm", "foot", "tilix", "xterm")
		add("antigravity-ide", "Antigravity IDE", "editor", "", "antigravity-ide")
		add("antigravity", "Antigravity", "editor", "", "antigravity")
		add("vscode", "VS Code", "editor", "", "code")
		add("cursor", "Cursor", "editor", "", "cursor")
		add("rider", "JetBrains Rider", "jetbrains", "", "rider")
		add("webstorm", "WebStorm", "jetbrains", "", "webstorm")
		add("pycharm", "PyCharm", "jetbrains", "", "pycharm")
		add("idea", "IntelliJ IDEA", "jetbrains", "", "idea")
		add("clion", "CLion", "jetbrains", "", "clion")
		add("datagrip", "DataGrip", "jetbrains", "", "datagrip")
		add("studio", "Android Studio", "jetbrains", "", "studio")
	}
	return ides
}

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

func LaunchProject(projectPath, unityProjectPath, unityVersion string, stacks []string, toolID string, ides []types.DetectedIDE) error {
	cleanProj := filepath.Clean(projectPath)
	if _, err := os.Stat(cleanProj); err != nil {
		return fmt.Errorf("project path not accessible: %w", err)
	}
	isMac := runtime.GOOS == "darwin"

	if toolID == "explorer" {
		if isMac {
			return exec.Command("open", cleanProj).Start()
		}
		return exec.Command("xdg-open", cleanProj).Start()
	}
	if toolID == "terminal" {
		if isMac {
			for _, ide := range ides {
				if ide.ID == "terminal" && ide.Found && strings.HasSuffix(ide.Path, ".app") {
					return exec.Command("open", "-a", ide.Path, cleanProj).Start()
				}
			}
			return exec.Command("open", "-a", "Terminal", cleanProj).Start()
		}
		for _, ide := range ides {
			if ide.ID == "terminal" && ide.Found {
				cmd := exec.Command(ide.Path)
				cmd.Dir = cleanProj
				return cmd.Start()
			}
		}
		return errors.New("no terminal emulator found")
	}
	if toolID == "jetbrains-auto" {
		jb, ok := PickJetBrainsForStacks(stacks, ides)
		if !ok {
			return errors.New("no JetBrains IDE detected")
		}
		return openToolPath(jb.Path, cleanProj)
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
		return exec.Command(chosen.Path, "-projectPath", targetProj).Start()
	}
	for _, ide := range ides {
		if ide.ID == toolID {
			if !ide.Found {
				return fmt.Errorf("%s is not installed (configure path in Settings)", ide.Name)
			}
			return openToolPath(ide.Path, cleanProj)
		}
	}
	return fmt.Errorf("unknown tool %q", toolID)
}

func openToolPath(exePath, targetPath string) error {
	if runtime.GOOS == "darwin" && strings.HasSuffix(exePath, ".app") {
		return exec.Command("open", "-a", exePath, targetPath).Start()
	}
	return exec.Command(exePath, targetPath).Start()
}

func OpenURL(rawURL string) error {
	trimmed := strings.TrimSpace(rawURL)
	if !strings.HasPrefix(trimmed, "https://") && !strings.HasPrefix(trimmed, "http://") {
		return errors.New("refusing to open non-http(s) URL")
	}
	if runtime.GOOS == "darwin" {
		return exec.Command("open", trimmed).Start()
	}
	return exec.Command("xdg-open", trimmed).Start()
}
