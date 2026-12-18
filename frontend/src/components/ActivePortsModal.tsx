import { useCallback, useEffect, useState } from "react";
import * as Dialog from "@radix-ui/react-dialog";
import { ExternalLink, Globe, Play, RefreshCw, Square, Terminal, X } from "lucide-react";
import { KillDevPID, ListActiveDevPorts } from "../../wailsjs/go/main/App";
import { types } from "../../wailsjs/go/models";
import { Badge, Button } from "./ui/primitives";

interface ActivePortsModalProps {
  open: boolean;
  onOpenChange: (v: boolean) => void;
  runningProcs: types.RunningProcessInfo[];
  onStopScript: (projectPath: string) => Promise<void>;
  onOpenURL: (url: string) => void;
}

export function ActivePortsModal({
  open,
  onOpenChange,
  runningProcs,
  onStopScript,
  onOpenURL,
}: ActivePortsModalProps) {
  const [ports, setPorts] = useState<types.ListeningPort[]>([]);
  const [loading, setLoading] = useState(false);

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

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-black/55 backdrop-blur-[2px]" />
        <Dialog.Content className="fixed left-1/2 top-1/2 z-50 w-full max-w-2xl max-h-[82vh] -translate-x-1/2 -translate-y-1/2 rounded-xl border border-[var(--border-strong)] bg-[var(--bg-surface)] shadow-2xl flex flex-col outline-none">
          <div className="px-5 py-3.5 border-b border-[var(--border-subtle)] flex items-center justify-between">
            <div className="flex items-center gap-2">
              <Globe className="h-4 w-4 text-emerald-500" />
              <Dialog.Title className="text-sm font-semibold">
                Dev Servers & Localhost Ports
              </Dialog.Title>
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
                        <div className="flex items-center gap-2">
                          <Play className="h-3 w-3 text-emerald-500" />
                          <span className="font-semibold">{rp.projectName}</span>
                          <Badge tone={rp.status === "running" ? "emerald" : rp.status === "error" ? "rose" : "neutral"}>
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

            {/* Active listening TCP ports */}
            <div className="space-y-2">
              <h3 className="text-[11px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                Listening TCP Ports ({ports.length})
              </h3>
              {ports.length === 0 ? (
                <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)] p-3 text-[var(--text-muted)]">
                  No local dev ports detected.
                </div>
              ) : (
                <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)] divide-y divide-[var(--border-subtle)]">
                  {ports.map((pt) => (
                    <div
                      key={`${pt.port}-${pt.pid}`}
                      className="px-3 py-2 flex items-center justify-between gap-3"
                    >
                      <div className="flex items-center gap-2.5 min-w-0">
                        <Terminal className="h-3.5 w-3.5 text-sky-500 shrink-0" />
                        <span className="font-mono font-semibold tabular-nums">:{pt.port}</span>
                        <span className="truncate font-medium">{pt.processName}</span>
                        <span className="text-[10px] text-[var(--text-muted)] tabular-nums">
                          PID {pt.pid}
                        </span>
                      </div>
                      <div className="flex items-center gap-1.5 shrink-0">
                        <Button size="sm" onClick={() => onOpenURL(pt.url)}>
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
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
