# Dev Dashboard

Fast, keyboard-first cross-platform desktop manager for **Windows, macOS, and Linux** — organize local repositories, disk footprint, IDE launching, dev servers, GitHub repos, and local Antigravity AI token & quota analytics, built with **Wails v2 (Go)** and **React 19 + TypeScript + Tailwind CSS v4**.

## Features
- **Fast Non-Admin Disk Scanner**: Parallel Win32 `FindFirstFileExW` (`FindExInfoBasic` + `FIND_FIRST_EX_LARGE_FETCH`) on Windows and concurrent `os.ReadDir` on macOS/Linux, with instant startup from local cache and live background refresh.
- **WizTree-Style Disk Explorer**: Interactive squarified Treemap with subfolder drill-down, aligned folder tree with always-visible actions, largest-file audit, and direct Project Details access.
- **Strict Git Backup Audit & Activity Heatmap**: Checks remotes, staged/modified/untracked files, hidden stashes, unpushed commits across *all* local branches, detached HEAD reachability, GitHub-style contribution heatmap, and concurrent `git fetch --all --prune`.
- **GitHub Organizer & README Generator**: Auto-detects your logged-in GitHub CLI (`gh`) account, audits repo hygiene (description, topics, README, unnecessary tabs), provides a 1-click Publish wizard, and generates READMEs via template or any installed AI CLI (`gemini`, `claude`, `codex`, or custom command).
- **Organization Profiles & Private Rules**: Ships with neutral defaults plus a built-in **AGH ISI (PL)** preset selectable in **Settings → Project Organization**. You can also place personal org/project classification rules in `hints.json` inside your local config directory (outside git).
- **Space Optimizer & Parallel Deleter**: Detects regenerable `node_modules`, `.next`, Unity `Library`/`Temp`/`Obj`, `.venv`, `target`, `bin`/`obj`, and `.gitignore`d items (protecting `.env*`). Includes sorting (`Size`, `Age`, `Files`, `Project`) and a clear 2-state **Recycle Bin / Permanent Delete** switch.
- **Smart Dev Servers & Ports Inspector**: Identifies listening localhost ports, classifies them into **Web Pages**, **APIs / TCP**, and **System / OS**, reads HTML `<title>`, and traces parent processes back to your local project folders.
- **AI Token Usage & Quota Advisor**: Reads local Antigravity transcripts (`~/.gemini/antigravity`) and optional Local AI logs (OpenCode / local Claude) in read-only mode, tracks active 5h & weekly cycles, Orchestrator planner/executor breakdowns, subscription ROI, and automatically infers projects for conversations started outside a workspace folder.
- **Smart IDE & Unity Launcher**: Auto-detects Antigravity IDE, VS Code, Cursor, JetBrains Toolbox IDEs, and exact Unity Editor versions from `ProjectSettings/ProjectVersion.txt`, with a unified icon split-button.
- **Changelog & Release Updater**: Clickable version badge in the header with unread/update indicator, release checks against GitHub Releases, and 1-click in-app self-update on Windows (release download link on macOS/Linux).
- **Keyboard-First UX**: Command Palette (`Ctrl+K`), Shortcuts Cheatsheet (`Ctrl+/` or `?`), row navigation (`↑`/`↓` or `j`/`k`), and 1-key quick actions (`o` IDE, `e` Explorer, `t` Terminal, `g` GitHub, `f` Fetch, `c` Cleanup, `p` Pin).

## Downloads
Grab prebuilt binaries from the [latest GitHub Release](https://github.com/rubikon02/dev-dashboard/releases/latest):

- **Windows (x64)**: `dev-dashboard-windows-amd64.exe` — standalone portable executable with 1-click in-app self-updater.
- **macOS (Apple Silicon / Intel)**: `dev-dashboard-macos-arm64.zip` and `dev-dashboard-macos-amd64.zip`.
  - *Note*: Prebuilt macOS bundles are unsigned. If Gatekeeper blocks first launch, run `xattr -cr "dev-dashboard.app"` or open via **Right-click → Open**.
- **Linux (x64)**: `dev-dashboard-linux-amd64.tar.gz` — built with `-tags webkit2_41`; requires `libgtk-3-0` and `libwebkit2gtk-4.1-0` (installed by default on most modern distros including Ubuntu 24.04+, Fedora, Arch, and Debian 12/13).

## Prerequisites
- **Windows 10/11**, **macOS 12+**, or **Linux** (with GTK 3 & WebKit2GTK 4.1)
- **Go 1.26+**, **Node.js + pnpm**, and **Wails v2 CLI**: `go install github.com/wailsapp/wails/v2/cmd/wails@latest`
- On **Linux (Debian/Ubuntu)** for building from source:
  ```bash
  sudo apt-get update && sudo apt-get install -y libgtk-3-dev libwebkit2gtk-4.1-dev pkg-config
  ```
- **Git** and optionally **GitHub CLI (`gh`)** logged in via `gh auth login` (your GitHub username is auto-detected on first check).
- Optional: **Antigravity IDE** (`~/.gemini/antigravity` is read automatically if present).

## Build & Run
```bash
# Run unit tests (on Linux with WebKit2GTK 4.1, add -tags webkit2_41)
go test -count=1 ./...

# Build native executable/bundle:
#   Windows / macOS:
wails build
#   Linux (WebKit2GTK 4.1):
wails build -tags webkit2_41

# Development hot-reload mode (add -tags webkit2_41 on Linux)
wails dev
```

On first launch, open **Settings (`Ctrl+,`)** to pick your workspace root folder(s), check detected tools (`git`, `gh`, AI CLIs), and optionally load the **AGH ISI (PL)** organization preset.

## Privacy & Local Storage
- All configuration, cache, and optional custom `hints.json` rules stay locally on your machine:
  - **Windows**: `%APPDATA%\dev-dashboard\`
  - **macOS**: `~/Library/Application Support/dev-dashboard/`
  - **Linux**: `~/.config/dev-dashboard/`
- No tokens or credentials are stored by Dev Dashboard; GitHub operations delegate directly to your local `gh` CLI session.

## Platform Support
Dev Dashboard uses platform-specific native backends across all three operating systems:

| Subsystem | Windows | macOS | Linux |
| --- | --- | --- | --- |
| **Disk scanner** | Parallel Win32 `FindFirstFileExW` | Concurrent `os.ReadDir` | Concurrent `os.ReadDir` |
| **Trash / Recycle Bin** | `SHFileOperationW` | `~/.Trash` | XDG Trash (`~/.local/share/Trash/files`) |
| **IDE & file launcher** | Registry / AppData / Toolbox + Explorer & Windows Terminal | `/Applications` + `open` + AppleScript / Terminal | `PATH` + `xdg-open` + common terminal emulators |
| **Dev servers & ports** | `netstat` / CIM / `taskkill` | `lsof` / `ps` / `SIGTERM` | `lsof` / `ps` / `SIGTERM` |
| **AI & CLI discovery** | Standard Windows paths + `PATH` | Homebrew, `~/.local/bin`, `~/.bun/bin`, `nvm`, `~/Library/Application Support` | `~/.local/bin`, `~/.bun/bin`, `nvm`, XDG dirs |
| **Updater** | GitHub Releases check + 1-click self-replace | GitHub Releases check + opens release asset link | GitHub Releases check + opens release asset link |
