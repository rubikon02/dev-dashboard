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
    <header className="h-13 shrink-0 border-b border-[var(--border-subtle)] bg-[var(--bg-surface)]/95 backdrop-blur px-4 flex items-center justify-between gap-3">
      <div className="flex items-center gap-4">
        <div className="flex items-center gap-2">
          <div className="h-7 w-7 rounded-lg bg-gradient-to-br from-sky-500 to-indigo-600 flex items-center justify-center text-white font-bold text-xs shadow-sm">
            DD
          </div>
          <span className="font-semibold text-sm tracking-tight hidden sm:inline">Dev Dashboard</span>
        </div>

        <nav className="flex items-center gap-1 rounded-lg bg-[var(--bg-elevated)] p-0.5 border border-[var(--border-subtle)]">
          {navItems.map((item) => {
            const active = activeView === item.id;
            return (
              <button
                key={item.id}
                onClick={() => onChangeView(item.id)}
                className={cn(
                  "flex items-center gap-1.5 rounded-md px-2.5 py-1 text-xs font-medium transition-colors cursor-pointer",
                  active
                    ? "bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-xs"
                    : "text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                )}
              >
                {item.icon}
                <span>{item.label}</span>
                <Kbd className="hidden md:inline-flex opacity-70">{item.kbd}</Kbd>
              </button>
            );
          })}
        </nav>
      </div>

      <button
        onClick={onOpenCommandPalette}
        className="flex-1 max-w-md h-8 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)] hover:border-[var(--border-strong)] px-3 flex items-center justify-between text-xs text-[var(--text-muted)] transition-colors cursor-pointer"
      >
        <span className="flex items-center gap-2 truncate">
          <Search className="h-3.5 w-3.5 shrink-0" />
          <span className="truncate">Search projects or run command...</span>
        </span>
        <Kbd>Ctrl+K</Kbd>
      </button>

      <div className="flex items-center gap-1.5">
        {fetchActive ? (
          <Button variant="outline" size="sm" onClick={onCancelFetch} title="Cancel mass fetch">
            <DownloadCloud className="h-3.5 w-3.5 animate-pulse text-sky-500" />
            <span>Cancel Fetch</span>
          </Button>
        ) : (
          <Button variant="default" size="sm" onClick={onFetchAll} title="Fetch all remotes (Shift+F)">
            <DownloadCloud className="h-3.5 w-3.5" />
            <span className="hidden lg:inline">Fetch All</span>
            <Kbd className="hidden xl:inline-flex">⇧F</Kbd>
          </Button>
        )}

        <Button variant="default" size="sm" onClick={onRescan} disabled={scanActive} title="Rescan workspace (Ctrl+R)">
          <RefreshCw className={cn("h-3.5 w-3.5", scanActive && "animate-spin text-sky-500")} />
          <span className="hidden lg:inline">Rescan</span>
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
