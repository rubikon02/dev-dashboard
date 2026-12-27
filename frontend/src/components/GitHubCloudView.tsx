import { useCallback, useEffect, useMemo, useState } from "react";
import * as DropdownMenu from "@radix-ui/react-dropdown-menu";
import {
  Archive,
  CheckCircle2,
  Cloud,
  Cpu,
  Download,
  Edit3,
  ExternalLink,
  FileText,
  FolderGit2,
  Lock,
  RefreshCw,
  Search,
  Sparkles,
  Tag,
  Trash2,
  X,
} from "lucide-react";
import { BulkUpdateGitHubRepos, ListGitHubRepos } from "../../wailsjs/go/main/App";
import { types } from "../../wailsjs/go/models";
import {
  CATEGORY_COLOR_CLASSES,
  findCategory,
  formatCategoryLabel,
  getCategories,
  normalizeRemoteKeyClient,
  SEMESTERS,
} from "../lib/categories";
import { cn, DrawerTab, formatBytes, formatRelativeTime } from "../lib/utils";
import { GitHubRepoEditorTarget } from "./GitHubRepoEditorModal";
import { ReadmeTarget } from "./ReadmeGeneratorModal";
import { Badge, Button, Checkbox, Input } from "./ui/primitives";

interface GitHubCloudViewProps {
  config: types.AppConfig | null;
  envStatus: types.EnvironmentStatus | null;
  localProjects: types.Project[];
  refreshToken: number;
  onCloneRepo: (remoteURL: string, targetRootDir: string, folderName: string) => Promise<string>;
  onRemoveArchived: (remoteURL: string) => Promise<void>;
  onOpenURL: (url: string) => void;
  onOpenDrawer: (project: types.Project, tab?: DrawerTab) => void;
  onEditRepo: (target: GitHubRepoEditorTarget) => void;
  onGenerateReadme: (target: ReadmeTarget) => void;
  onOpenAutoOrganize: () => void;
  onSaveOrganization: (projectPath: string, remoteKey: string, meta: types.ProjectMetadata) => Promise<void>;
  onBulkSetCategory: (projectPaths: string[], remoteKeys: string[], meta: types.ProjectMetadata) => Promise<void>;
  onNotify: (msg: string, tone?: "info" | "success" | "error") => void;
}

type GHFilter =
  | "all"
  | "needs_cleanup"
  | "no_desc"
  | "no_topics"
  | "no_readme"
  | "cloud_only"
  | "cloned"
  | "private"
  | "archived";

export function GitHubCloudView({
  config,
  envStatus,
  localProjects,
  refreshToken,
  onCloneRepo,
  onRemoveArchived,
  onOpenURL,
  onOpenDrawer,
  onEditRepo,
  onGenerateReadme,
  onOpenAutoOrganize,
  onSaveOrganization,
  onBulkSetCategory,
  onNotify,
}: GitHubCloudViewProps) {
  const [repos, setRepos] = useState<types.GitHubRepo[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [search, setSearch] = useState("");
  const [filter, setFilter] = useState<GHFilter>("all");
  const [catFilter, setCatFilter] = useState("all");
  const [targetRoot, setTargetRoot] = useState(config?.rootDirs?.[0] || "C:\\dev");
  const [cloningKey, setCloningKey] = useState<string | null>(null);
  const [checkedFullNames, setCheckedFullNames] = useState<Set<string>>(() => new Set());
  const [bulkBusy, setBulkBusy] = useState(false);

  const categories = getCategories(config);

  useEffect(() => {
    if (config?.rootDirs?.[0]) setTargetRoot(config.rootDirs[0]);
  }, [config?.rootDirs]);

  const loadRepos = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const list = await ListGitHubRepos();
      setRepos(Array.isArray(list) ? list : []);
    } catch (err) {
      setError(String(err));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadRepos();
  }, [loadRepos, refreshToken]);

  const counts = useMemo(() => {
    return {
      all: repos.length,
      needs_cleanup: repos.filter((r) => (r.healthScore || 0) < 100).length,
      no_desc: repos.filter((r) => !(r.description || "").trim()).length,
      no_topics: repos.filter((r) => (r.topics || []).length === 0).length,
      no_readme: repos.filter((r) => !r.hasReadme).length,
      cloud_only: repos.filter((r) => !r.clonedLocalPath).length,
      cloned: repos.filter((r) => Boolean(r.clonedLocalPath)).length,
      private: repos.filter((r) => r.isPrivate).length,
      archived: repos.filter((r) => r.isArchived).length,
      extra_tabs: repos.filter((r) => r.hasWiki || r.hasProjects).length,
    };
  }, [repos]);

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    return repos.filter((r) => {
      if (filter === "needs_cleanup" && (r.healthScore || 0) >= 100) return false;
      if (filter === "no_desc" && (r.description || "").trim()) return false;
      if (filter === "no_topics" && (r.topics || []).length > 0) return false;
      if (filter === "no_readme" && r.hasReadme) return false;
      if (filter === "cloud_only" && r.clonedLocalPath) return false;
      if (filter === "cloned" && !r.clonedLocalPath) return false;
      if (filter === "private" && !r.isPrivate) return false;
      if (filter === "archived" && !r.isArchived) return false;
      if (catFilter === "none" && r.category) return false;
      if (catFilter !== "all" && catFilter !== "none" && r.category !== catFilter) return false;
      if (!q) return true;
      return `${r.name} ${r.description} ${r.subject || ""} ${(r.topics || []).join(" ")} ${r.primaryLanguage}`
        .toLowerCase()
        .includes(q);
    });
  }, [repos, filter, catFilter, search]);

  const allVisibleChecked =
    filtered.length > 0 && filtered.every((r) => checkedFullNames.has(r.fullName));

  const toggleChecked = (fullName: string) => {
    setCheckedFullNames((prev) => {
      const next = new Set(prev);
      if (next.has(fullName)) next.delete(fullName);
      else next.add(fullName);
      return next;
    });
  };

  const handleBulkTabs = async (disableIssues: boolean) => {
    const targets = Array.from(checkedFullNames);
    if (targets.length === 0) return;
    setBulkBusy(true);
    try {
      const reqs = targets.map((fullName) =>
        types.GitHubRepoUpdate.createFrom({
          fullName,
          topics: [],
          updateTopics: false,
          hasWiki: false,
          hasProjects: false,
          hasIssues: disableIssues ? false : undefined,
        })
      );
      const res = await BulkUpdateGitHubRepos(reqs);
      onNotify(
        res.failed > 0
          ? `Updated ${res.succeeded} repo(s), ${res.failed} failed`
          : `Cleaned tabs on ${res.succeeded} repo(s)`,
        res.failed > 0 ? "error" : "success"
      );
      setCheckedFullNames(new Set());
      await loadRepos();
    } catch (err) {
      onNotify(String(err), "error");
    } finally {
      setBulkBusy(false);
    }
  };

  const handleBulkArchive = async (archive: boolean) => {
    const targets = Array.from(checkedFullNames);
    if (targets.length === 0) return;
    setBulkBusy(true);
    try {
      const reqs = targets.map((fullName) =>
        types.GitHubRepoUpdate.createFrom({
          fullName,
          topics: [],
          updateTopics: false,
          isArchived: archive,
        })
      );
      const res = await BulkUpdateGitHubRepos(reqs);
      onNotify(
        `${archive ? "Archived" : "Unarchived"} ${res.succeeded} repo(s)`,
        res.failed > 0 ? "error" : "success"
      );
      setCheckedFullNames(new Set());
      await loadRepos();
    } catch (err) {
      onNotify(String(err), "error");
    } finally {
      setBulkBusy(false);
    }
  };

  const handleClone = async (url: string, folderName: string) => {
    setCloningKey(url);
    setError("");
    try {
      await onCloneRepo(url, targetRoot, folderName);
      await loadRepos();
    } catch (err) {
      setError(String(err));
    } finally {
      setCloningKey(null);
    }
  };

  const handleQuickCategory = async (r: types.GitHubRepo, category: string, semester?: number) => {
    const meta = types.ProjectMetadata.createFrom({
      category,
      semester: category === "studies" ? (semester !== undefined ? semester : r.semester || 0) : 0,
      subject: category === "studies" ? r.subject || "" : "",
      sidebarCleaned: Boolean(r.sidebarCleaned),
    });
    await onSaveOrganization(r.clonedLocalPath || "", normalizeRemoteKeyClient(r.fullName), meta);
    setRepos((prev) =>
      prev.map((item) =>
        item.fullName === r.fullName
          ? { ...item, category: meta.category, semester: meta.semester, subject: meta.subject }
          : item
      )
    );
  };

  const handleToggleSidebarCleaned = async (r: types.GitHubRepo) => {
    const nextCleaned = !r.sidebarCleaned;
    const meta = types.ProjectMetadata.createFrom({
      category: r.category || "",
      semester: r.semester || 0,
      subject: r.subject || "",
      sidebarCleaned: nextCleaned,
    });
    await onSaveOrganization(r.clonedLocalPath || "", normalizeRemoteKeyClient(r.fullName), meta);
    setRepos((prev) =>
      prev.map((item) =>
        item.fullName === r.fullName ? { ...item, sidebarCleaned: nextCleaned } : item
      )
    );
  };

  const archivedLocal = config?.archivedProjects || [];

  return (
    <div className="flex-1 min-h-0 overflow-y-auto space-y-3 pr-1">
      {/* Header + Health Strip */}
      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-4 py-3 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2.5">
            <Cloud className="h-4 w-4 text-sky-500" />
            <div>
              <div className="flex items-center gap-2 flex-wrap">
                <h2 className="text-sm font-semibold">
                  GitHub Organizer{config?.githubUsername || envStatus?.githubUser ? ` (${config?.githubUsername || envStatus?.githubUser})` : ""}
                </h2>
                {envStatus && (
                  <Badge tone={envStatus.githubReady ? "emerald" : "amber"}>
                    gh: {envStatus.githubReady ? envStatus.githubUser || "ready" : "not ready"}
                  </Badge>
                )}
                {envStatus?.activeAiCli && (
                  <Badge tone="violet">
                    <Cpu className="h-2.5 w-2.5" /> AI: {envStatus.activeAiCli}
                  </Badge>
                )}
              </div>
              <p className="text-[11px] text-[var(--text-muted)]">
                {counts.all} repositories · {counts.cloned} on disk · {counts.cloud_only} cloud-only
              </p>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {(config?.rootDirs?.length || 0) > 1 && (
              <select
                value={targetRoot}
                onChange={(e) => setTargetRoot(e.target.value)}
                className="h-8 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-2 text-xs"
              >
                {config!.rootDirs.map((r) => (
                  <option key={r} value={r}>
                    Clone into: {r}
                  </option>
                ))}
              </select>
            )}
            <Button size="sm" variant="outline" onClick={onOpenAutoOrganize}>
              <Sparkles className="h-3.5 w-3.5 text-sky-500" /> Auto-Organize
            </Button>
            <Button size="sm" onClick={loadRepos} disabled={loading}>
              <RefreshCw className={cn("h-3.5 w-3.5", loading && "animate-spin")} />
              <span>Refresh</span>
            </Button>
          </div>
        </div>

        <div className="grid grid-cols-2 sm:grid-cols-4 gap-2 text-xs">
          <button
            onClick={() => setFilter(filter === "no_desc" ? "all" : "no_desc")}
            className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-3 py-1.5 text-left hover:border-amber-500/40 cursor-pointer"
          >
            <div className="text-[10px] text-[var(--text-muted)]">Missing About</div>
            <div className={cn("font-semibold tabular-nums", counts.no_desc > 0 ? "text-amber-500" : "text-emerald-500")}>
              {counts.no_desc} / {counts.all}
            </div>
          </button>
          <button
            onClick={() => setFilter(filter === "no_topics" ? "all" : "no_topics")}
            className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-3 py-1.5 text-left hover:border-amber-500/40 cursor-pointer"
          >
            <div className="text-[10px] text-[var(--text-muted)]">Missing Topics</div>
            <div className={cn("font-semibold tabular-nums", counts.no_topics > 0 ? "text-amber-500" : "text-emerald-500")}>
              {counts.no_topics} / {counts.all}
            </div>
          </button>
          <button
            onClick={() => setFilter(filter === "no_readme" ? "all" : "no_readme")}
            className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-3 py-1.5 text-left hover:border-amber-500/40 cursor-pointer"
          >
            <div className="text-[10px] text-[var(--text-muted)]">Missing README</div>
            <div className={cn("font-semibold tabular-nums", counts.no_readme > 0 ? "text-rose-500" : "text-emerald-500")}>
              {counts.no_readme} / {counts.all}
            </div>
          </button>
          <button
            onClick={() => setFilter(filter === "needs_cleanup" ? "all" : "needs_cleanup")}
            className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-3 py-1.5 text-left hover:border-sky-500/40 cursor-pointer"
          >
            <div className="text-[10px] text-[var(--text-muted)]">Wiki / Projects On</div>
            <div className={cn("font-semibold tabular-nums", counts.extra_tabs > 0 ? "text-sky-500" : "text-emerald-500")}>
              {counts.extra_tabs} / {counts.all}
            </div>
          </button>
        </div>
      </div>

      {error && (
        <div className="rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-400">
          {error}
        </div>
      )}

      {/* Deleted / Archived locally with remote */}
      {archivedLocal.length > 0 && (
        <div className="rounded-xl border border-amber-500/30 bg-amber-500/5 overflow-hidden">
          <div className="px-4 py-2 border-b border-amber-500/20 text-xs font-semibold flex items-center gap-2">
            <Archive className="h-3.5 w-3.5 text-amber-500" />
            <span>Recently Deleted Local Copies (1-Click Clone Back)</span>
          </div>
          <div className="divide-y divide-amber-500/15">
            {archivedLocal.map((ap) => {
              const alreadyLocal = localProjects.some(
                (p) => p.git?.remoteUrl?.toLowerCase() === ap.remoteUrl?.toLowerCase()
              );
              const rUrl = ap.remoteUrl;
              return (
                <div
                  key={rUrl}
                  className="px-4 py-2 flex items-center justify-between gap-3 text-xs"
                >
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <span className="font-semibold">{ap.name}</span>
                      <span className="text-[11px] text-[var(--text-muted)]">
                        freed {formatBytes(ap.lastSizeBytes)} · {formatRelativeTime(ap.deletedAt)}
                      </span>
                    </div>
                    <div className="text-[10px] font-mono text-[var(--text-muted)] truncate">
                      {rUrl}
                    </div>
                  </div>
                  <div className="flex items-center gap-1.5 shrink-0">
                    {!alreadyLocal && (
                      <Button
                        size="sm"
                        variant="primary"
                        disabled={cloningKey === rUrl}
                        onClick={() => handleClone(rUrl, ap.name)}
                      >
                        <Download className="h-3 w-3" />
                        {cloningKey === rUrl ? "Cloning..." : "Clone Back"}
                      </Button>
                    )}
                    {ap.webUrl && (
                      <Button size="icon" variant="ghost" onClick={() => onOpenURL(ap.webUrl)}>
                        <ExternalLink className="h-3.5 w-3.5" />
                      </Button>
                    )}
                    <Button
                      size="icon"
                      variant="ghost"
                      onClick={() => onRemoveArchived(rUrl)}
                      title="Dismiss"
                    >
                      <Trash2 className="h-3.5 w-3.5 text-[var(--text-muted)]" />
                    </Button>
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      )}

      {/* Search + filter pills */}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <div className="relative w-64">
            <Search className="h-3.5 w-3.5 text-[var(--text-muted)] absolute left-2.5 top-1/2 -translate-y-1/2" />
            <Input
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Filter repos, topics, subject..."
              className="pl-8"
            />
          </div>
          <select
            value={catFilter}
            onChange={(e) => setCatFilter(e.target.value)}
            className="h-8 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 text-xs"
          >
            <option value="all">All categories</option>
            {categories.map((c) => (
              <option key={c.id} value={c.id}>
                {c.label}
              </option>
            ))}
            <option value="none">Uncategorized</option>
          </select>
        </div>

        <div className="flex items-center gap-1 overflow-x-auto pb-0.5">
          {(
            [
              { id: "all", label: "All", count: counts.all },
              { id: "needs_cleanup", label: "Needs Cleanup", count: counts.needs_cleanup },
              { id: "no_desc", label: "No About", count: counts.no_desc },
              { id: "no_topics", label: "No Topics", count: counts.no_topics },
              { id: "no_readme", label: "No README", count: counts.no_readme },
              { id: "cloud_only", label: "Cloud Only", count: counts.cloud_only },
              { id: "cloned", label: "On Disk", count: counts.cloned },
              { id: "private", label: "Private", count: counts.private },
              { id: "archived", label: "Archived", count: counts.archived },
            ] as const
          ).map((f) => (
            <button
              key={f.id}
              onClick={() => setFilter(f.id)}
              className={cn(
                "inline-flex items-center gap-1 rounded-md px-2 py-1 text-[11px] font-medium border cursor-pointer whitespace-nowrap",
                filter === f.id
                  ? "bg-sky-600/15 text-sky-500 border-sky-500/40"
                  : "bg-[var(--bg-surface)] text-[var(--text-secondary)] border-[var(--border-subtle)]"
              )}
            >
              <span>{f.label}</span>
              <span className="tabular-nums opacity-70">{f.count}</span>
            </button>
          ))}
        </div>
      </div>

      {/* Bulk Action Bar */}
      {checkedFullNames.size > 0 && (
        <div className="rounded-xl border border-sky-500/35 bg-sky-500/10 px-4 py-2 flex flex-wrap items-center justify-between gap-2 text-xs">
          <span className="font-medium text-sky-600 dark:text-sky-300">
            {checkedFullNames.size} repository(ies) selected
          </span>
          <div className="flex flex-wrap items-center gap-1.5">
            <Button size="sm" disabled={bulkBusy} onClick={() => handleBulkTabs(true)}>
              Disable Wiki + Projects + Issues
            </Button>
            <Button size="sm" disabled={bulkBusy} onClick={() => handleBulkTabs(false)}>
              Disable Wiki + Projects
            </Button>
            <select
              defaultValue=""
              disabled={bulkBusy}
              onChange={(e) => {
                const val = e.target.value;
                if (!val) return;
                const keys = Array.from(checkedFullNames).map((fn) => normalizeRemoteKeyClient(fn));
                onBulkSetCategory(
                  [],
                  keys,
                  types.ProjectMetadata.createFrom({
                    category: val === "__clear__" ? "" : val,
                    semester: 0,
                    subject: "",
                  })
                ).then(() => loadRepos());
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
            <Button size="sm" variant="outline" disabled={bulkBusy} onClick={() => handleBulkArchive(true)}>
              Archive
            </Button>
            <Button size="sm" variant="ghost" onClick={() => setCheckedFullNames(new Set())}>
              Clear
            </Button>
          </div>
        </div>
      )}

      {/* Repo list */}
      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] overflow-hidden">
        <div className="px-4 py-2 border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)]/60 flex items-center gap-3 text-[11px] text-[var(--text-muted)]">
          <Checkbox
            checked={allVisibleChecked}
            onCheckedChange={(v) => {
              if (v) setCheckedFullNames(new Set(filtered.map((r) => r.fullName)));
              else setCheckedFullNames(new Set());
            }}
          />
          <span>Showing {filtered.length} repositories</span>
        </div>

        <div className="divide-y divide-[var(--border-subtle)]">
          {loading && repos.length === 0 ? (
            <div className="p-10 text-center text-xs text-[var(--text-muted)]">
              Loading GitHub repositories via GraphQL...
            </div>
          ) : filtered.length === 0 ? (
            <div className="p-10 text-center text-xs text-[var(--text-muted)]">
              No repositories match this filter.
            </div>
          ) : (
            filtered.map((r) => {
              const localMatch = r.clonedLocalPath
                ? localProjects.find((p) => p.path.toLowerCase() === r.clonedLocalPath?.toLowerCase())
                : undefined;
              const catDef = findCategory(r.category, config);
              const catCls = catDef
                ? CATEGORY_COLOR_CLASSES[catDef.color] || CATEGORY_COLOR_CLASSES.neutral
                : "border-dashed border-[var(--border-strong)] text-[var(--text-muted)] hover:border-sky-500 hover:text-sky-500";
              const healthTone =
                r.healthScore >= 100 ? "emerald" : r.healthScore >= 50 ? "amber" : "rose";

              return (
                <div
                  key={r.fullName}
                  className="px-4 py-3 flex items-start gap-3 text-xs hover:bg-[var(--bg-elevated)]/45"
                >
                  <Checkbox
                    className="mt-1"
                    checked={checkedFullNames.has(r.fullName)}
                    onCheckedChange={() => toggleChecked(r.fullName)}
                  />

                  <div className="min-w-0 flex-1 space-y-1">
                    <div className="flex items-center gap-1.5 flex-wrap">
                      <span className="font-semibold text-[13px]">{r.name}</span>

                      {/* Clickable Category */}
                      <DropdownMenu.Root>
                        <DropdownMenu.Trigger asChild>
                          <button
                            type="button"
                            className={cn(
                              "inline-flex items-center gap-1 rounded border px-1.5 py-0.2 text-[10px] font-medium cursor-pointer",
                              catCls
                            )}
                          >
                            <Tag className="h-2.5 w-2.5 opacity-70" />
                            {formatCategoryLabel(r.category, r.semester, config)}
                          </button>
                        </DropdownMenu.Trigger>
                        <DropdownMenu.Portal>
                          <DropdownMenu.Content
                            align="start"
                            sideOffset={4}
                            className="z-50 min-w-[190px] rounded-lg border border-[var(--border-strong)] bg-[var(--bg-surface)] p-1 shadow-xl text-xs"
                          >
                            {categories.map((c) => (
                              <DropdownMenu.Item
                                key={c.id}
                                onSelect={() => handleQuickCategory(r, c.id)}
                                className="flex items-center justify-between rounded px-2 py-1.5 hover:bg-[var(--bg-elevated)] cursor-pointer outline-none"
                              >
                                <span>{c.label}</span>
                                {r.category === c.id && <CheckCircle2 className="h-3 w-3 text-emerald-500" />}
                              </DropdownMenu.Item>
                            ))}
                            <DropdownMenu.Separator className="my-1 h-px bg-[var(--border-subtle)]" />
                            <div className="px-2 py-1">
                              <div className="text-[10px] text-[var(--text-muted)] mb-1">
                                {config?.universityLabel || "Studies"} Semester
                              </div>
                              <div className="grid grid-cols-5 gap-1">
                                {SEMESTERS.map((s) => (
                                  <button
                                    key={s}
                                    type="button"
                                    onClick={() => handleQuickCategory(r, "studies", s)}
                                    className={cn(
                                      "rounded border py-0.5 text-[10px] cursor-pointer",
                                      r.category === "studies" && r.semester === s
                                        ? "border-sky-500 bg-sky-500/20 text-sky-400"
                                        : "border-[var(--border-subtle)] hover:border-sky-500"
                                    )}
                                  >
                                    S{s}
                                  </button>
                                ))}
                              </div>
                            </div>
                            {r.category && (
                              <>
                                <DropdownMenu.Separator className="my-1 h-px bg-[var(--border-subtle)]" />
                                <DropdownMenu.Item
                                  onSelect={() => handleQuickCategory(r, "", 0)}
                                  className="flex items-center gap-1.5 rounded px-2 py-1 text-[var(--text-muted)] hover:bg-[var(--bg-elevated)] cursor-pointer outline-none"
                                >
                                  <X className="h-3 w-3" /> Clear
                                </DropdownMenu.Item>
                              </>
                            )}
                          </DropdownMenu.Content>
                        </DropdownMenu.Portal>
                      </DropdownMenu.Root>

                      <Badge tone={healthTone} className="tabular-nums text-[10px]">
                        {r.healthScore}%
                      </Badge>
                      {r.isPrivate && (
                        <Badge tone="amber">
                          <Lock className="h-2.5 w-2.5" /> Private
                        </Badge>
                      )}
                      {r.isArchived && <Badge tone="neutral">Archived</Badge>}
                      {r.primaryLanguage && <Badge tone="sky">{r.primaryLanguage}</Badge>}
                      {localMatch && (
                        <Badge tone="emerald">
                          <CheckCircle2 className="h-2.5 w-2.5" /> On Disk
                        </Badge>
                      )}
                    </div>

                    {r.description ? (
                      <div className="text-[11px] text-[var(--text-secondary)] truncate">
                        {r.description}
                      </div>
                    ) : (
                      <div className="text-[11px] text-amber-500/80 italic">
                        No About description
                      </div>
                    )}

                    {/* Topics & Missing micro-badges */}
                    <div className="flex items-center gap-1.5 flex-wrap pt-0.5">
                      {(r.topics || []).map((t) => (
                        <span
                          key={t}
                          className="rounded border border-sky-500/25 bg-sky-500/10 px-1.5 py-0.2 text-[10px] text-sky-600 dark:text-sky-300"
                        >
                          {t}
                        </span>
                      ))}
                      {(r.missingItems || []).includes("topics") && (
                        <span className="rounded border border-dashed border-amber-500/35 px-1.5 py-0.2 text-[10px] text-amber-500">
                          no topics
                        </span>
                      )}
                      {(r.missingItems || []).includes("readme") && (
                        <span className="rounded border border-dashed border-rose-500/35 px-1.5 py-0.2 text-[10px] text-rose-500">
                          no README
                        </span>
                      )}
                      {(r.hasWiki || r.hasProjects) && (
                        <span className="rounded border border-dashed border-[var(--border-strong)] px-1.5 py-0.2 text-[10px] text-[var(--text-muted)]">
                          {[r.hasWiki && "wiki", r.hasProjects && "projects"].filter(Boolean).join("+")} on
                        </span>
                      )}
                      <button
                        type="button"
                        onClick={() => handleToggleSidebarCleaned(r)}
                        className={cn(
                          "rounded border px-1.5 py-0.2 text-[10px] cursor-pointer",
                          r.sidebarCleaned
                            ? "border-emerald-500/30 bg-emerald-500/10 text-emerald-500"
                            : "border-[var(--border-subtle)] text-[var(--text-muted)] hover:border-emerald-500/40"
                        )}
                        title="Toggle manual checkmark for GitHub sidebar (Releases/Packages/Environments)"
                      >
                        {r.sidebarCleaned ? "✓ Sidebar OK" : "Sidebar?"}
                      </button>
                    </div>

                    <div className="text-[10px] text-[var(--text-muted)] tabular-nums">
                      Pushed {formatRelativeTime(r.pushedAt)} · {formatBytes((r.diskUsageKb || 0) * 1024)} on GitHub
                      {r.clonedLocalPath ? ` · ${r.clonedLocalPath}` : ""}
                    </div>
                  </div>

                  <div className="flex items-center gap-1.5 shrink-0">
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={() =>
                        onEditRepo({
                          fullName: r.fullName,
                          name: r.name,
                          url: r.url,
                          localPath: r.clonedLocalPath || "",
                          description: r.description || "",
                          homepageUrl: r.homepageUrl || "",
                          topics: r.topics || [],
                          hasIssues: r.hasIssues,
                          hasProjects: r.hasProjects,
                          hasWiki: r.hasWiki,
                          hasDiscussions: r.hasDiscussions,
                          isPrivate: r.isPrivate,
                          isArchived: r.isArchived,
                          primaryLanguage: r.primaryLanguage,
                          stacks: localMatch?.stacks || [],
                          category: r.category,
                          semester: r.semester,
                          subject: r.subject,
                          sidebarCleaned: r.sidebarCleaned,
                        })
                      }
                      title="Edit GitHub About, Topics, Tabs & Category"
                    >
                      <Edit3 className="h-3 w-3" /> Edit
                    </Button>
                    <Button
                      size="sm"
                      variant={r.hasReadme ? "ghost" : "outline"}
                      onClick={() =>
                        onGenerateReadme({
                          name: r.name,
                          localPath: r.clonedLocalPath || "",
                          githubFullName: r.fullName,
                          hasRemote: true,
                          hasReadme: r.hasReadme,
                          category: r.category,
                          semester: r.semester,
                          subject: r.subject,
                          description: r.description,
                        })
                      }
                      title={r.hasReadme ? "Edit / Regenerate README.md" : "Generate README.md"}
                    >
                      <FileText className={cn("h-3 w-3", !r.hasReadme && "text-amber-500")} /> README
                    </Button>
                    {localMatch ? (
                      <Button size="sm" onClick={() => onOpenDrawer(localMatch, "overview")}>
                        <FolderGit2 className="h-3.5 w-3.5" /> Local
                      </Button>
                    ) : (
                      <Button
                        size="sm"
                        variant="primary"
                        disabled={cloningKey === r.url}
                        onClick={() => handleClone(r.url, r.name)}
                      >
                        <Download className="h-3.5 w-3.5" />
                        {cloningKey === r.url ? "..." : "Clone"}
                      </Button>
                    )}
                    <Button size="icon" variant="ghost" onClick={() => onOpenURL(r.url)} title="Open on GitHub">
                      <ExternalLink className="h-3.5 w-3.5" />
                    </Button>
                  </div>
                </div>
              );
            })
          )}
        </div>
      </div>
    </div>
  );
}
