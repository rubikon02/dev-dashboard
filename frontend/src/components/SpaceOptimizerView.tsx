import { useMemo, useState } from "react";
import { Clock, FolderOpen, Sparkles, Trash2 } from "lucide-react";
import { types } from "../../wailsjs/go/models";
import { daysSince, formatBytes, formatNumber, formatRelativeTime } from "../lib/utils";
import { Badge, Button, Checkbox, Switch } from "./ui/primitives";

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

export function SpaceOptimizerView({
  projects,
  onCleanPaths,
  onOpenFolder,
  onRescan,
}: SpaceOptimizerViewProps) {
  const [selected, setSelected] = useState<Record<string, boolean>>({});
  const [useRecycleBin, setUseRecycleBin] = useState(false);
  const [busy, setBusy] = useState(false);

  const items = useMemo<FlatArtifact[]>(() => {
    const out: FlatArtifact[] = [];
    for (const p of projects) {
      if (p.isSelf) continue;
      for (const a of p.artifacts || []) {
        const d = daysSince(a.modTime) ?? daysSince(p.lastModified) ?? 0;
        out.push({ project: p, artifact: a, staleDays: d });
      }
    }
    return out.sort((a, b) => b.artifact.bytes - a.artifact.bytes);
  }, [projects]);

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

      {/* Execute bar */}
      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)]/60 px-4 py-2.5 flex flex-wrap items-center justify-between gap-3 text-xs">
        <div className="tabular-nums">
          <span className="font-semibold">{selectedItems.length}</span> folder(s) selected ·{" "}
          <span className="font-semibold text-amber-500">{formatBytes(selectedBytes)}</span> to free
        </div>
        <div className="flex items-center gap-3">
          <label className="flex items-center gap-2 cursor-pointer">
            <Switch checked={useRecycleBin} onCheckedChange={setUseRecycleBin} />
            <span>Recycle Bin</span>
          </label>
          <Button
            variant="danger"
            disabled={selectedItems.length === 0 || busy}
            onClick={handleBulkClean}
          >
            <Trash2 className="h-3.5 w-3.5" />
            {busy ? "Starting cleanup..." : `Clean ${formatBytes(selectedBytes)}`}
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
                    {staleDays >= 90 && <Badge tone="rose">{staleDays}d old</Badge>}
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
