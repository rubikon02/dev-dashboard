import { useMemo, useState } from "react";
import { ArrowDown, ArrowUp, Clock, FolderOpen, Sparkles, Trash2 } from "lucide-react";
import { types } from "../../wailsjs/go/models";
import { cn, daysSince, formatBytes, formatNumber, formatRelativeTime } from "../lib/utils";
import { Badge, Button, Checkbox } from "./ui/primitives";
import { DeleteModeSwitch } from "./ui/DeleteModeSwitch";

interface SpaceOptimizerViewProps {
  projects: types.Project[];
  onCleanPaths: (projectPath: string, paths: string[], useRecycleBin: boolean) => Promise<number>;
  onOpenFolder: (path: string) => void;
  onRescan: () => void;
}

interface FlatArtifact {
  project: types.Project;
  artifact: types.ArtifactEntry;
  staleDays: number;
}

type OptimizerSortKey = "size" | "age" | "files" | "name";

export function SpaceOptimizerView({
  projects,
  onCleanPaths,
  onOpenFolder,
  onRescan,
}: SpaceOptimizerViewProps) {
  const [selected, setSelected] = useState<Record<string, boolean>>({});
  const [useRecycleBin, setUseRecycleBin] = useState(false);
  const [busy, setBusy] = useState(false);
  const [sortBy, setSortBy] = useState<OptimizerSortKey>("size");
  const [sortDesc, setSortDesc] = useState(true);

  const toggleSort = (key: OptimizerSortKey) => {
    if (sortBy === key) {
      setSortDesc((d) => !d);
    } else {
      setSortBy(key);
      setSortDesc(key !== "name");
    }
  };

  const items = useMemo<FlatArtifact[]>(() => {
    const out: FlatArtifact[] = [];
    for (const p of projects) {
      if (p.isSelf) continue;
      for (const a of p.artifacts || []) {
        const d = daysSince(a.modTime) ?? daysSince(p.lastModified) ?? 0;
        out.push({ project: p, artifact: a, staleDays: d });
      }
    }
    const dir = sortDesc ? -1 : 1;
    return out.sort((a, b) => {
      switch (sortBy) {
        case "age":
          return (a.staleDays - b.staleDays) * dir || b.artifact.bytes - a.artifact.bytes;
        case "files":
          return (a.artifact.files - b.artifact.files) * dir || b.artifact.bytes - a.artifact.bytes;
        case "name":
          return (
            a.project.name.localeCompare(b.project.name) * dir ||
            a.artifact.relPath.localeCompare(b.artifact.relPath) * dir
          );
        case "size":
        default:
          return (a.artifact.bytes - b.artifact.bytes) * dir;
      }
    });
  }, [projects, sortBy, sortDesc]);

  const totalAvailable = useMemo(
    () => items.reduce((acc, it) => acc + (it.artifact.safeDefault ? it.artifact.bytes : 0), 0),
    [items]
  );

  const selectedItems = items.filter((it) => selected[it.artifact.path]);
  const selectedBytes = selectedItems.reduce((acc, it) => acc + it.artifact.bytes, 0);

  const selectByPreset = (predicate: (it: FlatArtifact) => boolean) => {
    const next: Record<string, boolean> = {};
    for (const it of items) {
      if (predicate(it)) next[it.artifact.path] = true;
    }
    setSelected(next);
  };

  const handleBulkClean = async () => {
    if (selectedItems.length === 0) return;
    setBusy(true);
    try {
      const byProject = new Map<string, string[]>();
      for (const it of selectedItems) {
        const list = byProject.get(it.project.path) || [];
        list.push(it.artifact.path);
        byProject.set(it.project.path, list);
      }
      for (const [projPath, paths] of byProject.entries()) {
        await onCleanPaths(projPath, paths, useRecycleBin);
      }
      setSelected({});
      onRescan();
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex flex-col flex-1 min-h-0 space-y-3">
      {/* Top action bar */}
      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 flex flex-wrap items-center justify-between gap-3">
        <div>
          <div className="flex items-center gap-2">
            <Sparkles className="h-4 w-4 text-amber-500" />
            <h2 className="text-sm font-semibold">Space Optimizer</h2>
            <Badge tone="amber" className="tabular-nums">
              {formatBytes(totalAvailable)} safe to clean
            </Badge>
          </div>
          <p className="text-[11px] text-[var(--text-muted)] mt-0.5">
            Clean regenerable node_modules, Unity Library/Temp, Python .venv, and build caches in parallel without UI stalls.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Button
            size="sm"
            onClick={() => selectByPreset((it) => it.artifact.safeDefault && it.staleDays >= 90)}
          >
            <Clock className="h-3.5 w-3.5" /> Select Stale (&gt;90d)
          </Button>
          <Button
            size="sm"
            onClick={() => selectByPreset((it) => it.artifact.safeDefault && it.artifact.kind === "node")}
          >
            All node_modules
          </Button>
          <Button
            size="sm"
            onClick={() => selectByPreset((it) => it.artifact.safeDefault && it.artifact.kind === "unity")}
          >
            Unity Caches
          </Button>
          <Button size="sm" variant="ghost" onClick={() => setSelected({})}>
            Clear
          </Button>
        </div>
      </div>

      {/* Execute & Sort bar */}
      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)]/60 px-4 py-2.5 flex flex-wrap items-center justify-between gap-3 text-xs">
        <div className="flex flex-wrap items-center gap-3">
          <div className="tabular-nums">
            <span className="font-semibold">{selectedItems.length}</span> folder(s) selected ·{" "}
            <span className={cn("font-semibold", useRecycleBin ? "text-emerald-500" : "text-rose-500")}>
              {formatBytes(selectedBytes)}
            </span>{" "}
            to free
          </div>

          <div className="h-4 w-px bg-[var(--border-subtle)] hidden sm:block" />

          <div className="flex items-center gap-1">
            <span className="text-[11px] text-[var(--text-muted)] mr-0.5">Sort:</span>
            {(
              [
                { key: "size", label: "Size" },
                { key: "age", label: "Age (days)" },
                { key: "files", label: "Files" },
                { key: "name", label: "Project" },
              ] as { key: OptimizerSortKey; label: string }[]
            ).map((opt) => {
              const active = sortBy === opt.key;
              return (
                <button
                  key={opt.key}
                  type="button"
                  onClick={() => toggleSort(opt.key)}
                  className={cn(
                    "inline-flex items-center gap-1 rounded-md px-2 py-1 text-[11px] font-medium border transition-colors cursor-pointer whitespace-nowrap",
                    active
                      ? "bg-sky-500/15 border-sky-500/40 text-sky-600 dark:text-sky-300"
                      : "bg-[var(--bg-surface)] border-[var(--border-subtle)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                  )}
                >
                  <span>{opt.label}</span>
                  {active &&
                    (sortDesc ? (
                      <ArrowDown className="h-3 w-3 shrink-0" />
                    ) : (
                      <ArrowUp className="h-3 w-3 shrink-0" />
                    ))}
                </button>
              );
            })}
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2.5">
          <DeleteModeSwitch useRecycleBin={useRecycleBin} onChange={setUseRecycleBin} />
          <Button
            variant={useRecycleBin ? "default" : "danger"}
            className={cn(
              useRecycleBin &&
                "border-emerald-500/40 bg-emerald-500/15 text-emerald-600 dark:text-emerald-300 hover:bg-emerald-500/25"
            )}
            disabled={selectedItems.length === 0 || busy}
            onClick={handleBulkClean}
          >
            <Trash2 className="h-3.5 w-3.5" />
            {busy
              ? "Starting cleanup..."
              : useRecycleBin
              ? `Move ${formatBytes(selectedBytes)} to Recycle Bin`
              : `Delete ${formatBytes(selectedBytes)} Permanently`}
          </Button>
        </div>
      </div>

      {/* Artifact list */}
      <div className="flex-1 min-h-0 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] overflow-y-auto divide-y divide-[var(--border-subtle)]">
        {items.length === 0 ? (
          <div className="p-10 text-center text-xs text-[var(--text-muted)]">
            No heavy artifacts detected across your projects!
          </div>
        ) : (
          items.map(({ project, artifact, staleDays }) => (
            <label
              key={artifact.path}
              className="flex items-center justify-between gap-3 px-4 py-2.5 text-xs hover:bg-[var(--bg-elevated)]/60 cursor-pointer"
            >
              <div className="flex items-center gap-3 min-w-0">
                <Checkbox
                  checked={Boolean(selected[artifact.path])}
                  onCheckedChange={(v) =>
                    setSelected((prev) => ({ ...prev, [artifact.path]: v }))
                  }
                />
                <div className="min-w-0">
                  <div className="flex items-center gap-2 flex-wrap">
                    <span className="font-semibold">{project.name}</span>
                    <span className="text-[var(--text-muted)]">/</span>
                    <span className="font-mono text-amber-600 dark:text-amber-300">
                      {artifact.relPath}
                    </span>
                    <Badge tone="neutral">{artifact.kind}</Badge>
                    <Badge tone={staleDays >= 90 ? "rose" : "neutral"} className="tabular-nums">
                      {staleDays}d old
                    </Badge>
                  </div>
                  <div className="text-[11px] text-[var(--text-muted)] truncate">
                    {artifact.note} · Modified {formatRelativeTime(artifact.modTime)}
                  </div>
                </div>
              </div>

              <div className="flex items-center gap-4 shrink-0 tabular-nums">
                <span className="text-[11px] text-[var(--text-muted)]">
                  {formatNumber(artifact.files)} files
                </span>
                <span className="w-20 text-right font-semibold">{formatBytes(artifact.bytes)}</span>
                <Button
                  variant="ghost"
                  size="icon"
                  onClick={(e) => {
                    e.preventDefault();
                    onOpenFolder(artifact.path);
                  }}
                >
                  <FolderOpen className="h-3.5 w-3.5" />
                </Button>
              </div>
            </label>
          ))
        )}
      </div>
    </div>
  );
}
