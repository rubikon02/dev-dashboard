# AGENTS.md — Dev Dashboard Engineering Guide

## Overview
**Dev Dashboard** is a native Windows desktop application built with **Wails v2 (Go)** + **React 19 / TypeScript / Tailwind CSS v4 / Vite** for managing local projects, git backups, disk footprint, IDE launching, dev servers, `.env` secrets, GitHub cloud repositories, and local Gemini / Antigravity AI token & quota analytics.

## Repository Layout
- `main.go` — Wails v2 application entry point (`OnStartup`, `OnShutdown`, dark `#09090b` window).
- `app.go` — Bound `App` facade exposed to the frontend; emits Wails runtime events (`scan:progress`, `scan:complete`, `fetch:progress`, `delete:progress`, `runner:update`).
- `internal/types/types.go` — All shared structs serialized between Go and TypeScript.
- `internal/config/config.go` — Atomic JSON config & snapshot cache store in `%APPDATA%\dev-dashboard\`.
- `internal/scanner/` —
  - `win32_walk.go`: Non-admin parallel Win32 `FindFirstFileExW` (`FindExInfoBasic` + `FIND_FIRST_EX_LARGE_FETCH`) disk scanner with `\\?\` long paths.
  - `discovery.go`: Project/container discovery, Unity `ProjectVersion.txt` parsing, stack & tool detection, self-protection (`DetectSelfProjectPath`).
  - `artifacts.go`: Smart Artifacts (`node_modules`, `Library`, `.venv`, etc.) + `git status --ignored=matching` with `.env*`/secret protection.
  - `deleter.go`: Self/root-guarded atomic `Rename` to `.devdash-trash-*` + parallel background `\\?\` deletion (clears `FILE_ATTRIBUTE_READONLY`), plus Windows Recycle Bin (`SHFileOperationW`).
  - `large_files.go`, `env_inspector.go`, `health.go`: Large file & LFS audit, `.env*` parser/exporter, dependency & venv/Unity health checks.
- `internal/gitops/` — Concurrent git inspector, mass `fetch`, `stash` & branch management, conflict-free `pull --ff-only`, inline diffs, `gh` GitHub integration, and Activity heatmap/rhythm aggregation.
- `internal/launcher/launcher.go` — Auto-detection & detached launching of Antigravity IDE, VS Code, Cursor, JetBrains Toolbox, Terminal, Explorer, and exact Unity versions.
- `internal/runner/runner.go` — Script detection (`package.json`, `docker-compose`, `wails`, `go`), managed dev server runner with localhost URL detection & `taskkill /F /T` cleanup, plus local listening dev ports inspector.
- `internal/aiusage/` — Local read-only Antigravity (`conversation_summaries.db` via pure-Go `modernc.org/sqlite` + `transcript.jsonl`) & Gemini CLI (`~/.gemini/tmp/*/chats/session-*.json`) token collector, 5-hour rolling window & weekly quota analyzer, 1-click quota calibration, and model/effort optimization advisor.
- `frontend/` — React 19 + TS + Tailwind v4 (`pnpm`, `@tanstack/react-table` v8, `cmdk`, Radix UI, Lucide). Generated Wails bindings live in `frontend/wailsjs/`.

## Common Commands
```powershell
# Run all Go unit + integration tests (uncached)
go test -count=1 ./...

# Regenerate Wails TypeScript bindings after changing app.go or internal/types/types.go
& "$env:USERPROFILE\go\bin\wails.exe" generate module

# Frontend TypeScript check & Vite build
Push-Location frontend; pnpm exec tsc --noEmit; pnpm run build; Pop-Location

# Full production Windows binary (outputs build\bin\dev-dashboard.exe)
& "$env:USERPROFILE\go\bin\wails.exe" build
```

## Critical Invariants
1. **Never return `nil` Go slices in Wails-bound methods or `types.*` structs**: Go `nil` slices serialize as JSON `null`, which breaks `.length` / `.map()` in TypeScript. Always initialize empty slices (`make([]T, 0)` or `[]T{}`).
2. **Win32 `WIN32_FIND_DATAW` exact size**: `win32FindDataW` in `internal/scanner/win32_walk.go` must remain exactly **592 bytes** on `windows/amd64` (`TestWin32FindDataLayout` enforces this). Do not substitute `golang.org/x/sys/windows.Win32finddata`.
3. **Silent non-blocking `git` invocations**: Every `exec.Command` for `git` / `gh` / `.cmd` launchers MUST set `HideWindow: true`, `GIT_TERMINAL_PROMPT=0`, `GCM_INTERACTIVE=never`, explicit context timeouts, and `-c core.quotepath=false` (preserves UTF-8 Polish branch/file names).
4. **`git for-each-ref` delimiter**: Use `%1f` (not `%x1f`) in `git for-each-ref --format=...`.
5. **Deletion safety**: Every delete/clean/clone operation must validate paths against `Deleter` / configured `RootDirs` and strictly reject `IsSelf` (`dev-dashboard`) or workspace root paths. Tests for deletion/git mutations must ONLY operate inside `t.TempDir()`.
6. **Prevent table hover/click flicker**: Keep `ProjectTable` wrapped in `React.memo`, keep callbacks passed to `ProjectTable` memoized (`useCallback`), and throttle backend progress events (`>= 200ms`) so background scans never reset table DOM/menus.
7. **Frontend package manager**: `frontend/pnpm-workspace.yaml` allows `esbuild` and `@tailwindcss/oxide` build scripts for `pnpm v12`. Use `pnpm`, not `npm`.
