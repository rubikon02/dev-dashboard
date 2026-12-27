import * as Dialog from "@radix-ui/react-dialog";
import {
  CheckCircle2,
  Download,
  ExternalLink,
  History,
  RefreshCw,
  Sparkles,
  X,
} from "lucide-react";
import { types } from "../../wailsjs/go/models";
import { APP_VERSION, CHANGELOG } from "../changelog";
import { formatBytes } from "../lib/utils";
import { Badge, Button } from "./ui/primitives";

interface ChangelogModalProps {
  open: boolean;
  onOpenChange: (v: boolean) => void;
  updateInfo: types.UpdateInfo | null;
  checkingUpdate: boolean;
  applyingUpdate: boolean;
  onCheckUpdate: () => void;
  onApplyUpdate: () => void;
  onOpenURL: (url: string) => void;
}

export function ChangelogModal({
  open,
  onOpenChange,
  updateInfo,
  checkingUpdate,
  applyingUpdate,
  onCheckUpdate,
  onApplyUpdate,
  onOpenURL,
}: ChangelogModalProps) {
  const hasUpdate = Boolean(updateInfo?.hasUpdate);

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-black/55 backdrop-blur-[2px]" />
        <Dialog.Content className="fixed left-1/2 top-1/2 z-50 w-full max-w-2xl max-h-[84vh] -translate-x-1/2 -translate-y-1/2 rounded-xl border border-[var(--border-strong)] bg-[var(--bg-surface)] shadow-2xl flex flex-col outline-none">
          <div className="px-5 py-3.5 border-b border-[var(--border-subtle)] flex items-center justify-between">
            <div className="flex items-center gap-2">
              <History className="h-4 w-4 text-violet-500" />
              <Dialog.Title className="text-sm font-semibold">
                Changelog & Updates
              </Dialog.Title>
              <Badge tone="sky" className="font-mono">
                v{APP_VERSION}
              </Badge>
            </div>
            <Button variant="ghost" size="icon" onClick={() => onOpenChange(false)}>
              <X className="h-4 w-4" />
            </Button>
          </div>

          <div className="flex-1 overflow-y-auto p-5 space-y-4 text-xs">
            {/* GitHub Release Update Checker */}
            <div
              className={`rounded-xl border p-4 space-y-2.5 ${
                hasUpdate
                  ? "border-emerald-500/45 bg-emerald-500/10"
                  : "border-[var(--border-subtle)] bg-[var(--bg-canvas)]"
              }`}
            >
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                  {hasUpdate ? (
                    <Sparkles className="h-4 w-4 text-emerald-500 shrink-0" />
                  ) : (
                    <CheckCircle2 className="h-4 w-4 text-sky-500 shrink-0" />
                  )}
                  <div>
                    <div className="font-semibold text-[var(--text-primary)]">
                      {hasUpdate
                        ? `Update available: v${updateInfo?.latestVersion}`
                        : updateInfo?.error
                        ? "Update check unavailable"
                        : updateInfo?.latestVersion
                        ? `You're up to date (v${APP_VERSION})`
                        : `Current version: v${APP_VERSION}`}
                    </div>
                    {updateInfo?.error && (
                      <div className="text-[11px] text-[var(--text-muted)]">
                        {updateInfo.error}
                      </div>
                    )}
                    {hasUpdate && updateInfo?.assetSize ? (
                      <div className="text-[11px] text-[var(--text-secondary)]">
                        {updateInfo.assetName} · {formatBytes(updateInfo.assetSize)}
                      </div>
                    ) : null}
                  </div>
                </div>

                <div className="flex items-center gap-2">
                  <Button size="sm" variant="outline" onClick={onCheckUpdate} disabled={checkingUpdate || applyingUpdate}>
                    <RefreshCw className={`h-3.5 w-3.5 ${checkingUpdate ? "animate-spin" : ""}`} />
                    {checkingUpdate ? "Checking..." : "Check"}
                  </Button>
                  {hasUpdate && (
                    <Button
                      size="sm"
                      variant="primary"
                      disabled={applyingUpdate}
                      onClick={onApplyUpdate}
                      className="bg-emerald-600 hover:bg-emerald-500 border-emerald-500/40"
                    >
                      <Download className="h-3.5 w-3.5" />
                      {applyingUpdate
                        ? "Downloading..."
                        : updateInfo?.canSelfUpdate && updateInfo?.assetUrl
                        ? "Update Now"
                        : "Open Release"}
                    </Button>
                  )}
                  {updateInfo?.releaseUrl && !hasUpdate && (
                    <Button
                      size="sm"
                      variant="ghost"
                      onClick={() => onOpenURL(updateInfo.releaseUrl!)}
                      title="Open latest release on GitHub"
                    >
                      <ExternalLink className="h-3.5 w-3.5" />
                    </Button>
                  )}
                </div>
              </div>

              {hasUpdate && updateInfo?.releaseNotes && (
                <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)]/80 p-3 text-[11px] text-[var(--text-secondary)] whitespace-pre-wrap max-h-40 overflow-y-auto font-sans leading-relaxed">
                  {updateInfo.releaseNotes}
                </div>
              )}
            </div>

            {/* Version History */}
            <div className="space-y-3">
              {CHANGELOG.map((entry, idx) => (
                <div
                  key={entry.version}
                  className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-canvas)]/70 p-4 space-y-2.5"
                >
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <Badge tone={idx === 0 ? "violet" : "neutral"} className="font-mono">
                        v{entry.version}
                      </Badge>
                      <span className="font-semibold text-[var(--text-primary)]">
                        {entry.title}
                      </span>
                    </div>
                    <span className="text-[11px] text-[var(--text-muted)] tabular-nums">
                      {entry.date}
                    </span>
                  </div>
                  <ul className="space-y-1.5 pl-4 list-disc text-[var(--text-secondary)] leading-relaxed">
                    {entry.highlights.map((h, i) => (
                      <li key={i}>{h}</li>
                    ))}
                  </ul>
                </div>
              ))}
            </div>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
