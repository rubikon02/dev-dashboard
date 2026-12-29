package runner

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"

	"dev-dashboard/internal/types"
)

func TestDetectScriptsAndKillGuard(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pnpm-lock.yaml"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"scripts":{"dev":"next dev","build":"next build"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docker-compose.yml"), []byte("services:\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	scripts := DetectScripts(dir)
	if len(scripts) < 4 {
		t.Fatalf("expected >= 4 scripts, got %+v", scripts)
	}
	foundPnpmDev := false
	for _, s := range scripts {
		if s.ID == "node:dev" && s.Source == "pnpm" {
			foundPnpmDev = true
		}
	}
	if !foundPnpmDev {
		t.Fatalf("expected pnpm node:dev script, got %+v", scripts)
	}

	if err := KillPID(4); err == nil {
		t.Fatal("expected KillPID to refuse protected system PID <= 100")
	}
}

func TestExtractHTMLTitle(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"normal", "<html><head><title>Local AI Stack &amp; Monitor</title></head></html>", "Local AI Stack & Monitor"},
		{"after comment", "<!-- fake <title>tags.</title> --><title data-sm>OpenCode\n  Web</title>", "OpenCode Web"},
		{"empty", "<html><body>hello</body></html>", ""},
		{"truncated", "<title>ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789abcdefghijklmnopqrstuvwxyz0123456789extra</title>", "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789abcdefghijklmnopqrstuvwxyz01…"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := extractHTMLTitle(tc.body); got != tc.want {
				t.Fatalf("extractHTMLTitle() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestClassifyHTTPProbeAndLiveServers(t *testing.T) {
	if k := classifyHTTPProbe(0, "", http.ErrHandlerTimeout); k != "tcp" {
		t.Fatalf("expected tcp on error, got %s", k)
	}
	if k := classifyHTTPProbe(200, "text/html; charset=utf-8", nil); k != "web" {
		t.Fatalf("expected web for text/html, got %s", k)
	}
	if k := classifyHTTPProbe(404, "application/json", nil); k != "api" {
		t.Fatalf("expected api for json 404, got %s", k)
	}

	webSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<!doctype html><html><head><title>My Dashboard</title></head></html>"))
	}))
	defer webSrv.Close()
	wu, _ := url.Parse(webSrv.URL)
	wp, _ := strconv.Atoi(wu.Port())

	lpWeb := types.ListeningPort{Port: wp, Address: "127.0.0.1"}
	probeListeningPort(context.Background(), webSrv.Client(), &lpWeb)
	if lpWeb.Kind != "web" || lpWeb.PageTitle != "My Dashboard" || lpWeb.HTTPStatus != 200 {
		t.Fatalf("unexpected web probe result: %+v", lpWeb)
	}

	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"not found"}`))
	}))
	defer apiSrv.Close()
	au, _ := url.Parse(apiSrv.URL)
	ap, _ := strconv.Atoi(au.Port())

	lpAPI := types.ListeningPort{Port: ap, Address: "127.0.0.1"}
	probeListeningPort(context.Background(), apiSrv.Client(), &lpAPI)
	if lpAPI.Kind != "api" || lpAPI.HTTPStatus != 404 || lpAPI.ContentType != "application/json" {
		t.Fatalf("unexpected api probe result: %+v", lpAPI)
	}
}

func TestMatchProjectFromProcessChain(t *testing.T) {
	root := "/home/dev"
	if runtime.GOOS == "windows" {
		root = `C:\dev`
	}
	pAI := filepath.Join(root, "local-ai-stack")
	pSki := filepath.Join(root, "ski")
	pSkiAdmin := filepath.Join(root, "ski-admin")
	pUnscanned := filepath.Join(root, "unscanned-app")

	projects := []types.Project{
		{Name: "local-ai-stack", Path: pAI},
		{Name: "ski", Path: pSki},
		{Name: "ski-admin", Path: pSkiAdmin},
	}
	roots := []string{root}

	procs := map[int]procMeta{
		100:   {PID: 100, PPID: 11800, Name: "llama-swap.exe", ExecutablePath: filepath.Join(pAI, "bin", "llama-swap", "llama-swap.exe"), CommandLine: "--config " + filepath.Join(pAI, "config", "llama-swap.yaml")},
		200:   {PID: 200, PPID: 201, Name: "python.exe", ExecutablePath: `/usr/bin/python3`, CommandLine: `-m uvicorn backend.server:app --port 8000`},
		201:   {PID: 201, PPID: 202, Name: "python.exe", ExecutablePath: filepath.Join(pSki, ".venv", "bin", "python"), CommandLine: `-m uvicorn backend.server:app`},
		202:   {PID: 202, PPID: 11800, Name: "powershell.exe", ExecutablePath: `/bin/sh`, CommandLine: `-c "` + filepath.Join(pSki, "start.sh") + `"`},
		300:   {PID: 300, PPID: 11800, Name: "node.exe", ExecutablePath: `/usr/bin/node`, CommandLine: "node " + filepath.Join(pSkiAdmin, "server.js")},
		400:   {PID: 400, PPID: 11800, Name: "tool.exe", ExecutablePath: filepath.Join(pUnscanned, "bin", "tool.exe"), CommandLine: ""},
		11800: {PID: 11800, PPID: 1, Name: "explorer.exe"},
	}

	if n, p := matchProjectFromProcessChain(100, procs, projects, roots); n != "local-ai-stack" || p != pAI {
		t.Fatalf("expected local-ai-stack (%q), got %q (%q)", pAI, n, p)
	}
	if n, p := matchProjectFromProcessChain(200, procs, projects, roots); n != "ski" || p != pSki {
		t.Fatalf("expected ski from parent chain (%q), got %q (%q)", pSki, n, p)
	}
	if n, p := matchProjectFromProcessChain(300, procs, projects, roots); n != "ski-admin" || p != pSkiAdmin {
		t.Fatalf("expected ski-admin (boundary/longest match) (%q), got %q (%q)", pSkiAdmin, n, p)
	}
	if n, p := matchProjectFromProcessChain(400, procs, projects, roots); n != "unscanned-app" || p != pUnscanned {
		t.Fatalf("expected root fallback unscanned-app (%q), got %q (%q)", pUnscanned, n, p)
	}
}
