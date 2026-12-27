import { useCallback, useEffect, useMemo, useState } from "react";
import * as Dialog from "@radix-ui/react-dialog";
import {
  ChevronDown,
  ChevronRight,
  ExternalLink,
  FolderGit2,
  Globe,
  Play,
  RefreshCw,
  Server,
  Shield,
  Square,
  Terminal,
  X,
} from "lucide-react";
import { KillDevPID, ListActiveDevPorts } from "../../wailsjs/go/main/App";
import { types } from "../../wailsjs/go/models";
import { normalizePath } from "../lib/utils";
import { Badge, Button } from "./ui/primitives";

interface ActivePortsModalProps {
  open: boolean;
  onOpenChange: (v: boolean) => void;
  runningProcs: types.RunningProcessInfo[];
  projects: types.Project[];
  onStopScript: (projectPath: string) => Promise<void>;
  onOpenURL: (url: string) => void;
  onOpenProject: (project: types.Project) => void;
}

export function ActivePortsModal({
  open,
  onOpenChange,
  runningProcs,
  projects,
  onStopScript,
  onOpenURL,
  onOpenProject,
}: ActivePortsModalProps) {
  const [ports, setPorts] = useState<types.ListeningPort[]>([]);
  const [loading, setLoading] = useState(false);
  const [showSystem, setShowSystem] = useState(false);

  const loadPorts = useCallback(async () => {
    setLoading(true);
    try {
      const list = await ListActiveDevPorts();
      setPorts(Array.isArray(list) ? list : []);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (open) loadPorts();
  }, [open, loadPorts]);

  const handleKillPID = async (pid: number) => {
    await KillDevPID(pid);
    setTimeout(loadPorts, 300);
  };

  const projectMap = useMemo(() => {
    const m = new Map<string, types.Project>();
    for (const p of projects) {
      m.set(normalizePath(p.path), p);
    }
    return m;
  }, [projects]);

  const webPorts = useMemo(() => ports.filter((p) => p.kind === "web"), [ports]);
  const apiOrTcpPorts = useMemo(
    () => ports.filter((p) => p.kind === "api" || p.kind === "tcp" || !p.kind),
    [ports]
  );
  const systemPorts = useMemo(() => ports.filter((p) => p.kind === "system"), [ports]);

  const renderProjectBadge = (pt: types.ListeningPort) => {
    if (!pt.projectName) return null;
    const matched = pt.projectPath ? projectMap.get(normalizePath(pt.projectPath)) : undefined;
    if (matched) {
      return (
        <button
          type="button"
          onClick={() => onOpenProject(matched)}
          title={`Open project details: ${pt.projectPath}`}
          className="inline-flex items-center gap-1 rounded-md border border-sky-500/35 bg-sky-500/12 px-1.5 py-0.5 text-[10px] font-medium text-sky-600 dark:text-sky-300 hover:bg-sky-500/20 transition-colors cursor-pointer shrink-0"
        >
          <FolderGit2 className="h-2.5 w-2.5 shrink-0" />
          <span className="truncate max-w-[140px]">{pt.projectName}</span>
        </button>
      );
    }
    return (
      <Badge tone="sky" title={pt.projectPath} className="text-[10px] shrink-0">
        <FolderGit2 className="h-2.5 w-2.5 shrink-0" />
        <span className="truncate max-w-[140px]">{pt.projectName}</span>
      </Badge>
    );
  };

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-black/55 backdrop-blur-[2px]" />
        <Dialog.Content className="fixed left-1/2 top-1/2 z-50 w-full max-w-3xl max-h-[84vh] -translate-x-1/2 -translate-y-1/2 rounded-xl border border-[var(--border-strong)] bg-[var(--bg-surface)] shadow-2xl flex flex-col outline-none">
          <div className="px-5 py-3.5 border-b border-[var(--border-subtle)] flex items-center justify-between">
            <div className="flex items-center gap-2">
              <Globe className="h-4 w-4 text-emerald-500" />
              <Dialog.Title className="text-sm font-semibold">
                Dev Servers & Localhost Ports
              </Dialog.Title>
              <Badge tone="neutral" className="tabular-nums">
                {webPorts.length} web · {apiOrTcpPorts.length} API/TCP
              </Badge>
            </div>
            <div className="flex items-center gap-1.5">
              <Button size="sm" onClick={loadPorts} disabled={loading}>
                <RefreshCw className={`h-3.5 w-3.5 ${loading ? "animate-spin" : ""}`} />
                Refresh
              </Button>
              <Button variant="ghost" size="icon" onClick={() => onOpenChange(false)}>
                <X className="h-4 w-4" />
              </Button>
            </div>
          </div>

          <div className="flex-1 overflow-y-auto p-5 space-y-5 text-xs">
            {/* Managed scripts started from Dev Dashboard */}
            <div className="space-y-2">
              <h3 className="text-[11px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                Managed Scripts ({runningProcs.length})
              </h3>
              {runningProcs.length === 0 ? (
                <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)] p-3 text-[var(--text-muted)]">
                  No scripts started from Dev Dashboard yet. Open any project → Run tab to start one.
                </div>
              ) : (
                <div className="space-y-2">
                  {runningProcs.map((rp) => (
                    <div
                      key={rp.projectPath}
                      className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)] p-3 flex items-center justify-between gap-3"
                    >
                      <div className="min-w-0">
                        <div className="flex items-center gap-2 flex-wrap">
                          <Play className="h-3 w-3 text-emerald-500 shrink-0" />
                          <span className="font-semibold">{rp.projectName}</span>
                          <Badge
                            tone={
                              rp.status === "running"
                                ? "emerald"
                                : rp.status === "error"
                                ? "rose"
                                : "neutral"
                            }
                          >
                            {rp.status}
                          </Badge>
                          <span className="font-mono text-[11px] text-[var(--text-muted)]">
                            {rp.scriptName}
                          </span>
                        </div>
                        {rp.detectedUrl && (
                          <div className="text-[11px] text-sky-500 font-mono mt-0.5">
                            {rp.detectedUrl}
                          </div>
                        )}
                      </div>
                      <div className="flex items-center gap-1.5 shrink-0">
                        {rp.detectedUrl && (
                          <Button size="sm" variant="primary" onClick={() => onOpenURL(rp.detectedUrl!)}>
                            <ExternalLink className="h-3 w-3" /> Open Browser
                          </Button>
                        )}
                        {rp.status === "running" && (
                          <Button size="sm" variant="danger" onClick={() => onStopScript(rp.projectPath)}>
                            <Square className="h-3 w-3" /> Stop
                          </Button>
                        )}
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </div>

            {/* Web Pages & Dashboards */}
            <div className="space-y-2">
              <div className="flex items-center gap-2">
                <h3 className="text-[11px] font-semibold uppercase tracking-wider text-emerald-500 flex items-center gap-1.5">
                  <Globe className="h-3.5 w-3.5" />
                  Web Pages & Dashboards ({webPorts.length})
                </h3>
              </div>
              {loading && ports.length === 0 ? (
                <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)] p-3 text-[var(--text-muted)]">
                  Probing local ports and matching running projects…
                </div>
              ) : webPorts.length === 0 ? (
                <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)] p-3 text-[var(--text-muted)]">
                  No active HTTP web pages detected.
                </div>
              ) : (
                <div className="rounded-lg border border-emerald-500/25 bg-[var(--bg-canvas)] divide-y divide-[var(--border-subtle)]">
                  {webPorts.map((pt) => (
                    <div
                      key={`${pt.port}-${pt.pid}`}
                      className="px-3 py-2.5 flex items-center justify-between gap-3"
                    >
                      <div className="min-w-0 flex-1 space-y-0.5">
                        <div className="flex items-center gap-2 flex-wrap">
                          <Globe className="h-3.5 w-3.5 text-emerald-500 shrink-0" />
                          <span className="font-mono font-semibold tabular-nums text-emerald-600 dark:text-emerald-400">
                            :{pt.port}
                          </span>
                          {pt.pageTitle && (
                            <span className="font-semibold text-[var(--text-primary)] truncate max-w-[260px]">
                              {pt.pageTitle}
                            </span>
                          )}
                          {renderProjectBadge(pt)}
                        </div>
                        <div
                          className="text-[10px] text-[var(--text-muted)] flex items-center gap-2 truncate"
                          title={pt.commandLine || pt.executable || pt.processName}
                        >
                          <span className="font-medium text-[var(--text-secondary)]">
                            {pt.processName}
                          </span>
                          <span className="tabular-nums">PID {pt.pid}</span>
                          {pt.httpStatus ? (
                            <span className="tabular-nums">HTTP {pt.httpStatus}</span>
                          ) : null}
                          {pt.executable && (
                            <span className="font-mono truncate opacity-75">{pt.executable}</span>
                          )}
                        </div>
                      </div>
                      <div className="flex items-center gap-1.5 shrink-0">
                        <Button size="sm" variant="primary" onClick={() => onOpenURL(pt.url)}>
                          <ExternalLink className="h-3 w-3" /> Open
                        </Button>
                        <Button
                          size="sm"
                          variant="ghost"
                          className="text-rose-500 hover:text-rose-400"
                          onClick={() => handleKillPID(pt.pid)}
                        >
                          Kill
                        </Button>
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </div>

            {/* APIs & Non-Web TCP Ports */}
            <div className="space-y-2">
              <h3 className="text-[11px] font-semibold uppercase tracking-wider text-[var(--text-muted)] flex items-center gap-1.5">
                <Server className="h-3.5 w-3.5 text-amber-500" />
                APIs & Non-Web Ports ({apiOrTcpPorts.length})
              </h3>
              {apiOrTcpPorts.length === 0 ? (
                <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)] p-3 text-[var(--text-muted)]">
                  No non-HTML API or raw TCP listeners detected.
                </div>
              ) : (
                <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)] divide-y divide-[var(--border-subtle)]">
                  {apiOrTcpPorts.map((pt) => {
                    const isApi = pt.kind === "api";
                    return (
                      <div
                        key={`${pt.port}-${pt.pid}`}
                        className="px-3 py-2 flex items-center justify-between gap-3"
                      >
                        <div className="min-w-0 flex-1 space-y-0.5">
                          <div className="flex items-center gap-2 flex-wrap">
                            <Terminal className="h-3.5 w-3.5 text-[var(--text-muted)] shrink-0" />
                            <span className="font-mono font-semibold tabular-nums">:{pt.port}</span>
                            <Badge tone={isApi ? "amber" : "neutral"} className="text-[10px]">
                              {isApi ? "API" : "TCP"}
                            </Badge>
                            <span className="font-medium truncate">{pt.processName}</span>
                            {pt.pageTitle && (
                              <span className="text-[10px] text-[var(--text-muted)]">
                                · {pt.pageTitle}
                              </span>
                            )}
                            {renderProjectBadge(pt)}
                          </div>
                          <div
                            className="text-[10px] text-[var(--text-muted)] flex items-center gap-2 truncate"
                            title={pt.commandLine || pt.executable || pt.processName}
                          >
                            <span className="tabular-nums">PID {pt.pid}</span>
                            {pt.httpStatus ? (
                              <span className="tabular-nums">HTTP {pt.httpStatus}</span>
                            ) : null}
                            {pt.contentType && <span>{pt.contentType}</span>}
                            {pt.executable && (
                              <span className="font-mono truncate opacity-75">{pt.executable}</span>
                            )}
                          </div>
                        </div>
                        <div className="flex items-center gap-1.5 shrink-0">
                          {isApi && (
                            <Button
                              size="icon"
                              variant="ghost"
                              onClick={() => onOpenURL(pt.url)}
                              title="Open raw API endpoint in browser"
                            >
                              <ExternalLink className="h-3.5 w-3.5" />
                            </Button>
                          )}
                          <Button
                            size="sm"
                            variant="ghost"
                            className="text-rose-500 hover:text-rose-400"
                            onClick={() => handleKillPID(pt.pid)}
                          >
                            Kill
                          </Button>
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}
            </div>

            {/* System & OS Services (collapsed by default) */}
            {systemPorts.length > 0 && (
              <div className="space-y-2">
                <button
                  type="button"
                  onClick={() => setShowSystem((v) => !v)}
                  className="flex items-center gap-1.5 text-[11px] font-medium text-[var(--text-muted)] hover:text-[var(--text-primary)] cursor-pointer"
                >
                  {showSystem ? (
                    <ChevronDown className="h-3.5 w-3.5" />
                  ) : (
                    <ChevronRight className="h-3.5 w-3.5" />
                  )}
                  <Shield className="h-3.5 w-3.5" />
                  <span>
                    {showSystem ? "Hide" : "Show"} {systemPorts.length} system / OS ports (
                    {Array.from(new Set(systemPorts.map((s) => s.processName.replace(/\.exe$/i, ""))))
                      .slice(0, 4)
                      .join(", ")}
                    …)
                  </span>
                </button>
                {showSystem && (
                  <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)]/70 divide-y divide-[var(--border-subtle)]">
                    {systemPorts.map((pt) => (
                      <div
                        key={`${pt.port}-${pt.pid}`}
                        className="px-3 py-1.5 flex items-center justify-between gap-3 text-[var(--text-muted)]"
                      >
                        <div className="flex items-center gap-2 min-w-0">
                          <span className="font-mono tabular-nums">:{pt.port}</span>
                          <Badge tone="neutral" className="text-[10px]">
                            System
                          </Badge>
                          <span className="truncate">{pt.processName}</span>
                          <span className="text-[10px] tabular-nums">PID {pt.pid}</span>
                        </div>
                        <span className="text-[10px] font-mono shrink-0">{pt.address}</span>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            )}
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
