import { memo, useEffect, useMemo, useRef, useState } from "react";
import {
  ColumnDef,
  flexRender,
  getCoreRowModel,
  getSortedRowModel,
  SortingState,
  useReactTable,
} from "@tanstack/react-table";
import * as DropdownMenu from "@radix-ui/react-dropdown-menu";
import {
  AlertTriangle,
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  CheckCircle2,
  ChevronDown,
  ExternalLink,
  FileArchive,
  FolderOpen,
  GitBranch,
  HardDrive,
  MoreHorizontal,
  RefreshCw,
  ShieldAlert,
  Sparkles,
  Star,
  Terminal,
  Trash2,
  UserCheck,
  Users,
} from "lucide-react";
import { types } from "../../wailsjs/go/models";
import {
  cn,
  DrawerTab,
  formatBytes,
  formatNumber,
  formatRelativeTime,
  ideDisplayName,
  STACK_LABELS,
} from "../lib/utils";
import { Badge, Button, HintTooltip } from "./ui/primitives";

interface ProjectTableProps {
  projects: types.Project[];
  looseFiles: types.LooseFile[];
  detectedIDEs: types.DetectedIDE[];
  selectedPath: string | null;
  density: "comfortable" | "compact";
  sortBy: string;
  sortDesc: boolean;
  onSortChange: (id: string, desc: boolean) => void;
  onSelectPath: (path: string) => void;
  onOpenDrawer: (project: types.Project, tab?: DrawerTab) => void;
  onOpenTool: (projectPath: string, toolID: string) => void;
  onOpenFolder: (path: string) => void;
  onOpenURL: (url: string) => void;
  onFetchRepo: (projectPath: string) => void;
  onTogglePin: (projectPath: string) => void;
}

export const ProjectTable = memo(function ProjectTable({
  projects,
  looseFiles,
  detectedIDEs,
  selectedPath,
  density,
  sortBy,
  sortDesc,
  onSortChange,
  onSelectPath,
  onOpenDrawer,
  onOpenTool,
  onOpenFolder,
  onOpenURL,
  onFetchRepo,
  onTogglePin,
}: ProjectTableProps) {
  const sorting = useMemo<SortingState>(
    () => [{ id: sortBy || "totalBytes", desc: sortDesc }],
    [sortBy, sortDesc]
  );
  const [showLoose, setShowLoose] = useState(false);
  const rowRefs = useRef<Record<string, HTMLTableRowElement | null>>({});

  const maxBytes = useMemo(
    () => Math.max(1, ...projects.map((p) => p.totalBytes || 0)),
    [projects]
  );

  const availableEditors = useMemo(
    () => detectedIDEs.filter((i) => i.found && (i.kind === "editor" || i.kind === "jetbrains")),
    [detectedIDEs]
  );

  const columns = useMemo<ColumnDef<types.Project>[]>(
    () => [
      {
        accessorKey: "name",
        header: "Project",
        cell: ({ row }) => {
          const p = row.original;
          const dupCount = p.duplicateRemotePaths?.length || 0;
          return (
            <div className="flex items-start gap-2.5 min-w-0">
              <button
                onClick={(e) => {
                  e.stopPropagation();
                  onTogglePin(p.path);
                }}
                className={cn(
                  "mt-0.5 shrink-0 transition-colors cursor-pointer",
                  p.isPinned
                    ? "text-amber-400"
                    : "text-[var(--text-muted)]/40 hover:text-amber-400"
                )}
                title={p.isPinned ? "Unpin (p)" : "Pin (p)"}
              >
                <Star className={cn("h-3.5 w-3.5", p.isPinned && "fill-amber-400")} />
              </button>

              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-1.5 flex-wrap">
                  <span className="font-semibold text-[13px] text-[var(--text-primary)] truncate">
                    {p.name}
                  </span>
                  {p.parentGroup && (
                    <Badge tone="neutral" className="text-[10px]">
                      {p.parentGroup}
                    </Badge>
                  )}
                  {p.isSelf && <Badge tone="sky">This App</Badge>}
                  {p.unityVersion && (
                    <Badge tone="violet">Unity {p.unityVersion}</Badge>
                  )}
                  {dupCount > 0 && (
                    <HintTooltip
                      content={`Same remote as: ${p.duplicateRemotePaths?.join(", ")}`}
                    >
                      <Badge tone="amber">
                        <AlertTriangle className="h-3 w-3" />
                        Duplicate
                      </Badge>
                    </HintTooltip>
                  )}
                  {p.git?.hasRemote && (
                    <span
                      title={
                        p.git.isOwnedByUser
                          ? `Owned by ${p.git.owner}`
                          : `External (${p.git.owner || p.git.host})`
                      }
                      className={cn(
                        "inline-flex items-center gap-0.5 text-[10px] px-1.5 py-0.5 rounded border",
                        p.git.isOwnedByUser
                          ? "border-sky-500/25 bg-sky-500/10 text-sky-600 dark:text-sky-300"
                          : "border-zinc-500/20 bg-zinc-500/10 text-[var(--text-muted)]"
                      )}
                    >
                      {p.git.isOwnedByUser ? (
                        <UserCheck className="h-2.5 w-2.5" />
                      ) : (
                        <Users className="h-2.5 w-2.5" />
                      )}
                      {p.git.owner || p.git.host}
                    </span>
                  )}
                </div>

                <div className="mt-1 flex items-center gap-1.5 flex-wrap">
                  {p.stacks
                    ?.filter((s) => s !== "unity")
                    .slice(0, 4)
                    .map((s) => (
                      <span
                        key={s}
                        className="text-[10px] px-1.5 py-0.2 rounded bg-[var(--bg-elevated)] text-[var(--text-secondary)] border border-[var(--border-subtle)]"
                      >
                        {STACK_LABELS[s] || s}
                      </span>
                    ))}
                  {p.note && (
                    <span className="text-[11px] text-[var(--text-muted)] truncate max-w-xs">
                      · {p.note}
                    </span>
                  )}
                </div>
              </div>
            </div>
          );
        },
      },
      {
        id: "backup",
        accessorFn: (row) => row.git?.backupStatus || "no_git",
        header: "Git & Backup",
        cell: ({ row }) => {
          const g = row.original.git;
          if (!g || !g.hasGit) {
            return <Badge tone="neutral">No Git</Badge>;
          }
          if (g.backupStatus === "local_only") {
            return (
              <div className="space-y-1">
                <Badge tone="amber">Local Git Only</Badge>
                <div className="text-[10px] text-[var(--text-muted)] flex items-center gap-1 truncate max-w-[150px]">
                  <GitBranch className="h-2.5 w-2.5 shrink-0" />
                  <span className="truncate">{g.currentBranch || "main"}</span>
                </div>
              </div>
            );
          }
          if (g.backupStatus === "backed_up") {
            return (
              <div className="space-y-1">
                <Badge tone="emerald">
                  <CheckCircle2 className="h-3 w-3" />
                  Backed Up
                </Badge>
                <div className="text-[10px] text-[var(--text-muted)] flex items-center gap-1 truncate max-w-[150px]">
                  <GitBranch className="h-2.5 w-2.5 shrink-0" />
                  <span className="truncate">{g.currentBranch}</span>
                </div>
              </div>
            );
          }
          const issueText = g.backupIssues?.join(" · ") || "Needs push";
          return (
            <HintTooltip content={issueText}>
              <div className="space-y-1">
                <Badge tone="rose">
                  <ShieldAlert className="h-3 w-3" />
                  Needs Push
                </Badge>
                <div className="text-[10px] text-rose-500 dark:text-rose-400 truncate max-w-[175px]">
                  {issueText}
                </div>
              </div>
            </HintTooltip>
          );
        },
      },
      {
        id: "activity",
        accessorFn: (row) => row.git?.localLastDate || row.lastModified || "",
        header: "Activity Pulse",
        cell: ({ row }) => {
          const p = row.original;
          const g = p.git;
          if (!g || !g.hasGit) {
            return (
              <div className="text-xs text-[var(--text-secondary)]">
                <div>FS {formatRelativeTime(p.lastModified)}</div>
                <div className="text-[10px] text-[var(--text-muted)]">No commit history</div>
              </div>
            );
          }

          const hasRemoteUpdate =
            g.activityState === "remote_newer" ||
            g.activityState === "behind" ||
            g.activityState === "diverged";

          return (
            <div className="space-y-1 max-w-[230px]">
              <div className="flex items-center gap-1.5 text-xs">
                <span className="text-[var(--text-primary)] font-medium">
                  {formatRelativeTime(g.localLastDate)}
                </span>
                {g.localLastAuthor && (
                  <span className="text-[11px] text-[var(--text-muted)] truncate">
                    by {g.localLastAuthor}
                  </span>
                )}
              </div>

              {hasRemoteUpdate ? (
                <div className="inline-flex items-center gap-1 rounded bg-violet-500/15 border border-violet-500/30 px-1.5 py-0.5 text-[10px] text-violet-600 dark:text-violet-300 max-w-full truncate">
                  <ArrowDown className="h-2.5 w-2.5 shrink-0" />
                  <span className="truncate">
                    {g.behindCount > 0 ? `↓${g.behindCount} behind` : "Remote newer"} ·{" "}
                    {formatRelativeTime(g.remoteLatestDate)}
                    {g.remoteLatestBranch ? ` (${g.remoteLatestBranch})` : ""}
                  </span>
                </div>
              ) : g.aheadCount > 0 ? (
                <div className="inline-flex items-center gap-1 rounded bg-amber-500/15 border border-amber-500/30 px-1.5 py-0.5 text-[10px] text-amber-700 dark:text-amber-300">
                  <ArrowUp className="h-2.5 w-2.5" />
                  <span>↑{g.aheadCount} ahead of origin</span>
                </div>
              ) : (
                <div className="text-[10px] text-[var(--text-muted)] truncate">
                  {g.localLastMsg || "—"}
                </div>
              )}
            </div>
          );
        },
      },
      {
        accessorKey: "totalBytes",
        header: "Disk Size",
        cell: ({ row }) => {
          const p = row.original;
          const pct = Math.max(2, Math.min(100, (p.totalBytes / maxBytes) * 100));
          return (
            <div className="w-36 space-y-1">
              <div className="flex items-center justify-between text-xs tabular-nums">
                <span className="font-semibold text-[var(--text-primary)]">
                  {formatBytes(p.totalBytes)}
                </span>
                <span className="text-[10px] text-[var(--text-muted)]">
                  {formatNumber(p.totalFiles)} files
                </span>
              </div>
              <div className="h-1.5 w-full rounded-full bg-[var(--bg-elevated)] overflow-hidden">
                <div
                  className={cn(
                    "h-full rounded-full transition-all",
                    p.totalBytes > 2 * 1024 * 1024 * 1024
                      ? "bg-rose-500"
                      : p.totalBytes > 500 * 1024 * 1024
                      ? "bg-amber-500"
                      : "bg-sky-500"
                  )}
                  style={{ width: `${pct}%` }}
                />
              </div>
              {p.reclaimableBytes >= 50 * 1024 * 1024 && (
                <button
                  onClick={(e) => {
                    e.stopPropagation();
                    onOpenDrawer(p, "cleanup");
                  }}
                  className="inline-flex items-center gap-1 text-[10px] text-amber-600 dark:text-amber-400 hover:underline cursor-pointer"
                >
                  <Sparkles className="h-2.5 w-2.5" />
                  <span>{formatBytes(p.reclaimableBytes)} cleanable</span>
                </button>
              )}
            </div>
          );
        },
      },
      {
        id: "actions",
        header: () => <span className="sr-only">Actions</span>,
        cell: ({ row }) => {
          const p = row.original;
          const primaryTool = p.recommendedIde || "antigravity-ide";
          return (
            <div
              className="flex items-center justify-end gap-1"
              onClick={(e) => e.stopPropagation()}
            >
              <Button
                variant="default"
                size="sm"
                onClick={() => onOpenTool(p.path, primaryTool)}
                title={`Open in ${ideDisplayName(primaryTool)} (o)`}
              >
                <span className="max-w-[92px] truncate">{ideDisplayName(primaryTool)}</span>
              </Button>

              <DropdownMenu.Root>
                <DropdownMenu.Trigger asChild>
                  <Button variant="ghost" size="icon" title="Open in...">
                    <ChevronDown className="h-3.5 w-3.5" />
                  </Button>
                </DropdownMenu.Trigger>
                <DropdownMenu.Portal>
                  <DropdownMenu.Content
                    align="end"
                    sideOffset={4}
                    className="z-50 min-w-[190px] rounded-lg border border-[var(--border-strong)] bg-[var(--bg-surface)] p-1 shadow-xl text-xs"
                  >
                    <DropdownMenu.Item
                      onSelect={() => onOpenTool(p.path, "explorer")}
                      className="flex items-center gap-2 rounded px-2 py-1.5 hover:bg-[var(--bg-elevated)] cursor-pointer outline-none"
                    >
                      <FolderOpen className="h-3.5 w-3.5 text-sky-500" />
                      <span>File Explorer</span>
                    </DropdownMenu.Item>
                    <DropdownMenu.Item
                      onSelect={() => onOpenTool(p.path, "terminal")}
                      className="flex items-center gap-2 rounded px-2 py-1.5 hover:bg-[var(--bg-elevated)] cursor-pointer outline-none"
                    >
                      <Terminal className="h-3.5 w-3.5 text-emerald-500" />
                      <span>Terminal</span>
                    </DropdownMenu.Item>
                    {p.unityVersion && (
                      <DropdownMenu.Item
                        onSelect={() => onOpenTool(p.path, "unity")}
                        className="flex items-center gap-2 rounded px-2 py-1.5 hover:bg-[var(--bg-elevated)] cursor-pointer outline-none"
                      >
                        <Sparkles className="h-3.5 w-3.5 text-violet-500" />
                        <span>Unity {p.unityVersion}</span>
                      </DropdownMenu.Item>
                    )}
                    <DropdownMenu.Separator className="my-1 h-px bg-[var(--border-subtle)]" />
                    {availableEditors.map((ide) => (
                      <DropdownMenu.Item
                        key={ide.id}
                        onSelect={() => onOpenTool(p.path, ide.id)}
                        className="flex items-center gap-2 rounded px-2 py-1.5 hover:bg-[var(--bg-elevated)] cursor-pointer outline-none"
                      >
                        <span className="h-1.5 w-1.5 rounded-full bg-sky-500" />
                        <span>{ide.name}</span>
                      </DropdownMenu.Item>
                    ))}
                  </DropdownMenu.Content>
                </DropdownMenu.Portal>
              </DropdownMenu.Root>

              {p.git?.webUrl && (
                <Button
                  variant="ghost"
                  size="icon"
                  onClick={() => onOpenURL(p.git.webUrl)}
                  title={`Open on ${p.git.host || "web"} (g)`}
                >
                  <ExternalLink className="h-3.5 w-3.5" />
                </Button>
              )}

              {p.git?.hasRemote && (
                <Button
                  variant="ghost"
                  size="icon"
                  onClick={() => onFetchRepo(p.path)}
                  title="Fetch remote (f)"
                >
                  <RefreshCw className="h-3.5 w-3.5" />
                </Button>
              )}

              <Button
                variant="ghost"
                size="icon"
                onClick={() => onOpenDrawer(p, "overview")}
                title="Project details & options (Enter)"
              >
                <MoreHorizontal className="h-3.5 w-3.5" />
              </Button>
            </div>
          );
        },
      },
    ],
    [availableEditors, maxBytes, onFetchRepo, onOpenDrawer, onOpenTool, onOpenURL, onTogglePin]
  );

  const table = useReactTable({
    data: projects,
    columns,
    state: { sorting },
    onSortingChange: (updater) => {
      const next = typeof updater === "function" ? updater(sorting) : updater;
      if (next[0]) {
        onSortChange(next[0].id, Boolean(next[0].desc));
      }
    },
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
  });

  useEffect(() => {
    if (selectedPath && rowRefs.current[selectedPath]) {
      rowRefs.current[selectedPath]?.scrollIntoView({ block: "nearest" });
    }
  }, [selectedPath]);

  const rows = table.getRowModel().rows;

  return (
    <div className="flex flex-col flex-1 min-h-0 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] overflow-hidden">
      <div className="flex-1 overflow-auto">
        <table className="w-full border-collapse text-left">
          <thead className="sticky top-0 z-10 bg-[var(--bg-elevated)]/95 backdrop-blur border-b border-[var(--border-subtle)] text-[11px] font-medium text-[var(--text-muted)]">
            {table.getHeaderGroups().map((hg) => (
              <tr key={hg.id}>
                {hg.headers.map((header) => {
                  const canSort = header.column.getCanSort();
                  const sorted = header.column.getIsSorted();
                  return (
                    <th
                      key={header.id}
                      onClick={canSort ? header.column.getToggleSortingHandler() : undefined}
                      className={cn(
                        "px-3.5 py-2.5 select-none whitespace-nowrap",
                        canSort && "cursor-pointer hover:text-[var(--text-primary)]"
                      )}
                    >
                      <div className="inline-flex items-center gap-1">
                        {flexRender(header.column.columnDef.header, header.getContext())}
                        {canSort && (
                          <ArrowUpDown
                            className={cn("h-3 w-3", sorted ? "text-sky-500" : "opacity-40")}
                          />
                        )}
                      </div>
                    </th>
                  );
                })}
              </tr>
            ))}
          </thead>

          <tbody className="divide-y divide-[var(--border-subtle)] text-xs">
            {rows.length === 0 ? (
              <tr>
                <td colSpan={5} className="py-12 text-center text-[var(--text-muted)]">
                  No projects match the active filter.
                </td>
              </tr>
            ) : (
              rows.map((row) => {
                const p = row.original;
                const isSelected = selectedPath === p.path;
                return (
                  <tr
                    key={p.path}
                    ref={(el) => {
                      rowRefs.current[p.path] = el;
                    }}
                    onClick={() => onSelectPath(p.path)}
                    onDoubleClick={() => onOpenDrawer(p, "overview")}
                    className={cn(
                      "transition-colors cursor-pointer",
                      isSelected
                        ? "bg-sky-500/10 ring-1 ring-inset ring-sky-500/35"
                        : "hover:bg-[var(--bg-elevated)]/60"
                    )}
                  >
                    {row.getVisibleCells().map((cell) => (
                      <td
                        key={cell.id}
                        className={cn(
                          "px-3.5 align-middle",
                          density === "compact" ? "py-1.5" : "py-2.5"
                        )}
                      >
                        {flexRender(cell.column.columnDef.cell, cell.getContext())}
                      </td>
                    ))}
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>

      {looseFiles && looseFiles.length > 0 && (
        <div className="border-t border-[var(--border-subtle)] bg-[var(--bg-elevated)]/60 px-3.5 py-2 text-xs">
          <div className="flex items-center justify-between">
            <button
              onClick={() => setShowLoose((v) => !v)}
              className="flex items-center gap-2 text-[var(--text-secondary)] hover:text-[var(--text-primary)] cursor-pointer"
            >
              <FileArchive className="h-3.5 w-3.5 text-amber-500" />
              <span>
                {looseFiles.length} loose file(s) in workspace root (
                {formatBytes(looseFiles.reduce((a, f) => a + f.bytes, 0))})
              </span>
            </button>
            <Button
              variant="ghost"
              size="sm"
              onClick={() => setShowLoose((v) => !v)}
            >
              {showLoose ? "Hide" : "Show"}
            </Button>
          </div>
          {showLoose && (
            <div className="mt-2 flex flex-wrap gap-2">
              {looseFiles.map((lf) => (
                <div
                  key={lf.path}
                  className="inline-flex items-center gap-2 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1"
                >
                  <span className="font-medium">{lf.name}</span>
                  <span className="text-[var(--text-muted)] tabular-nums">
                    {formatBytes(lf.bytes)}
                  </span>
                  <button
                    onClick={() => onOpenFolder(lf.path.replace(/\\[^\\]+$/, ""))}
                    className="text-sky-500 hover:underline cursor-pointer"
                  >
                    Reveal
                  </button>
                </div>
              ))}
            </div>
          )}
        </div>
      )}
    </div>
  );
});
