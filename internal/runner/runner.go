package runner

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"dev-dashboard/internal/config"
	"dev-dashboard/internal/types"
)

var urlDetectRe = regexp.MustCompile(`https?://(?:localhost|127\.0\.0\.1|\[::1\]|0\.0\.0\.0):\d{2,5}(?:/[^\s"'<>]*)?`)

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

	cmd := exec.Command("cmd.exe", "/c", execCmdStr)
	cmd.Dir = clean
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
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

// ListActiveDevPorts parses `netstat -ano -p TCP` for listening localhost dev ports (>=1024 and <49152).
func ListActiveDevPorts(ctx context.Context) ([]types.ListeningPort, error) {
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(cctx, "netstat", "-ano", "-p", "TCP")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return []types.ListeningPort{}, err
	}

	pidNames := resolvePIDNames(cctx)
	seen := map[string]bool{}
	ports := make([]types.ListeningPort, 0)

	sc := bufio.NewScanner(&stdout)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 5 || fields[0] != "TCP" || !strings.EqualFold(fields[3], "LISTENING") {
			continue
		}
		localAddr := fields[1]
		colon := strings.LastIndex(localAddr, ":")
		if colon < 0 {
			continue
		}
		host := localAddr[:colon]
		portNum, err := strconv.Atoi(localAddr[colon+1:])
		if err != nil || portNum < 1024 || portNum >= 49152 {
			continue
		}
		pid, err := strconv.Atoi(fields[4])
		if err != nil || pid <= 4 {
			continue
		}
		key := fmt.Sprintf("%d:%d", portNum, pid)
		if seen[key] {
			continue
		}
		seen[key] = true

		procName := pidNames[pid]
		if procName == "" {
			procName = fmt.Sprintf("PID %d", pid)
		}
		ports = append(ports, types.ListeningPort{
			Port:        portNum,
			Address:     host,
			PID:         pid,
			ProcessName: procName,
			URL:         fmt.Sprintf("http://localhost:%d", portNum),
		})
	}
	sort.Slice(ports, func(i, j int) bool {
		return ports[i].Port < ports[j].Port
	})
	return ports, nil
}

// KillPID terminates a process tree by PID (refuses system PIDs <= 100).
func KillPID(pid int) error {
	if pid <= 100 {
		return errors.New("refusing to kill protected system PID")
	}
	kill := exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(pid))
	kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return kill.Run()
}

func resolvePIDNames(ctx context.Context) map[int]string {
	out := map[int]string{}
	cmd := exec.CommandContext(ctx, "tasklist", "/FO", "CSV", "/NH")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return out
	}
	r := csv.NewReader(&stdout)
	rows, err := r.ReadAll()
	if err != nil {
		return out
	}
	for _, row := range rows {
		if len(row) < 2 {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(row[1]))
		if err == nil {
			out[pid] = row[0]
		}
	}
	return out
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
