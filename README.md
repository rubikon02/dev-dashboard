# Dev Dashboard

Fast, keyboard-first Windows desktop manager for local repositories, disk footprint, IDE launching, and artifact cleanup — built with **Wails v2 (Go + Win32 `FindFirstFileExW`)** and **React 19 + TypeScript + Tailwind CSS v4**.

## Features
- **Fast Non-Admin Disk Scanner**: Parallel Win32 `FindFirstFileExW` (`FindExInfoBasic` + `FIND_FIRST_EX_LARGE_FETCH`) with instant startup from local cache and live background refresh.
- **WizTree-Style Disk Explorer**: Interactive squarified Treemap with subfolder drill-down and synchronized tree view.
- **Strict Git Backup Audit**: Checks remotes, staged/modified/untracked files, hidden stashes, unpushed commits across *all* local branches, and detached HEAD reachability.
- **Activity Pulse & Mass Fetch**: Concurrent `git fetch --all --prune` showing both local HEAD freshness and newer commits on any remote branch, plus ownership indicator (`rubikon02` vs external).
- **Space Optimizer & Parallel Deleter**: Detects regenerable `node_modules`, `.next`, Unity `Library`/`Temp`/`Obj`, `.venv`, `target`, `bin`/`obj`, and `.gitignore`d items (protecting `.env*` and sensitive files). Uses atomic `Rename` + parallel `\\?\` deletion in the background.
- **Safe Project Delete**: Enforces self-protection for `dev-dashboard`, audits backup readiness, warns about local-only sensitive gitignored files, and provides inline Quick Commit & Push.
- **Smart IDE & Unity Launcher**: Auto-detects Antigravity IDE, VS Code, Cursor, JetBrains Toolbox IDEs (selected by project stack), and exact Unity Editor versions from `ProjectSettings/ProjectVersion.txt`.
- **Keyboard-First UX**: Command Palette (`Ctrl+K`), Shortcuts Cheatsheet (`Ctrl+/` or `?`), row navigation (`↑`/`↓` or `j`/`k`), and 1-key quick actions (`o` IDE, `e` Explorer, `t` Terminal, `g` GitHub, `f` Fetch, `c` Cleanup, `p` Pin).

## Build & Run
```powershell
# Run Go tests
go test -v ./...

# Build native Windows executable (build\bin\dev-dashboard.exe)
wails build

# Development hot-reload mode
wails dev
```
