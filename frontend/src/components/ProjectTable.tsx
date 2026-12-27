import { Fragment, memo, useEffect, useMemo, useRef, useState } from "react";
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
  FileText,
  FolderOpen,
  GitBranch,
  MoreHorizontal,
  RefreshCw,
  ShieldAlert,
  Sparkles,
  Star,
  Tag,
  Terminal,
  UploadCloud,
  UserCheck,
  Users,
  X,
} from "lucide-react";
import { types } from "../../wailsjs/go/models";
import {
  CATEGORY_COLOR_CLASSES,
  CategoryMetaDef,
  findCategory,
  formatCategoryLabel,
  SEMESTERS,
} from "../lib/categories";
import {
  cn,
  DrawerTab,
  formatBytes,
  formatNumber,
  formatRelativeTime,
  GroupByMode,
  ideDisplayName,
  STACK_LABELS,
} from "../lib/utils";
import { Badge, Button, Checkbox, HintTooltip } from "./ui/primitives";
import { ToolIcon } from "./ui/ToolIcon";

interface ProjectTableProps {
  projects: types.Project[];
  looseFiles: types.LooseFile[];
  detectedIDEs: types.DetectedIDE[];
  config: types.AppConfig | null;
  categories: CategoryMetaDef[];
  groupBy: GroupByMode;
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
  onSetCategory: (project: types.Project, category: string, semester?: number) => void;
  onBulkSetCategory: (projectPaths: string[], category: string, semester?: number) => void;
  onOpenPublish: (project: types.Project) => void;
  onOpenReadme: (project: types.Project) => void;
}

export const ProjectTable = memo(function ProjectTable({
  projects,
  looseFiles,
  detectedIDEs,
  config,
  categories,
  groupBy,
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
  onSetCategory,
  onBulkSetCategory,
  onOpenPublish,
  onOpenReadme,
}: ProjectTableProps) {
  const sorting = useMemo<SortingState>(
    () => [{ id: sortBy || "totalBytes", desc: sortDesc }],
    [sortBy, sortDesc]
  );
  const [showLoose, setShowLoose] = useState(false);
  const [checkedPaths, setCheckedPaths] = useState<Set<string>>(() => new Set());
  const rowRefs = useRef<Record<string, HTMLTableRowElement | null>>({});

  const toggleChecked = (path: string) => {
    setCheckedPaths((prev) => {
      const next = new Set(prev);
      if (next.has(path)) next.delete(path);
      else next.add(path);
      return next;
    });
  };

  const allVisibleChecked =
    projects.length > 0 && projects.every((p) => checkedPaths.has(p.path));

  const toggleAllChecked = () => {
    if (allVisibleChecked) {
      setCheckedPaths(new Set());
    } else {
      setCheckedPaths(new Set(projects.map((p) => p.path)));
    }
  };

  const checkedList = useMemo(() => Array.from(checkedPaths), [checkedPaths]);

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
        id: "select",
        enableSorting: false,
        header: () => (
          <Checkbox
            checked={allVisibleChecked}
            onCheckedChange={toggleAllChecked}
            aria-label="Select all"
          />
        ),
        cell: ({ row }) => {
          const p = row.original;
          return (
            <div onClick={(e) => e.stopPropagation()}>
              <Checkbox
                checked={checkedPaths.has(p.path)}
                onCheckedChange={() => toggleChecked(p.path)}
                aria-label={`Select ${p.name}`}
              />
            </div>
          );
        },
      },
      {
        accessorKey: "name",
        header: "Project",
        cell: ({ row }) => {
          const p = row.original;
          const dupCount = p.duplicateRemotePaths?.length || 0;
          const catDef = findCategory(p.category, config);
          const catClass = catDef
            ? CATEGORY_COLOR_CLASSES[catDef.color] || CATEGORY_COLOR_CLASSES.neutral
            : "border-dashed border-[var(--border-strong)] bg-transparent text-[var(--text-muted)] hover:border-sky-500 hover:text-sky-500";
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

                  {/* Inline clickable Category picker */}
                  <DropdownMenu.Root>
                    <DropdownMenu.Trigger asChild>
                      <button
                        type="button"
                        onClick={(e) => e.stopPropagation()}
                        className={cn(
                          "inline-flex items-center gap-1 rounded border px-1.5 py-0.2 text-[10px] font-medium cursor-pointer transition-colors",
                          catClass
                        )}
                        title="Change category"
                      >
                        <Tag className="h-2.5 w-2.5 opacity-70" />
                        <span>{formatCategoryLabel(p.category, p.semester, config)}</span>
                      </button>
                    </DropdownMenu.Trigger>
                    <DropdownMenu.Portal>
                      <DropdownMenu.Content
                        align="start"
                        sideOffset={4}
                        onClick={(e) => e.stopPropagation()}
                        className="z-50 min-w-[200px] rounded-lg border border-[var(--border-strong)] bg-[var(--bg-surface)] p-1 shadow-xl text-xs"
                      >
                        {categories.map((c) => (
                          <DropdownMenu.Item
                            key={c.id}
                            onSelect={() => onSetCategory(p, c.id, c.id === "studies" ? p.semester || 0 : 0)}
                            className="flex items-center justify-between gap-2 rounded px-2 py-1.5 hover:bg-[var(--bg-elevated)] cursor-pointer outline-none"
                          >
                            <span>{c.label}</span>
                            {p.category === c.id && <CheckCircle2 className="h-3 w-3 text-emerald-500" />}
                          </DropdownMenu.Item>
                        ))}
                        <DropdownMenu.Separator className="my-1 h-px bg-[var(--border-subtle)]" />
                        <div className="px-2 py-1">
                          <div className="text-[10px] text-[var(--text-muted)] mb-1">
                            {config?.universityLabel || "Studies"} Semester (quick set)
                          </div>
                          <div className="grid grid-cols-5 gap-1">
                            {SEMESTERS.map((s) => (
                              <button
                                key={s}
                                type="button"
                                onClick={() => onSetCategory(p, "studies", s)}
                                className={cn(
                                  "rounded border py-0.5 text-[10px] font-medium cursor-pointer",
                                  p.category === "studies" && p.semester === s
                                    ? "border-sky-500 bg-sky-500/20 text-sky-400"
                                    : "border-[var(--border-subtle)] hover:border-sky-500"
                                )}
                              >
                                S{s}
                              </button>
                            ))}
                          </div>
                        </div>
                        {p.category && (
                          <>
                            <DropdownMenu.Separator className="my-1 h-px bg-[var(--border-subtle)]" />
                            <DropdownMenu.Item
                              onSelect={() => onSetCategory(p, "", 0)}
                              className="flex items-center gap-2 rounded px-2 py-1.5 text-[var(--text-muted)] hover:bg-[var(--bg-elevated)] cursor-pointer outline-none"
                            >
                              <X className="h-3 w-3" />
                              <span>Clear category</span>
                            </DropdownMenu.Item>
                          </>
                        )}
                      </DropdownMenu.Content>
                    </DropdownMenu.Portal>
                  </DropdownMenu.Root>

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
                  {p.subject && (
                    <span className="text-[11px] font-medium text-[var(--text-secondary)] truncate max-w-xs">
                      {p.subject}
                    </span>
                  )}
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
                  {!p.hasReadme && (
                    <button
                      type="button"
                      onClick={(e) => {
                        e.stopPropagation();
                        onOpenReadme(p);
                      }}
                      className="text-[10px] px-1.5 py-0.2 rounded border border-dashed border-amber-500/40 text-amber-500 hover:bg-amber-500/10 cursor-pointer"
                      title="Generate README.md"
                    >
                      + README
                    </button>
                  )}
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
              className="flex items-center justify-end gap-1 shrink-0"
              onClick={(e) => e.stopPropagation()}
            >
              {/* Unified split IDE launcher button */}
              <div className="inline-flex items-center h-7 w-[58px] rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] overflow-hidden shrink-0">
                <button
                  type="button"
                  onClick={() => onOpenTool(p.path, primaryTool)}
                  title={`Open in ${ideDisplayName(primaryTool)} (o)`}
                  className="h-full flex-1 flex items-center justify-center hover:bg-[var(--bg-hover)] transition-colors cursor-pointer"
                >
                  <ToolIcon toolId={primaryTool} className="h-4 w-4" />
                </button>
                <span className="w-px h-full bg-[var(--border-subtle)] shrink-0" />
                <DropdownMenu.Root>
                  <DropdownMenu.Trigger asChild>
                    <button
                      type="button"
                      title="Open in..."
                      className="h-full w-6 flex items-center justify-center hover:bg-[var(--bg-hover)] text-[var(--text-muted)] hover:text-[var(--text-primary)] transition-colors cursor-pointer shrink-0"
                    >
                      <ChevronDown className="h-3 w-3" />
                    </button>
                  </DropdownMenu.Trigger>
                  <DropdownMenu.Portal>
                    <DropdownMenu.Content
                      align="end"
                      sideOffset={4}
                      className="z-50 min-w-[200px] rounded-lg border border-[var(--border-strong)] bg-[var(--bg-surface)] p-1 shadow-xl text-xs"
                    >
                      <DropdownMenu.Item
                        onSelect={() => onOpenTool(p.path, "explorer")}
                        className="flex items-center justify-between gap-2 rounded px-2 py-1.5 hover:bg-[var(--bg-elevated)] cursor-pointer outline-none"
                      >
                        <span className="flex items-center gap-2">
                          <ToolIcon toolId="explorer" className="h-4 w-4" />
                          <span>File Explorer</span>
                        </span>
                      </DropdownMenu.Item>
                      <DropdownMenu.Item
                        onSelect={() => onOpenTool(p.path, "terminal")}
                        className="flex items-center justify-between gap-2 rounded px-2 py-1.5 hover:bg-[var(--bg-elevated)] cursor-pointer outline-none"
                      >
                        <span className="flex items-center gap-2">
                          <ToolIcon toolId="terminal" className="h-4 w-4" />
                          <span>Terminal</span>
                        </span>
                      </DropdownMenu.Item>
                      {p.unityVersion && (
                        <DropdownMenu.Item
                          onSelect={() => onOpenTool(p.path, "unity")}
                          className="flex items-center justify-between gap-2 rounded px-2 py-1.5 hover:bg-[var(--bg-elevated)] cursor-pointer outline-none"
                        >
                          <span className="flex items-center gap-2">
                            <ToolIcon toolId="unity" className="h-4 w-4" />
                            <span>Unity {p.unityVersion}</span>
                          </span>
                          {primaryTool === "unity" && (
                            <span className="text-[10px] text-sky-500 font-medium">Default</span>
                          )}
                        </DropdownMenu.Item>
                      )}
                      <DropdownMenu.Separator className="my-1 h-px bg-[var(--border-subtle)]" />
                      {availableEditors.map((ide) => (
                        <DropdownMenu.Item
                          key={ide.id}
                          onSelect={() => onOpenTool(p.path, ide.id)}
                          className="flex items-center justify-between gap-2 rounded px-2 py-1.5 hover:bg-[var(--bg-elevated)] cursor-pointer outline-none"
                        >
                          <span className="flex items-center gap-2">
                            <ToolIcon toolId={ide.id} className="h-4 w-4" />
                            <span>{ide.name}</span>
                          </span>
                          {primaryTool === ide.id && (
                            <CheckCircle2 className="h-3.5 w-3.5 text-sky-500 shrink-0" />
                          )}
                        </DropdownMenu.Item>
                      ))}
                    </DropdownMenu.Content>
                  </DropdownMenu.Portal>
                </DropdownMenu.Root>
              </div>

              {/* Slot 2: Remote link OR Publish to GitHub */}
              <div className="w-7 h-7 flex items-center justify-center shrink-0">
                {p.git?.webUrl ? (
                  <Button
                    variant="ghost"
                    size="icon"
                    onClick={() => onOpenURL(p.git.webUrl)}
                    title={`Open on ${p.git.host || "web"} (g)`}
                  >
                    <ExternalLink className="h-3.5 w-3.5" />
                  </Button>
                ) : (!p.git?.hasGit || !p.git?.hasRemote) ? (
                  <Button
                    variant="ghost"
                    size="icon"
                    onClick={() => onOpenPublish(p)}
                    title="Publish to GitHub (Wizard)"
                  >
                    <UploadCloud className="h-3.5 w-3.5 text-sky-500" />
                  </Button>
                ) : null}
              </div>

              {/* Slot 3: README */}
              <div className="w-7 h-7 flex items-center justify-center shrink-0">
                <Button
                  variant="ghost"
                  size="icon"
                  onClick={() => onOpenReadme(p)}
                  title={p.hasReadme ? "Edit / Regenerate README.md" : "Generate README.md"}
                >
                  <FileText className={cn("h-3.5 w-3.5", !p.hasReadme && "text-amber-500")} />
                </Button>
              </div>

              {/* Slot 4: Fetch remote */}
              <div className="w-7 h-7 flex items-center justify-center shrink-0">
                {p.git?.hasRemote ? (
                  <Button
                    variant="ghost"
                    size="icon"
                    onClick={() => onFetchRepo(p.path)}
                    title="Fetch remote (f)"
                  >
                    <RefreshCw className="h-3.5 w-3.5" />
                  </Button>
                ) : null}
              </div>

              {/* Slot 5: Details drawer */}
              <div className="w-7 h-7 flex items-center justify-center shrink-0">
                <Button
                  variant="ghost"
                  size="icon"
                  onClick={() => onOpenDrawer(p, "overview")}
                  title="Project details & options (Enter)"
                >
                  <MoreHorizontal className="h-3.5 w-3.5" />
                </Button>
              </div>
            </div>
          );
        },
      },
    ],
    [
      allVisibleChecked,
      availableEditors,
      categories,
      checkedPaths,
      config,
      maxBytes,
      onFetchRepo,
      onOpenDrawer,
      onOpenPublish,
      onOpenReadme,
      onOpenTool,
      onOpenURL,
      onSetCategory,
      onTogglePin,
    ]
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

  const groupedRows = useMemo(() => {
    if (groupBy === "none") return null;
    const map = new Map<string, { label: string; order: number; rows: typeof rows }>();
    for (const r of rows) {
      const p = r.original;
      let key = "other";
      let label = "Uncategorized";
      let order = 999;
      if (groupBy === "category") {
        if (p.category) {
          key = p.category;
          const catDef = findCategory(p.category, config);
          label = catDef?.label || p.category;
          order = categories.findIndex((c) => c.id === p.category);
          if (order < 0) order = 500;
        }
      } else if (groupBy === "semester") {
        if (p.category === "studies" && p.semester && p.semester > 0) {
          key = `sem-${p.semester}`;
          label = `${config?.universityLabel || "Studies"} Sem ${p.semester}`;
          order = p.semester;
        } else if (p.category === "studies") {
          key = "sem-0";
          label = `${config?.universityLabel || "Studies"} (No semester set)`;
          order = 50;
        } else if (p.category) {
          key = `cat-${p.category}`;
          label = findCategory(p.category, config)?.label || p.category;
          order = 100;
        } else {
          key = "none";
          label = "Uncategorized";
          order = 999;
        }
      }
      const bucket = map.get(key) || { label, order, rows: [] };
      bucket.rows.push(r);
      map.set(key, bucket);
    }
    return Array.from(map.values()).sort((a, b) => a.order - b.order);
  }, [rows, groupBy, config, categories]);

  const renderRow = (row: (typeof rows)[number]) => {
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
  };

  return (
    <div className="flex flex-col flex-1 min-h-0 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] overflow-hidden">
      {/* Bulk Action Bar */}
      {checkedList.length > 0 && (
        <div className="px-3.5 py-2 border-b border-sky-500/30 bg-sky-500/10 flex flex-wrap items-center justify-between gap-2 text-xs">
          <div className="flex items-center gap-2 font-medium text-sky-600 dark:text-sky-300">
            <span>{checkedList.length} selected</span>
          </div>
          <div className="flex flex-wrap items-center gap-1.5">
            <select
              defaultValue=""
              onChange={(e) => {
                const val = e.target.value;
                if (!val) return;
                if (val === "__clear__") onBulkSetCategory(checkedList, "", 0);
                else onBulkSetCategory(checkedList, val, 0);
                e.target.value = "";
              }}
              className="h-7 rounded border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 text-[11px]"
            >
              <option value="">Set category...</option>
              {categories.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.label}
                </option>
              ))}
              <option value="__clear__">Clear category</option>
            </select>
            <select
              defaultValue=""
              onChange={(e) => {
                const val = Number(e.target.value);
                if (!val) return;
                onBulkSetCategory(checkedList, "studies", val);
                e.target.value = "";
              }}
              className="h-7 rounded border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 text-[11px]"
            >
              <option value="">Set {config?.universityLabel || "Studies"} semester...</option>
              {SEMESTERS.map((s) => (
                <option key={s} value={s}>
                  Semestr {s}
                </option>
              ))}
            </select>
            <Button size="sm" variant="ghost" onClick={() => setCheckedPaths(new Set())}>
              Clear selection
            </Button>
          </div>
        </div>
      )}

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
                <td colSpan={6} className="py-12 text-center text-[var(--text-muted)]">
                  No projects match the active filter.
                </td>
              </tr>
            ) : groupedRows ? (
              groupedRows.map((g) => (
                <Fragment key={`grp-${g.label}`}>
                  <tr className="bg-[var(--bg-elevated)]/70">
                    <td colSpan={6} className="px-3.5 py-1.5 text-[11px] font-semibold text-[var(--text-secondary)]">
                      {g.label} <span className="text-[var(--text-muted)] font-normal ml-1">({g.rows.length})</span>
                    </td>
                  </tr>
                  {g.rows.map(renderRow)}
                </Fragment>
              ))
            ) : (
              rows.map(renderRow)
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
