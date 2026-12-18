import { useMemo, useState } from "react";
import { FolderOpen, HardDrive, Sparkles } from "lucide-react";
import { GetProjectDiskTree } from "../../wailsjs/go/main/App";
import { types } from "../../wailsjs/go/models";
import { DrawerTab, formatBytes, formatNumber } from "../lib/utils";
import { DiskTreemap } from "./DiskTreemap";
import { Badge, Button } from "./ui/primitives";

interface DiskOverviewViewProps {
  snapshot: types.DashboardSnapshot | null;
  onOpenDrawer: (project: types.Project, tab?: DrawerTab) => void;
  onOpenFolder: (path: string) => void;
  onCleanPaths: (projectPath: string, paths: string[], useRecycleBin: boolean) => Promise<number>;
}

export function DiskOverviewView({
  snapshot,
  onOpenDrawer,
  onOpenFolder,
  onCleanPaths,
}: DiskOverviewViewProps) {
  const [drilledProject, setDrilledProject] = useState<types.Project | null>(null);
  const [drilledTree, setDrilledTree] = useState<types.DirNode | null>(null);
  const [loadingTree, setLoadingTree] = useState(false);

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

  return (
    <div className="space-y-4 overflow-y-auto pr-1">
      <div className="flex items-center justify-between flex-wrap gap-2">
        <div className="flex items-center gap-2">
          <HardDrive className="h-4 w-4 text-sky-500" />
          <h2 className="text-sm font-semibold">
            {drilledProject
              ? `Disk Breakdown: ${drilledProject.name}`
              : "Global Workspace Disk Explorer"}
          </h2>
          {snapshot && (
            <Badge tone="neutral" className="tabular-nums">
              {formatBytes(drilledProject ? drilledProject.totalBytes : snapshot.totalBytes)}
            </Badge>
          )}
        </div>

        {drilledProject && (
          <div className="flex items-center gap-2">
            <Button variant="outline" size="sm" onClick={() => setDrilledProject(null)}>
              Back to Workspace Overview
            </Button>
            <Button variant="default" size="sm" onClick={() => onOpenDrawer(drilledProject, "cleanup")}>
              <Sparkles className="h-3.5 w-3.5 text-amber-500" /> Cleanup Project
            </Button>
          </div>
        )}
      </div>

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
                  <div className="flex items-center gap-4 shrink-0 tabular-nums">
                    <span className="text-[11px] text-[var(--text-muted)]">
                      {formatNumber(p.totalFiles)} files
                    </span>
                    <span className="w-12 text-right text-[11px] text-[var(--text-secondary)]">
                      {share.toFixed(1)}%
                    </span>
                    <span className="w-20 text-right font-semibold">{formatBytes(p.totalBytes)}</span>
                    <Button
                      variant="ghost"
                      size="icon"
                      onClick={(e) => {
                        e.stopPropagation();
                        onOpenFolder(p.path);
                      }}
                    >
                      <FolderOpen className="h-3.5 w-3.5" />
                    </Button>
                  </div>
                </div>
              );
            })}
        </div>
      </div>
    </div>
  );
}
