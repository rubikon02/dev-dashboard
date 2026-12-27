import {
  Activity,
  Cloud,
  Cpu,
  FolderGit2,
  HardDrive,
  Keyboard,
  Moon,
  Play,
  RefreshCw,
  Search,
  Settings,
  Sparkles,
  Sun,
  DownloadCloud,
} from "lucide-react";
import { APP_VERSION } from "../changelog";
import { AppView, cn } from "../lib/utils";
import { Button, Kbd } from "./ui/primitives";

interface HeaderBarProps {
  activeView: AppView;
  onChangeView: (v: AppView) => void;
  onOpenCommandPalette: () => void;
  onFetchAll: () => void;
  onCancelFetch: () => void;
  fetchActive: boolean;
  onRescan: () => void;
  scanActive: boolean;
  onOpenShortcuts: () => void;
  onOpenSettings: () => void;
  onOpenChangelog: () => void;
  hasUnreadChangelog: boolean;
  hasUpdate: boolean;
  onOpenPorts: () => void;
  runningCount: number;
  theme: string;
  onToggleTheme: () => void;
}

export function HeaderBar({
  activeView,
  onChangeView,
  onOpenCommandPalette,
  onFetchAll,
  onCancelFetch,
  fetchActive,
  onRescan,
  scanActive,
  onOpenShortcuts,
  onOpenSettings,
  onOpenChangelog,
  hasUnreadChangelog,
  hasUpdate,
  onOpenPorts,
  runningCount,
  theme,
  onToggleTheme,
}: HeaderBarProps) {
  const navItems: { id: AppView; label: string; kbd: string; icon: React.ReactNode }[] = [
    { id: "projects", label: "Projects", kbd: "1", icon: <FolderGit2 className="h-3.5 w-3.5" /> },
    { id: "disk", label: "Disk", kbd: "2", icon: <HardDrive className="h-3.5 w-3.5" /> },
    { id: "optimizer", label: "Optimizer", kbd: "3", icon: <Sparkles className="h-3.5 w-3.5" /> },
    { id: "activity", label: "Activity", kbd: "4", icon: <Activity className="h-3.5 w-3.5" /> },
    { id: "github", label: "GitHub", kbd: "5", icon: <Cloud className="h-3.5 w-3.5" /> },
    { id: "ai", label: "AI Usage", kbd: "6", icon: <Cpu className="h-3.5 w-3.5" /> },
  ];

  return (
    <header className="h-13 shrink-0 border-b border-[var(--border-subtle)] bg-[var(--bg-surface)]/95 backdrop-blur px-3 lg:px-4 flex items-center justify-between gap-2 lg:gap-3 min-w-0">
      <div className="flex items-center gap-2 lg:gap-3 shrink-0">
        <div className="flex items-center gap-2 shrink-0">
          <img
            src="/appicon.png"
            alt="Dev Dashboard"
            className="h-7 w-7 shrink-0"
          />
          <span className="font-semibold text-sm tracking-tight whitespace-nowrap hidden xl:inline">
            Dev Dashboard
          </span>
          <button
            type="button"
            onClick={onOpenChangelog}
            title={
              hasUpdate
                ? "New update available! Click to view changelog & update"
                : "Changelog & Updates"
            }
            className={cn(
              "relative inline-flex items-center gap-1 rounded-md border px-1.5 py-0.5 font-mono text-[10px] font-medium transition-colors cursor-pointer shrink-0",
              hasUpdate
                ? "border-emerald-500/50 bg-emerald-500/15 text-emerald-500 hover:bg-emerald-500/25"
                : hasUnreadChangelog
                ? "border-violet-500/40 bg-violet-500/15 text-violet-400 hover:bg-violet-500/25"
                : "border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-muted)] hover:text-[var(--text-primary)]"
            )}
          >
            <span>v{APP_VERSION}</span>
            {(hasUpdate || hasUnreadChangelog) && (
              <span
                className={cn(
                  "h-1.5 w-1.5 rounded-full animate-pulse",
                  hasUpdate ? "bg-emerald-500" : "bg-violet-500"
                )}
              />
            )}
          </button>
        </div>

        <nav className="flex items-center gap-0.5 rounded-lg bg-[var(--bg-elevated)] p-0.5 border border-[var(--border-subtle)] shrink-0">
          {navItems.map((item) => {
            const active = activeView === item.id;
            return (
              <button
                key={item.id}
                onClick={() => onChangeView(item.id)}
                title={`${item.label} (${item.kbd})`}
                className={cn(
                  "flex items-center gap-1.5 rounded-md px-2 lg:px-2.5 py-1 text-xs font-medium whitespace-nowrap transition-colors cursor-pointer",
                  active
                    ? "bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-xs"
                    : "text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                )}
              >
                {item.icon}
                <span>{item.label}</span>
              </button>
            );
          })}
        </nav>
      </div>

      <button
        onClick={onOpenCommandPalette}
        title="Search projects or run command (Ctrl+K)"
        className="flex-1 min-w-[120px] max-w-sm h-8 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)] hover:border-[var(--border-strong)] px-2.5 flex items-center justify-between gap-2 text-xs text-[var(--text-muted)] transition-colors cursor-pointer"
      >
        <span className="flex items-center gap-2 min-w-0">
          <Search className="h-3.5 w-3.5 shrink-0" />
          <span className="truncate hidden xl:inline">Search projects or run command...</span>
          <span className="truncate xl:hidden">Search...</span>
        </span>
        <Kbd className="hidden lg:inline-flex shrink-0">Ctrl+K</Kbd>
      </button>

      <div className="flex items-center gap-1 shrink-0">
        {fetchActive ? (
          <Button variant="outline" size="sm" onClick={onCancelFetch} title="Cancel mass fetch">
            <DownloadCloud className="h-3.5 w-3.5 animate-pulse text-sky-500" />
            <span className="hidden xl:inline">Cancel Fetch</span>
          </Button>
        ) : (
          <Button variant="default" size="sm" onClick={onFetchAll} title="Fetch all remotes (Shift+F)">
            <DownloadCloud className="h-3.5 w-3.5" />
            <span className="hidden xl:inline">Fetch All</span>
            <Kbd className="hidden 2xl:inline-flex">⇧F</Kbd>
          </Button>
        )}

        <Button variant="default" size="sm" onClick={onRescan} disabled={scanActive} title="Rescan workspace (Ctrl+R)">
          <RefreshCw className={cn("h-3.5 w-3.5", scanActive && "animate-spin text-sky-500")} />
          <span className="hidden xl:inline">Rescan</span>
        </Button>

        <Button
          variant="default"
          size="sm"
          onClick={onOpenPorts}
          title="Running Dev Servers & Active Localhost Ports"
          className={cn(runningCount > 0 && "border-emerald-500/40 text-emerald-500")}
        >
          <Play className={cn("h-3 w-3", runningCount > 0 && "fill-emerald-500")} />
          <span className="hidden xl:inline">Servers</span>
          {runningCount > 0 && <span className="tabular-nums font-semibold">{runningCount}</span>}
        </Button>

        <Button variant="ghost" size="icon" onClick={onOpenShortcuts} title="Keyboard shortcuts (Ctrl+/)">
          <Keyboard className="h-4 w-4" />
        </Button>

        <Button variant="ghost" size="icon" onClick={onToggleTheme} title="Toggle dark/light theme">
          {theme === "light" ? <Moon className="h-4 w-4" /> : <Sun className="h-4 w-4" />}
        </Button>

        <Button variant="ghost" size="icon" onClick={onOpenSettings} title="Settings (Ctrl+,)">
          <Settings className="h-4 w-4" />
        </Button>
      </div>
    </header>
  );
}
