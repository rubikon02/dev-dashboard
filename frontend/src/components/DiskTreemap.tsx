import { useEffect, useMemo, useRef, useState } from "react";
import {
  ChevronDown,
  ChevronRight,
  File,
  Folder,
  FolderOpen,
  PanelRightOpen,
  Sparkles,
  Trash2,
} from "lucide-react";
import { types } from "../../wailsjs/go/models";
import { cn, formatBytes, formatNumber } from "../lib/utils";
import { Badge, Button } from "./ui/primitives";

interface TreemapItem {
  node: types.DirNode;
  x: number;
  y: number;
  w: number;
  h: number;
  color: string;
}

function nodeColor(node: types.DirNode): string {
  if (node.isSynthetic) return "#475569";
  if (node.name === ".git") return "#e11d48";
  if (node.isArtifact) {
    switch (node.artifactKind) {
      case "node":
        return "#d97706";
      case "unity":
        return "#7c3aed";
      case "python":
        return "#0891b2";
      case "dotnet":
      case "rust":
        return "#4f46e5";
      default:
        return "#ea580c";
    }
  }
  return "#0284c7";
}

function squarifyLayout(nodes: types.DirNode[], width: number, height: number): TreemapItem[] {
  const valid = nodes.filter((n) => n.bytes > 0).sort((a, b) => b.bytes - a.bytes);
  const total = valid.reduce((acc, n) => acc + n.bytes, 0);
  if (total <= 0 || width <= 4 || height <= 4) return [];

  const items = valid.map((n) => ({
    node: n,
    area: (n.bytes / total) * width * height,
  }));

  const out: TreemapItem[] = [];

  function worstRatio(row: typeof items, shortSide: number): number {
    if (row.length === 0) return Infinity;
    const sum = row.reduce((a, r) => a + r.area, 0);
    let maxA = 0;
    let minA = Infinity;
    for (const r of row) {
      if (r.area > maxA) maxA = r.area;
      if (r.area < minA) minA = r.area;
    }
    const s2 = shortSide * shortSide;
    return Math.max((s2 * maxA) / (sum * sum), (sum * sum) / (s2 * minA));
  }

  function layoutRow(row: typeof items, rx: number, ry: number, rw: number, rh: number) {
    const sum = row.reduce((a, r) => a + r.area, 0);
    if (rw >= rh) {
      const colW = sum / rh;
      let curY = ry;
      for (const r of row) {
        const h = r.area / colW;
        out.push({ node: r.node, x: rx, y: curY, w: colW, h, color: nodeColor(r.node) });
        curY += h;
      }
      return { x: rx + colW, y: ry, w: rw - colW, h: rh };
    } else {
      const rowH = sum / rw;
      let curX = rx;
      for (const r of row) {
        const w = r.area / rowH;
        out.push({ node: r.node, x: curX, y: ry, w, h: rowH, color: nodeColor(r.node) });
        curX += w;
      }
      return { x: rx, y: ry + rowH, w: rw, h: rh - rowH };
    }
  }

  let rx = 0,
    ry = 0,
    rw = width,
    rh = height;
  let row: typeof items = [];

  for (const item of items) {
    const shortSide = Math.min(rw, rh);
    if (row.length === 0) {
      row.push(item);
    } else {
      const next = [...row, item];
      if (worstRatio(next, shortSide) <= worstRatio(row, shortSide)) {
        row = next;
      } else {
        const rem = layoutRow(row, rx, ry, rw, rh);
        rx = rem.x;
        ry = rem.y;
        rw = rem.w;
        rh = rem.h;
        row = [item];
      }
    }
  }
  if (row.length > 0) {
    layoutRow(row, rx, ry, rw, rh);
  }
  return out;
}

interface DiskTreemapProps {
  root: types.DirNode | null;
  loading?: boolean;
  onOpenFolder: (path: string) => void;
  onCleanArtifact?: (node: types.DirNode) => void;
  onClickProjectNode?: (node: types.DirNode) => void;
  onOpenProjectDetails?: (node: types.DirNode) => void;
}

export function DiskTreemap({
  root,
  loading,
  onOpenFolder,
  onCleanArtifact,
  onClickProjectNode,
  onOpenProjectDetails,
}: DiskTreemapProps) {
  const containerRef = useRef<HTMLDivElement>(null);
  const [size, setSize] = useState({ width: 700, height: 270 });
  const [trail, setTrail] = useState<types.DirNode[]>([]);
  const [hovered, setHovered] = useState<types.DirNode | null>(null);
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});

  useEffect(() => {
    setTrail([]);
    setHovered(null);
    if (root) {
      setExpanded({ [root.path]: true });
    }
  }, [root]);

  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;
    const obs = new ResizeObserver((entries) => {
      for (const entry of entries) {
        if (entry.contentRect.width > 0) {
          setSize({
            width: entry.contentRect.width,
            height: 270,
          });
        }
      }
    });
    obs.observe(el);
    return () => obs.disconnect();
  }, []);

  const currentNode = trail.length > 0 ? trail[trail.length - 1] : root;
  const children = currentNode?.children || [];
  const totalBytes = currentNode?.bytes || 1;

  const rects = useMemo(
    () => squarifyLayout(children, size.width, size.height),
    [children, size.width, size.height]
  );

  const handleBlockClick = (node: types.DirNode) => {
    if (onClickProjectNode && trail.length === 0 && node.children && node.children.length > 0) {
      onClickProjectNode(node);
      return;
    }
    if (!node.isSynthetic && node.children && node.children.length > 0) {
      setTrail((prev) => [...prev, node]);
    }
  };

  if (loading) {
    return (
      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-8 text-center text-xs text-[var(--text-muted)]">
        Scanning subfolder tree...
      </div>
    );
  }

  if (!root) {
    return (
      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-8 text-center text-xs text-[var(--text-muted)]">
        No disk tree data available.
      </div>
    );
  }

  return (
    <div className="space-y-3">
      {/* Breadcrumb + hover readout */}
      <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
        <div className="flex items-center gap-1 flex-wrap">
          <button
            onClick={() => setTrail([])}
            className={cn(
              "px-1.5 py-0.5 rounded hover:bg-[var(--bg-elevated)] cursor-pointer font-medium",
              trail.length === 0 ? "text-[var(--text-primary)]" : "text-[var(--text-secondary)]"
            )}
          >
            {root.name}
          </button>
          {trail.map((t, idx) => (
            <div key={t.path} className="flex items-center gap-1">
              <span className="text-[var(--text-muted)]">/</span>
              <button
                onClick={() => setTrail(trail.slice(0, idx + 1))}
                className={cn(
                  "px-1.5 py-0.5 rounded hover:bg-[var(--bg-elevated)] cursor-pointer",
                  idx === trail.length - 1
                    ? "text-[var(--text-primary)] font-medium"
                    : "text-[var(--text-secondary)]"
                )}
              >
                {t.name}
              </button>
            </div>
          ))}
          <Badge tone="neutral" className="ml-1 tabular-nums">
            {formatBytes(currentNode?.bytes || 0)}
          </Badge>
        </div>

        {hovered ? (
          <div className="text-[11px] text-[var(--text-secondary)] tabular-nums truncate max-w-md">
            <span className="font-medium text-[var(--text-primary)]">{hovered.name}</span> ·{" "}
            {formatBytes(hovered.bytes)} ({((hovered.bytes / totalBytes) * 100).toFixed(1)}%) ·{" "}
            {formatNumber(hovered.files)} files
          </div>
        ) : (
          <div className="text-[11px] text-[var(--text-muted)]">Click a block to zoom into subfolders</div>
        )}
      </div>

      {/* Squarified Treemap */}
      <div
        ref={containerRef}
        className="relative w-full rounded-xl overflow-hidden border border-[var(--border-subtle)] bg-[var(--bg-elevated)]"
        style={{ height: 270 }}
      >
        {rects.length === 0 ? (
          <div className="h-full flex items-center justify-center text-xs text-[var(--text-muted)]">
            No subfolders (files only: {formatBytes(currentNode?.bytes || 0)})
          </div>
        ) : (
          rects.map((r, i) => {
            const pct = ((r.node.bytes / totalBytes) * 100).toFixed(1);
            const showTitle = r.w > 64 && r.h > 28;
            const showSub = r.w > 88 && r.h > 44;
            const clickable = !r.node.isSynthetic && (r.node.children?.length || 0) > 0;
            return (
              <div
                key={`${r.node.path}-${i}`}
                onMouseEnter={() => setHovered(r.node)}
                onMouseLeave={() => setHovered(null)}
                onClick={() => handleBlockClick(r.node)}
                style={{
                  left: r.x,
                  top: r.y,
                  width: Math.max(0, r.w),
                  height: Math.max(0, r.h),
                  backgroundColor: r.color,
                }}
                className={cn(
                  "absolute border border-black/25 dark:border-zinc-950/60 p-1.5 overflow-hidden text-white transition-opacity select-none hover:brightness-110",
                  clickable && "cursor-pointer"
                )}
              >
                {showTitle && (
                  <div className="text-[11px] font-semibold leading-tight truncate drop-shadow-xs">
                    {r.node.name}
                  </div>
                )}
                {showSub && (
                  <div className="text-[10px] text-white/85 tabular-nums truncate">
                    {formatBytes(r.node.bytes)} ({pct}%)
                  </div>
                )}
              </div>
            );
          })
        )}
      </div>

      {/* Synchronized Folder Tree */}
      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] overflow-hidden">
        <div className="flex items-center justify-between gap-3 px-2.5 py-1.5 border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)]/50 text-[10px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
          <span className="flex-1 min-w-0 pl-1">Name</span>
          <div className="flex items-center gap-3 shrink-0">
            <span className="hidden sm:block w-32 text-right pr-1">Share</span>
            <span className="w-20 text-right">Size</span>
            <span className={cn("text-right", onOpenProjectDetails ? "w-[80px]" : "w-[52px]")}>
              Actions
            </span>
          </div>
        </div>
        <div className="divide-y divide-[var(--border-subtle)] max-h-72 overflow-y-auto">
          {children.length === 0 ? (
            <div className="p-3 text-xs text-[var(--text-muted)]">Folder contains only direct files.</div>
          ) : (
            children.map((child) => (
              <FolderTreeRow
                key={child.path + child.name}
                node={child}
                depth={0}
                parentBytes={totalBytes}
                expanded={expanded}
                onToggle={(p) => setExpanded((prev) => ({ ...prev, [p]: !prev[p] }))}
                onOpenFolder={onOpenFolder}
                onCleanArtifact={onCleanArtifact}
                onOpenProjectDetails={onOpenProjectDetails}
              />
            ))
          )}
        </div>
      </div>
    </div>
  );
}

function FolderTreeRow({
  node,
  depth,
  parentBytes,
  expanded,
  onToggle,
  onOpenFolder,
  onCleanArtifact,
  onOpenProjectDetails,
}: {
  node: types.DirNode;
  depth: number;
  parentBytes: number;
  expanded: Record<string, boolean>;
  onToggle: (path: string) => void;
  onOpenFolder: (path: string) => void;
  onCleanArtifact?: (node: types.DirNode) => void;
  onOpenProjectDetails?: (node: types.DirNode) => void;
}) {
  const hasKids = !node.isSynthetic && (node.children?.length || 0) > 0;
  const isOpen = Boolean(expanded[node.path]);
  const pct = parentBytes > 0 ? (node.bytes / parentBytes) * 100 : 0;

  return (
    <>
      <div
        className="flex items-center justify-between gap-3 px-2.5 py-1.5 text-xs hover:bg-[var(--bg-elevated)]/70"
        style={{ paddingLeft: `${10 + depth * 16}px` }}
      >
        <div className="flex items-center gap-1.5 min-w-0 flex-1">
          {hasKids ? (
            <button
              onClick={() => onToggle(node.path)}
              className="text-[var(--text-muted)] hover:text-[var(--text-primary)] cursor-pointer shrink-0"
            >
              {isOpen ? <ChevronDown className="h-3.5 w-3.5" /> : <ChevronRight className="h-3.5 w-3.5" />}
            </button>
          ) : (
            <span className="w-3.5 shrink-0" />
          )}

          {node.isSynthetic ? (
            <File className="h-3.5 w-3.5 text-[var(--text-muted)] shrink-0" />
          ) : (
            <Folder
              className={cn(
                "h-3.5 w-3.5 shrink-0",
                node.isArtifact ? "text-amber-500" : node.name === ".git" ? "text-rose-500" : "text-sky-500"
              )}
            />
          )}

          <span className="truncate font-medium text-[var(--text-primary)]">{node.name}</span>
          {node.isArtifact && (
            <Badge tone="amber" className="text-[10px] py-0 shrink-0">
              <Sparkles className="h-2.5 w-2.5" />
              {node.artifactKind}
            </Badge>
          )}
        </div>

        <div className="flex items-center gap-3 shrink-0">
          <div className="hidden sm:flex items-center gap-2 w-32 shrink-0">
            <div className="flex-1 h-1.5 rounded-full bg-[var(--bg-elevated)] overflow-hidden">
              <div
                className={cn(
                  "h-full rounded-full",
                  node.isArtifact ? "bg-amber-500" : node.name === ".git" ? "bg-rose-500" : "bg-sky-500"
                )}
                style={{ width: `${Math.min(100, Math.max(2, pct))}%` }}
              />
            </div>
            <span className="w-9 text-right text-[10px] tabular-nums text-[var(--text-muted)] shrink-0">
              {pct.toFixed(0)}%
            </span>
          </div>

          <span className="w-20 text-right font-medium tabular-nums text-[var(--text-primary)] shrink-0">
            {formatBytes(node.bytes)}
          </span>

          <div
            className={cn(
              "flex items-center justify-end gap-1 shrink-0",
              onOpenProjectDetails ? "w-[80px]" : "w-[52px]"
            )}
          >
            {onOpenProjectDetails && (
              depth === 0 && !node.isSynthetic ? (
                <Button
                  variant="ghost"
                  size="icon"
                  className="h-6 w-6 text-[var(--text-muted)] hover:text-sky-500"
                  onClick={() => onOpenProjectDetails(node)}
                  title="Open project details"
                >
                  <PanelRightOpen className="h-3 w-3" />
                </Button>
              ) : (
                <span className="h-6 w-6 inline-block shrink-0" />
              )
            )}

            {!node.isSynthetic ? (
              <Button
                variant="ghost"
                size="icon"
                className="h-6 w-6 text-[var(--text-muted)] hover:text-[var(--text-primary)]"
                onClick={() => onOpenFolder(node.path)}
                title="Open in Explorer"
              >
                <FolderOpen className="h-3 w-3" />
              </Button>
            ) : (
              <span className="h-6 w-6 inline-block shrink-0" />
            )}

            {node.isArtifact && onCleanArtifact ? (
              <Button
                variant="ghost"
                size="icon"
                className="h-6 w-6 text-rose-500/80 hover:text-rose-400 hover:bg-rose-500/10"
                onClick={() => onCleanArtifact(node)}
                title="Delete artifact folder"
              >
                <Trash2 className="h-3 w-3" />
              </Button>
            ) : (
              <span className="h-6 w-6 inline-block shrink-0" />
            )}
          </div>
        </div>
      </div>

      {isOpen &&
        node.children?.map((kid) => (
          <FolderTreeRow
            key={kid.path + kid.name}
            node={kid}
            depth={depth + 1}
            parentBytes={node.bytes}
            expanded={expanded}
            onToggle={onToggle}
            onOpenFolder={onOpenFolder}
            onCleanArtifact={onCleanArtifact}
            onOpenProjectDetails={onOpenProjectDetails}
          />
        ))}
    </>
  );
}
