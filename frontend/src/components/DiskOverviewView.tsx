import { useMemo, useState } from "react";
import {
  FileWarning,
  FolderOpen,
  HardDrive,
  History,
  Layers,
  PanelRightOpen,
  RefreshCw,
  Sparkles,
} from "lucide-react";
import { GetProjectDiskTree, ScanLargeFiles } from "../../wailsjs/go/main/App";
import { types } from "../../wailsjs/go/models";
import { cn, DrawerTab, formatBytes, formatNumber, formatRelativeTime, STACK_LABELS } from "../lib/utils";
import { DiskTreemap } from "./DiskTreemap";
import { Badge, Button } from "./ui/primitives";

interface DiskOverviewViewProps {
  snapshot: types.DashboardSnapshot | null;
  config: types.AppConfig | null;
  onOpenDrawer: (project: types.Project, tab?: DrawerTab) => void;
  onOpenFolder: (path: string) => void;
  onCleanPaths: (projectPath: string, paths: string[], useRecycleBin: boolean) => Promise<number>;
}

type DiskSubTab = "treemap" | "large_files" | "stacks_history";

export function DiskOverviewView({
  snapshot,
  config,
  onOpenDrawer,
  onOpenFolder,
  onCleanPaths,
}: DiskOverviewViewProps) {
  const [subTab, setSubTab] = useState<DiskSubTab>("treemap");
  const [drilledProject, setDrilledProject] = useState<types.Project | null>(null);
  const [drilledTree, setDrilledTree] = useState<types.DirNode | null>(null);
  const [loadingTree, setLoadingTree] = useState(false);

  const [largeFiles, setLargeFiles] = useState<types.LargeFileEntry[]>([]);
  const [loadingLarge, setLoadingLarge] = useState(false);
  const [largeLoaded, setLargeLoaded] = useState(false);
  const [minMB, setMinMB] = useState(50);

  const projects = snapshot?.projects || [];

  const syntheticGlobalRoot = useMemo<types.DirNode | null>(() => {
    if (!snapshot) return null;
    const kids: types.DirNode[] = projects.map((p) =>
      types.DirNode.createFrom({
        name: p.name,
        path: p.path,
        bytes: p.totalBytes,
        files: p.totalFiles,
        dirs: p.totalDirs,
        isArtifact: p.reclaimableBytes > p.totalBytes * 0.6 && p.reclaimableBytes > 0,
        artifactKind: p.reclaimableBytes > 0 ? "cleanable" : undefined,
        children: [{ name: "Inspect...", path: p.path, bytes: p.totalBytes, files: p.totalFiles, dirs: 0 }],
      })
    );
    return types.DirNode.createFrom({
      name: "Workspace",
      path: "Workspace",
      bytes: snapshot.totalBytes,
      files: snapshot.totalFiles,
      dirs: snapshot.totalDirs,
      children: kids,
    });
  }, [snapshot, projects]);

  const stackBreakdown = useMemo(() => {
    const groups = new Map<string, { label: string; bytes: number; count: number; reclaimable: number }>();
    for (const p of projects) {
      if (p.isHidden) continue;
      const primary =
        p.stacks?.includes("unity")
          ? "unity"
          : p.stacks?.includes("python")
          ? "python"
          : p.stacks?.includes("node")
          ? "node"
          : p.stacks?.[0] || "other";
      const label = STACK_LABELS[primary] || (primary === "other" ? "Other / Data" : primary);
      const cur = groups.get(primary) || { label, bytes: 0, count: 0, reclaimable: 0 };
      cur.bytes += p.totalBytes || 0;
      cur.reclaimable += p.reclaimableBytes || 0;
      cur.count += 1;
      groups.set(primary, cur);
    }
    return Array.from(groups.values()).sort((a, b) => b.bytes - a.bytes);
  }, [projects]);

  const cleanupHistory = config?.cleanupHistory || [];
  const totalEverFreed = useMemo(
    () => cleanupHistory.reduce((acc, c) => acc + (c.bytesFreed || 0), 0),
    [cleanupHistory]
  );

  const handleDrillProject = async (node: types.DirNode) => {
    const match = projects.find((p) => p.path.toLowerCase() === node.path.toLowerCase());
    if (!match) return;
    setDrilledProject(match);
    setLoadingTree(true);
    try {
      const tree = await GetProjectDiskTree(match.path, 5);
      setDrilledTree(tree);
    } finally {
      setLoadingTree(false);
    }
  };

  const runLargeFilesScan = async (mb = minMB) => {
    setLoadingLarge(true);
    try {
      const res = await ScanLargeFiles(mb, 100);
      setLargeFiles(Array.isArray(res) ? res : []);
      setLargeLoaded(true);
    } finally {
      setLoadingLarge(false);
    }
  };

  return (
    <div className="space-y-4 overflow-y-auto pr-1 flex-1 min-h-0">
      <div className="flex items-center justify-between flex-wrap gap-2">
        <div className="flex items-center gap-2">
          <HardDrive className="h-4 w-4 text-sky-500" />
          <h2 className="text-sm font-semibold">
            {subTab === "treemap" && drilledProject
              ? `Disk Breakdown: ${drilledProject.name}`
              : "Workspace Disk Explorer"}
          </h2>
          {snapshot && (
            <Badge tone="neutral" className="tabular-nums">
              {formatBytes(drilledProject && subTab === "treemap" ? drilledProject.totalBytes : snapshot.totalBytes)}
            </Badge>
          )}
        </div>

        <div className="flex items-center gap-1 rounded-lg bg-[var(--bg-elevated)] p-0.5 border border-[var(--border-subtle)] text-xs">
          <button
            onClick={() => setSubTab("treemap")}
            className={cn(
              "px-2.5 py-1 rounded-md font-medium cursor-pointer",
              subTab === "treemap"
                ? "bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-xs"
                : "text-[var(--text-secondary)]"
            )}
          >
            Treemap & Folders
          </button>
          <button
            onClick={() => {
              setSubTab("large_files");
              if (!largeLoaded && !loadingLarge) runLargeFilesScan(minMB);
            }}
            className={cn(
              "px-2.5 py-1 rounded-md font-medium cursor-pointer flex items-center gap-1.5",
              subTab === "large_files"
                ? "bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-xs"
                : "text-[var(--text-secondary)]"
            )}
          >
            <FileWarning className="h-3.5 w-3.5 text-amber-500" />
            Largest Files (≥{minMB} MB)
          </button>
          <button
            onClick={() => setSubTab("stacks_history")}
            className={cn(
              "px-2.5 py-1 rounded-md font-medium cursor-pointer flex items-center gap-1.5",
              subTab === "stacks_history"
                ? "bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-xs"
                : "text-[var(--text-secondary)]"
            )}
          >
            <Layers className="h-3.5 w-3.5 text-violet-500" />
            Tech Breakdown & History
          </button>
        </div>
      </div>

      {subTab === "treemap" && (
        <>
          {drilledProject && (
            <div className="flex flex-wrap items-center gap-2">
              <Button variant="outline" size="sm" onClick={() => setDrilledProject(null)}>
                Back to Workspace Overview
              </Button>
              <Button variant="primary" size="sm" onClick={() => onOpenDrawer(drilledProject, "overview")}>
                <PanelRightOpen className="h-3.5 w-3.5" /> Project Details
              </Button>
              <Button variant="default" size="sm" onClick={() => onOpenDrawer(drilledProject, "cleanup")}>
                <Sparkles className="h-3.5 w-3.5 text-amber-500" /> Cleanup Project
              </Button>
              <Button variant="ghost" size="sm" onClick={() => onOpenFolder(drilledProject.path)}>
                <FolderOpen className="h-3.5 w-3.5" /> Open Folder
              </Button>
            </div>
          )}

          {drilledProject ? (
            <DiskTreemap
              root={drilledTree}
              loading={loadingTree}
              onOpenFolder={onOpenFolder}
              onCleanArtifact={(node) =>
                onCleanPaths(drilledProject.path, [node.path], false).then(() =>
                  GetProjectDiskTree(drilledProject.path, 5).then(setDrilledTree)
                )
              }
            />
          ) : (
            <DiskTreemap
              root={syntheticGlobalRoot}
              onOpenFolder={onOpenFolder}
              onClickProjectNode={handleDrillProject}
              onOpenProjectDetails={(node) => {
                const match = projects.find((p) => p.path.toLowerCase() === node.path.toLowerCase());
                if (match) onOpenDrawer(match, "overview");
              }}
            />
          )}

          {/* Ranked Disk Consumers */}
          <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] overflow-hidden">
            <div className="px-4 py-2.5 border-b border-[var(--border-subtle)] text-xs font-semibold flex items-center justify-between">
              <span>Top Storage Consumers</span>
              <span className="text-[11px] text-[var(--text-muted)]">Click any row to drill down</span>
            </div>
            <div className="divide-y divide-[var(--border-subtle)] max-h-72 overflow-y-auto text-xs">
              {[...projects]
                .sort((a, b) => b.totalBytes - a.totalBytes)
                .slice(0, 25)
                .map((p) => {
                  const share = snapshot?.totalBytes ? (p.totalBytes / snapshot.totalBytes) * 100 : 0;
                  return (
                    <div
                      key={p.path}
                      onClick={() => handleDrillProject(types.DirNode.createFrom({ path: p.path }))}
                      className="px-4 py-2 flex items-center justify-between gap-3 hover:bg-[var(--bg-elevated)]/70 cursor-pointer"
                    >
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center gap-2">
                          <span className="font-medium truncate">{p.name}</span>
                          {!p.git?.hasGit && <Badge tone="neutral">No Git</Badge>}
                          {p.reclaimableBytes >= 100 * 1024 * 1024 && (
                            <Badge tone="amber">{formatBytes(p.reclaimableBytes)} artifacts</Badge>
                          )}
                        </div>
                        <div className="text-[10px] text-[var(--text-muted)] font-mono truncate">
                          {p.path}
                        </div>
                      </div>
                      <div className="flex items-center gap-3 shrink-0 tabular-nums">
                        <span className="text-[11px] text-[var(--text-muted)] w-20 text-right hidden sm:inline">
                          {formatNumber(p.totalFiles)} files
                        </span>
                        <span className="w-12 text-right text-[11px] text-[var(--text-secondary)]">
                          {share.toFixed(1)}%
                        </span>
                        <span className="w-20 text-right font-semibold">{formatBytes(p.totalBytes)}</span>
                        <div className="flex items-center gap-1 w-[60px] justify-end shrink-0">
                          <Button
                            variant="ghost"
                            size="icon"
                            className="h-7 w-7 text-[var(--text-muted)] hover:text-sky-500"
                            title="Open project details"
                            onClick={(e) => {
                              e.stopPropagation();
                              onOpenDrawer(p, "overview");
                            }}
                          >
                            <PanelRightOpen className="h-3.5 w-3.5" />
                          </Button>
                          <Button
                            variant="ghost"
                            size="icon"
                            className="h-7 w-7 text-[var(--text-muted)] hover:text-[var(--text-primary)]"
                            title="Open in Explorer"
                            onClick={(e) => {
                              e.stopPropagation();
                              onOpenFolder(p.path);
                            }}
                          >
                            <FolderOpen className="h-3.5 w-3.5" />
                          </Button>
                        </div>
                      </div>
                    </div>
                  );
                })}
            </div>
          </div>
        </>
      )}

      {subTab === "large_files" && (
        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] overflow-hidden">
          <div className="px-4 py-3 border-b border-[var(--border-subtle)] flex flex-wrap items-center justify-between gap-2 text-xs">
            <div>
              <span className="font-semibold">Top Largest Files</span>
              <span className="text-[var(--text-muted)] ml-2">
                Flags large tracked/unignored files inside Git repos that may benefit from Git LFS
              </span>
            </div>
            <div className="flex items-center gap-2">
              <select
                value={minMB}
                onChange={(e) => {
                  const val = Number(e.target.value);
                  setMinMB(val);
                  runLargeFilesScan(val);
                }}
                className="h-7 rounded border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-2 text-xs"
              >
                <option value={25}>≥ 25 MB</option>
                <option value={50}>≥ 50 MB</option>
                <option value={100}>≥ 100 MB</option>
                <option value={250}>≥ 250 MB</option>
              </select>
              <Button size="sm" onClick={() => runLargeFilesScan(minMB)} disabled={loadingLarge}>
                <RefreshCw className={cn("h-3.5 w-3.5", loadingLarge && "animate-spin")} />
                Scan
              </Button>
            </div>
          </div>

          <div className="divide-y divide-[var(--border-subtle)] max-h-[540px] overflow-y-auto text-xs">
            {loadingLarge ? (
              <div className="p-8 text-center text-[var(--text-muted)]">Scanning workspace for large files...</div>
            ) : largeFiles.length === 0 ? (
              <div className="p-8 text-center text-[var(--text-muted)]">No files ≥ {minMB} MB found.</div>
            ) : (
              largeFiles.map((lf) => (
                <div
                  key={lf.path}
                  className="px-4 py-2.5 flex items-center justify-between gap-3 hover:bg-[var(--bg-elevated)]/50"
                >
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-2 flex-wrap">
                      <span className="font-semibold truncate">{lf.name}</span>
                      {lf.projectName && <Badge tone="neutral">{lf.projectName}</Badge>}
                      {lf.isGitTracked && <Badge tone="rose">Tracked in Git</Badge>}
                      {lf.suggestLfs && !lf.isGitTracked && <Badge tone="amber">Consider Git LFS / .gitignore</Badge>}
                    </div>
                    <div className="text-[10px] font-mono text-[var(--text-muted)] truncate mt-0.5">
                      {lf.path}
                    </div>
                  </div>
                  <div className="flex items-center gap-3 shrink-0 tabular-nums">
                    <span className="font-semibold">{formatBytes(lf.bytes)}</span>
                    <Button
                      variant="ghost"
                      size="icon"
                      onClick={() => onOpenFolder(lf.path.replace(/\\[^\\]+$/, ""))}
                      title="Open containing folder"
                    >
                      <FolderOpen className="h-3.5 w-3.5" />
                    </Button>
                  </div>
                </div>
              ))
            )}
          </div>
        </div>
      )}

      {subTab === "stacks_history" && (
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
          <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] overflow-hidden">
            <div className="px-4 py-2.5 border-b border-[var(--border-subtle)] text-xs font-semibold">
              Storage by Tech Stack
            </div>
            <div className="p-4 space-y-3">
              {stackBreakdown.map((sb) => {
                const share = snapshot?.totalBytes ? (sb.bytes / snapshot.totalBytes) * 100 : 0;
                return (
                  <div key={sb.label} className="space-y-1 text-xs">
                    <div className="flex items-center justify-between">
                      <span className="font-medium">
                        {sb.label}{" "}
                        <span className="text-[var(--text-muted)]">({sb.count} projects)</span>
                      </span>
                      <span className="tabular-nums font-semibold">
                        {formatBytes(sb.bytes)}{" "}
                        <span className="text-[11px] font-normal text-[var(--text-muted)]">
                          ({share.toFixed(1)}%)
                        </span>
                      </span>
                    </div>
                    <div className="h-2 rounded-full bg-[var(--bg-elevated)] overflow-hidden">
                      <div
                        className="h-full rounded-full bg-sky-500"
                        style={{ width: `${Math.max(2, share)}%` }}
                      />
                    </div>
                  </div>
                );
              })}
            </div>
          </div>

          <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] overflow-hidden">
            <div className="px-4 py-2.5 border-b border-[var(--border-subtle)] text-xs font-semibold flex items-center justify-between">
              <span className="flex items-center gap-1.5">
                <History className="h-3.5 w-3.5 text-emerald-500" />
                Space Reclaimed History
              </span>
              <Badge tone="emerald" className="tabular-nums">
                Total freed: {formatBytes(totalEverFreed)}
              </Badge>
            </div>
            <div className="divide-y divide-[var(--border-subtle)] max-h-96 overflow-y-auto text-xs">
              {cleanupHistory.length === 0 ? (
                <div className="p-8 text-center text-[var(--text-muted)]">
                  No cleanups recorded yet. Clean artifacts in Space Optimizer to track savings here.
                </div>
              ) : (
                cleanupHistory.map((rec, idx) => (
                  <div key={`${rec.timestamp}-${idx}`} className="px-4 py-2 flex items-center justify-between gap-2">
                    <div className="min-w-0">
                      <div className="font-medium truncate">{rec.label}</div>
                      <div className="text-[10px] text-[var(--text-muted)]">
                        {formatRelativeTime(rec.timestamp)} · {formatNumber(rec.filesDeleted)} files
                      </div>
                    </div>
                    <Badge tone="emerald" className="tabular-nums shrink-0">
                      +{formatBytes(rec.bytesFreed)}
                    </Badge>
                  </div>
                ))
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
