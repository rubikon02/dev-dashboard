//go:build windows

package runner

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"dev-dashboard/internal/sysproc"
)

func buildShellCommand(execCmdStr string) *exec.Cmd {
	return exec.Command("cmd.exe", "/c", execCmdStr)
}

func listRawListeningPorts(ctx context.Context) ([]rawListeningPort, error) {
	cmd := exec.CommandContext(ctx, "netstat", "-ano", "-p", "TCP")
	sysproc.HideWindow(cmd)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	var out []rawListeningPort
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
		out = append(out, rawListeningPort{port: portNum, address: host, pid: pid})
	}
	return out, nil
}

func resolveProcessTable(ctx context.Context) map[int]procMeta {
	pctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	cmd := exec.CommandContext(pctx, "powershell", "-NoProfile", "-NonInteractive", "-Command",
		"Get-CimInstance Win32_Process | Select-Object ProcessId,ParentProcessId,Name,ExecutablePath,CommandLine | ConvertTo-Json -Compress")
	sysproc.HideWindow(cmd)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err == nil {
		raw := bytes.TrimSpace(stdout.Bytes())
		if len(raw) > 0 {
			type cimRow struct {
				ProcessId       int    `json:"ProcessId"`
				ParentProcessId int    `json:"ParentProcessId"`
				Name            string `json:"Name"`
				ExecutablePath  string `json:"ExecutablePath"`
				CommandLine     string `json:"CommandLine"`
			}
			var rows []cimRow
			if raw[0] == '[' {
				if json.Unmarshal(raw, &rows) == nil && len(rows) > 0 {
					out := make(map[int]procMeta, len(rows))
					for _, r := range rows {
						out[r.ProcessId] = procMeta{
							PID:            r.ProcessId,
							PPID:           r.ParentProcessId,
							Name:           r.Name,
							ExecutablePath: r.ExecutablePath,
							CommandLine:    r.CommandLine,
						}
					}
					return out
				}
			} else if raw[0] == '{' {
				var single cimRow
				if json.Unmarshal(raw, &single) == nil && single.ProcessId > 0 {
					return map[int]procMeta{
						single.ProcessId: {
							PID:            single.ProcessId,
							PPID:           single.ParentProcessId,
							Name:           single.Name,
							ExecutablePath: single.ExecutablePath,
							CommandLine:    single.CommandLine,
						},
					}
				}
			}
		}
	}

	names := resolvePIDNames(ctx)
	out := make(map[int]procMeta, len(names))
	for pid, name := range names {
		out[pid] = procMeta{PID: pid, Name: name}
	}
	return out
}

func resolvePIDNames(ctx context.Context) map[int]string {
	out := map[int]string{}
	cmd := exec.CommandContext(ctx, "tasklist", "/FO", "CSV", "/NH")
	sysproc.HideWindow(cmd)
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

// KillPID terminates a process tree by PID (refuses system PIDs <= 100).
func KillPID(pid int) error {
	if pid <= 100 {
		return errors.New("refusing to kill protected system PID")
	}
	kill := exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(pid))
	sysproc.HideWindow(kill)
	return kill.Run()
}
