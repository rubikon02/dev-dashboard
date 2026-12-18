import { CheckCircle2, DownloadCloud, Loader2, Trash2, X, AlertCircle } from "lucide-react";
import { DeleteJobState, FetchProgressState, ScanProgressState, ToastItem } from "../hooks/useDashboardData";
import { cn, formatBytes, formatNumber } from "../lib/utils";
import { Button } from "./ui/primitives";

interface BackgroundTasksBarProps {
  scan: ScanProgressState;
  fetch: FetchProgressState;
  deleteJobs: Record<string, DeleteJobState>;
  toasts: ToastItem[];
  onCancelFetch: () => void;
}

export function BackgroundTasksBar({
  scan,
  fetch,
  deleteJobs,
  toasts,
  onCancelFetch,
}: BackgroundTasksBarProps) {
  const activeDeletes = Object.values(deleteJobs);
  const hasTasks = scan.active || fetch.active || activeDeletes.length > 0;

  return (
    <>
      {/* Toasts */}
      {toasts.length > 0 && (
        <div className="fixed bottom-12 right-4 z-50 flex flex-col gap-1.5 max-w-sm pointer-events-none">
          {toasts.map((t) => (
            <div
              key={t.id}
              className={cn(
                "pointer-events-auto flex items-center gap-2 rounded-lg border px-3 py-2 text-xs shadow-lg backdrop-blur",
                t.tone === "error"
                  ? "bg-rose-950/90 border-rose-500/40 text-rose-100"
                  : t.tone === "success"
                  ? "bg-emerald-950/90 border-emerald-500/40 text-emerald-100"
                  : "bg-[var(--bg-elevated)]/95 border-[var(--border-strong)] text-[var(--text-primary)]"
              )}
            >
              {t.tone === "error" ? (
                <AlertCircle className="h-3.5 w-3.5 text-rose-400 shrink-0" />
              ) : (
                <CheckCircle2 className="h-3.5 w-3.5 text-emerald-400 shrink-0" />
              )}
              <span className="truncate">{t.text}</span>
            </div>
          ))}
        </div>
      )}

      {/* Persistent thin footer status bar */}
      <footer className="h-8 shrink-0 border-t border-[var(--border-subtle)] bg-[var(--bg-surface)] px-4 flex items-center justify-between gap-4 text-[11px] text-[var(--text-secondary)]">
        <div className="flex items-center gap-4 min-w-0 overflow-hidden">
          {scan.active && (
            <div className="flex items-center gap-1.5 text-sky-500 shrink-0">
              <Loader2 className="h-3 w-3 animate-spin" />
              <span className="tabular-nums">
                Scanning {scan.current}/{scan.total || "?"} ({scan.itemName || "..."}) ·{" "}
                {formatBytes(scan.bytesSeen)}
              </span>
            </div>
          )}

          {fetch.active && (
            <div className="flex items-center gap-2 text-violet-400 shrink-0">
              <DownloadCloud className="h-3 w-3 animate-pulse" />
              <span className="tabular-nums">
                Fetching {fetch.current}/{fetch.total} · {fetch.repoName}
              </span>
              <Button variant="ghost" size="icon" className="h-5 w-5" onClick={onCancelFetch}>
                <X className="h-3 w-3" />
              </Button>
            </div>
          )}

          {activeDeletes.map((dj) => (
            <div key={dj.jobId} className="flex items-center gap-1.5 text-amber-500 shrink-0">
              <Trash2 className="h-3 w-3" />
              <span className="tabular-nums">
                {dj.done ? "Cleaned" : "Deleting"} {dj.label} · {formatNumber(dj.filesDeleted)}{" "}
                files ({formatBytes(dj.bytesFreed)})
              </span>
            </div>
          ))}

          {!hasTasks && (
            <span className="text-[var(--text-muted)] truncate">
              Ready · Press <span className="font-mono text-[var(--text-secondary)]">Ctrl+K</span> for commands or{" "}
              <span className="font-mono text-[var(--text-secondary)]">Ctrl+/</span> for shortcuts
            </span>
          )}
        </div>

        <div className="hidden sm:flex items-center gap-3 text-[var(--text-muted)] shrink-0">
          <span>↑↓ Navigate</span>
          <span>Enter Inspect</span>
          <span>O Open IDE</span>
          <span>E Explorer</span>
          <span>T Terminal</span>
        </div>
      </footer>
    </>
  );
}
