//go:build !windows

package runner

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func buildShellCommand(execCmdStr string) *exec.Cmd {
	return exec.Command("sh", "-c", execCmdStr)
}

func listRawListeningPorts(ctx context.Context) ([]rawListeningPort, error) {
	// Works natively on macOS and most Linux distributions; degrades cleanly if lsof is absent.
	cmd := exec.CommandContext(ctx, "lsof", "-nP", "-iTCP", "-sTCP:LISTEN", "-Fpcn")
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return []rawListeningPort{}, nil
	}
	var out []rawListeningPort
	curPID := 0
	curName := ""
	sc := bufio.NewScanner(&stdout)
	for sc.Scan() {
		line := sc.Text()
		if len(line) < 2 {
			continue
		}
		switch line[0] {
		case 'p':
			if pid, err := strconv.Atoi(line[1:]); err == nil {
				curPID = pid
				curName = ""
			}
		case 'c':
			curName = line[1:]
		case 'n':
			addr := line[1:]
			colon := strings.LastIndex(addr, ":")
			if colon < 0 || curPID <= 4 {
				continue
			}
			portNum, err := strconv.Atoi(addr[colon+1:])
			if err != nil || portNum < 1024 || portNum >= 49152 {
				continue
			}
			out = append(out, rawListeningPort{
				port:         portNum,
				address:      addr[:colon],
				pid:          curPID,
				fallbackName: curName,
			})
		}
	}
	return out, nil
}

func resolveProcessTable(ctx context.Context) map[int]procMeta {
	pctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	out := map[int]procMeta{}
	cmd := exec.CommandContext(pctx, "ps", "-axo", "pid=,ppid=,comm=,args=")
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return out
	}
	sc := bufio.NewScanner(&stdout)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 3 {
			continue
		}
		pid, err1 := strconv.Atoi(fields[0])
		ppid, err2 := strconv.Atoi(fields[1])
		if err1 != nil || err2 != nil {
			continue
		}
		name := fields[2]
		args := ""
		if len(fields) > 3 {
			args = strings.Join(fields[3:], " ")
		}
		out[pid] = procMeta{PID: pid, PPID: ppid, Name: name, ExecutablePath: name, CommandLine: args}
	}
	return out
}

// KillPID terminates a process by PID on macOS/Linux (refuses system PIDs <= 100).
func KillPID(pid int) error {
	if pid <= 100 {
		return errors.New("refusing to kill protected system PID")
	}
	return syscall.Kill(pid, syscall.SIGTERM)
}
