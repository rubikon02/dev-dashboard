import { useEffect, useState } from "react";
import * as Dialog from "@radix-ui/react-dialog";
import { CheckCircle2, Loader2, Sparkles, X } from "lucide-react";
import {
  ApplyOrganizationSuggestions,
  GetOrganizationSuggestions,
} from "../../wailsjs/go/main/App";
import { types } from "../../wailsjs/go/models";
import { CATEGORY_COLOR_CLASSES, findCategory } from "../lib/categories";
import { cn } from "../lib/utils";
import { Badge, Button, Checkbox } from "./ui/primitives";

interface AutoOrganizeModalProps {
  open: boolean;
  onOpenChange: (v: boolean) => void;
  config: types.AppConfig | null;
  includeCloudDefault?: boolean;
  onApplied: () => void;
  onNotify: (msg: string, tone?: "info" | "success" | "error") => void;
}

export function AutoOrganizeModal({
  open,
  onOpenChange,
  config,
  includeCloudDefault = true,
  onApplied,
  onNotify,
}: AutoOrganizeModalProps) {
  const [items, setItems] = useState<types.ProjectSuggestion[]>([]);
  const [selected, setSelected] = useState<Record<string, boolean>>({});
  const [syncToGitHub, setSyncToGitHub] = useState(false);
  const [loading, setLoading] = useState(false);
  const [applying, setApplying] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!open) return;
    setLoading(true);
    setError("");
    setSyncToGitHub(false);
    GetOrganizationSuggestions(includeCloudDefault)
      .then((list) => {
        const arr = Array.isArray(list) ? list : [];
        setItems(arr);
        const init: Record<string, boolean> = {};
        for (const it of arr) init[it.key] = true;
        setSelected(init);
      })
      .catch((err) => setError(String(err)))
      .finally(() => setLoading(false));
  }, [open, includeCloudDefault]);

  const chosen = items.filter((it) => selected[it.key]);
  const allSelected = items.length > 0 && chosen.length === items.length;

  const handleApply = async () => {
    if (chosen.length === 0) return;
    setApplying(true);
    setError("");
    try {
      const res = await ApplyOrganizationSuggestions(chosen, syncToGitHub);
      if (res.failed > 0) {
        onNotify(
          `Applied ${res.succeeded} suggestion(s), ${res.failed} GitHub update error(s)`,
          "error"
        );
      } else {
        onNotify(
          syncToGitHub
            ? `Organized ${res.succeeded} project(s) & synced metadata to GitHub`
            : `Organized ${res.succeeded} project(s) locally`,
          "success"
        );
      }
      onApplied();
      onOpenChange(false);
    } catch (err) {
      setError(String(err));
    } finally {
      setApplying(false);
    }
  };

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-black/55 backdrop-blur-[2px]" />
        <Dialog.Content className="fixed left-1/2 top-1/2 z-50 w-full max-w-4xl max-h-[88vh] -translate-x-1/2 -translate-y-1/2 rounded-xl border border-[var(--border-strong)] bg-[var(--bg-surface)] shadow-2xl flex flex-col outline-none">
          <div className="px-5 py-3.5 border-b border-[var(--border-subtle)] flex items-center justify-between gap-2">
            <div>
              <Dialog.Title className="text-sm font-semibold flex items-center gap-2">
                <Sparkles className="h-4 w-4 text-sky-500" />
                Auto-Organize Suggestions
              </Dialog.Title>
              <p className="text-[11px] text-[var(--text-muted)]">
                Review suggested categories, semesters, subjects, and GitHub About/Topics before applying.
              </p>
            </div>
            <Button variant="ghost" size="icon" onClick={() => onOpenChange(false)}>
              <X className="h-4 w-4" />
            </Button>
          </div>

          <div className="flex-1 min-h-0 overflow-y-auto p-5 space-y-3 text-xs">
            {error && (
              <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-2.5 text-rose-400">
                {error}
              </div>
            )}

            {loading ? (
              <div className="py-12 flex items-center justify-center gap-2 text-[var(--text-muted)]">
                <Loader2 className="h-4 w-4 animate-spin" /> Analyzing local projects & GitHub repos...
              </div>
            ) : items.length === 0 ? (
              <div className="py-12 text-center text-[var(--text-muted)] space-y-1">
                <CheckCircle2 className="h-6 w-6 text-emerald-500 mx-auto" />
                <div className="font-medium text-[var(--text-primary)]">Everything is already organized!</div>
                <div>No uncategorized projects or missing GitHub metadata suggestions found.</div>
              </div>
            ) : (
              <>
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <label className="flex items-center gap-2 cursor-pointer font-medium">
                    <Checkbox
                      checked={allSelected}
                      onCheckedChange={(v) => {
                        const next: Record<string, boolean> = {};
                        for (const it of items) next[it.key] = v;
                        setSelected(next);
                      }}
                    />
                    <span>
                      Select all ({chosen.length} / {items.length})
                    </span>
                  </label>
                  <label className="flex items-center gap-2 cursor-pointer rounded-md border border-sky-500/30 bg-sky-500/10 px-2.5 py-1 text-sky-600 dark:text-sky-300">
                    <Checkbox checked={syncToGitHub} onCheckedChange={setSyncToGitHub} />
                    <span>Also push missing About & Topics to GitHub</span>
                  </label>
                </div>

                <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-canvas)] divide-y divide-[var(--border-subtle)]">
                  {items.map((it) => {
                    const cat = findCategory(it.suggestedCategory, config);
                    const cls = cat
                      ? CATEGORY_COLOR_CLASSES[cat.color] || CATEGORY_COLOR_CLASSES.neutral
                      : CATEGORY_COLOR_CLASSES.neutral;
                    return (
                      <label
                        key={it.key}
                        className="px-3.5 py-2.5 flex items-start gap-3 hover:bg-[var(--bg-elevated)]/40 cursor-pointer"
                      >
                        <Checkbox
                          className="mt-0.5"
                          checked={Boolean(selected[it.key])}
                          onCheckedChange={(v) =>
                            setSelected((prev) => ({ ...prev, [it.key]: v }))
                          }
                        />
                        <div className="min-w-0 flex-1 space-y-1">
                          <div className="flex items-center gap-2 flex-wrap">
                            <span className="font-semibold text-[12px]">{it.name}</span>
                            {it.localPath ? (
                              <Badge tone="neutral" className="text-[9px]">Local</Badge>
                            ) : (
                              <Badge tone="sky" className="text-[9px]">Cloud</Badge>
                            )}
                            <span className={cn("inline-flex items-center rounded border px-1.5 py-0.5 text-[10px] font-medium", cls)}>
                              {cat?.label || it.suggestedCategory}
                              {it.suggestedSemester ? ` · Sem ${it.suggestedSemester}` : ""}
                            </span>
                            {it.suggestedSubject && (
                              <span className="text-[11px] font-medium text-[var(--text-secondary)]">
                                {it.suggestedSubject}
                              </span>
                            )}
                          </div>
                          <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[10px] text-[var(--text-muted)]">
                            <span>{it.reason}</span>
                            {it.suggestedDescription && (
                              <span className="text-sky-500/90 truncate max-w-md">
                                About: "{it.suggestedDescription}"
                              </span>
                            )}
                            {it.suggestedTopics && it.suggestedTopics.length > 0 && (
                              <span className="truncate max-w-md">
                                Topics: {it.suggestedTopics.join(", ")}
                              </span>
                            )}
                          </div>
                        </div>
                      </label>
                    );
                  })}
                </div>
              </>
            )}
          </div>

          <div className="px-5 py-3 border-t border-[var(--border-subtle)] flex justify-end gap-2">
            <Button variant="ghost" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button
              variant="primary"
              disabled={applying || chosen.length === 0}
              onClick={handleApply}
            >
              {applying ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : null}
              <span>
                {applying ? "Applying..." : `Apply ${chosen.length} Selected`}
              </span>
            </Button>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
