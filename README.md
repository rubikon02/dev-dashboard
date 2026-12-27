# Dev Dashboard

Fast, keyboard-first Windows desktop manager for local repositories, disk footprint, IDE launching, dev servers, GitHub repo organization, and local Antigravity AI token & quota analytics — built with **Wails v2 (Go + Win32 `FindFirstFileExW`)** and **React 19 + TypeScript + Tailwind CSS v4**.

## Features
- **Fast Non-Admin Disk Scanner**: Parallel Win32 `FindFirstFileExW` (`FindExInfoBasic` + `FIND_FIRST_EX_LARGE_FETCH`) with instant startup from local cache and live background refresh.
- **WizTree-Style Disk Explorer**: Interactive squarified Treemap with subfolder drill-down, aligned folder tree with always-visible actions, largest-file audit, and direct Project Details access.
- **Strict Git Backup Audit & Activity Heatmap**: Checks remotes, staged/modified/untracked files, hidden stashes, unpushed commits across *all* local branches, detached HEAD reachability, GitHub-style contribution heatmap, and concurrent `git fetch --all --prune`.
- **GitHub Organizer & README Generator**: Auto-detects your logged-in GitHub CLI (`gh`) account, audits repo hygiene (description, topics, README, unnecessary tabs), provides a 1-click Publish wizard, and generates READMEs via template or any installed AI CLI (`gemini`, `claude`, `codex`, or custom command).
- **Organization Profiles & Private Rules**: Ships with neutral defaults plus a built-in **AGH ISI (PL)** preset selectable in **Settings → Project Organization**. You can also place personal org/project classification rules in `%APPDATA%\dev-dashboard\hints.json` (outside git).
- **Space Optimizer & Parallel Deleter**: Detects regenerable `node_modules`, `.next`, Unity `Library`/`Temp`/`Obj`, `.venv`, `target`, `bin`/`obj`, and `.gitignore`d items (protecting `.env*`). Includes sorting (`Size`, `Age`, `Files`, `Project`) and a clear 2-state **Recycle Bin / Permanent Delete** switch.
- **Smart Dev Servers & Ports Inspector**: Identifies listening localhost ports, classifies them into **Web Pages**, **APIs / TCP**, and **System / OS**, reads HTML `<title>`, and traces parent processes back to your local project folders.
- **AI Token Usage & Quota Advisor**: Reads local Antigravity transcripts (`~/.gemini/antigravity`) and optional Local AI logs (OpenCode / local Claude) in read-only mode, tracks active 5h & weekly cycles, Orchestrator planner/executor breakdowns, subscription ROI, and automatically infers projects for conversations started outside a workspace folder.
- **Smart IDE & Unity Launcher**: Auto-detects Antigravity IDE, VS Code, Cursor, JetBrains Toolbox IDEs, and exact Unity Editor versions from `ProjectSettings/ProjectVersion.txt`, with a unified icon split-button.
- **Keyboard-First UX**: Command Palette (`Ctrl+K`), Shortcuts Cheatsheet (`Ctrl+/` or `?`), row navigation (`↑`/`↓` or `j`/`k`), and 1-key quick actions (`o` IDE, `e` Explorer, `t` Terminal, `g` GitHub, `f` Fetch, `c` Cleanup, `p` Pin).

## Prerequisites
- **Windows 10/11** *(macOS is not yet supported natively — see note below)*
- **Go 1.26+**, **Node.js + pnpm**, and **Wails v2 CLI**: `go install github.com/wailsapp/wails/v2/cmd/wails@latest`
- **Git** and optionally **GitHub CLI (`gh`)** logged in via `gh auth login` (your GitHub username is auto-detected on first check).
- Optional: **Antigravity IDE** (`~/.gemini/antigravity` is read automatically if present).

## Build & Run
```powershell
# Run unit tests
go test -count=1 ./...

# Build native Windows executable (build\bin\dev-dashboard.exe)
wails build

# Development hot-reload mode
wails dev
```

On first launch, open **Settings (`Ctrl+,`)** to pick your workspace root folder(s), check detected tools (`git`, `gh`, AI CLIs), and optionally load the **AGH ISI (PL)** organization preset.

## Privacy & Local Storage
- All configuration, cache, and optional custom `hints.json` rules live locally in `%APPDATA%\dev-dashboard\`.
- No tokens or credentials are stored by Dev Dashboard; GitHub operations delegate directly to your local `gh` CLI session.

## Platform Note (macOS)
The React frontend, `internal/aiusage`, `internal/config`, `internal/organizer`, and most of `internal/gitops` are cross-platform, but the disk scanner (`FindFirstFileExW`), Recycle Bin (`SHFileOperationW`), process/port inspector (`netstat`/`taskkill`/PowerShell CIM), IDE launcher paths, and `SysProcAttr.HideWindow` calls are currently Windows-only. Adding macOS support would require `*_darwin.go` implementations for those 4 subsystems.
