import { useCallback, useEffect, useMemo, useState } from "react";
import {
  Archive,
  CheckCircle2,
  Cloud,
  Download,
  ExternalLink,
  FolderGit2,
  Lock,
  RefreshCw,
  Search,
  Trash2,
} from "lucide-react";
import { ListGitHubRepos } from "../../wailsjs/go/main/App";
import { types } from "../../wailsjs/go/models";
import { cn, DrawerTab, formatBytes, formatRelativeTime } from "../lib/utils";
import { Badge, Button, Input } from "./ui/primitives";

interface GitHubCloudViewProps {
  config: types.AppConfig | null;
  localProjects: types.Project[];
  onCloneRepo: (remoteURL: string, targetRootDir: string, folderName: string) => Promise<string>;
  onRemoveArchived: (remoteURL: string) => Promise<void>;
  onOpenURL: (url: string) => void;
  onOpenDrawer: (project: types.Project, tab?: DrawerTab) => void;
}

type GHFilter = "all" | "cloud_only" | "cloned" | "private" | "archived";

export function GitHubCloudView({
  config,
  localProjects,
  onCloneRepo,
  onRemoveArchived,
  onOpenURL,
  onOpenDrawer,
}: GitHubCloudViewProps) {
  const [repos, setRepos] = useState<types.GitHubRepo[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [search, setSearch] = useState("");
  const [filter, setFilter] = useState<GHFilter>("all");
  const [targetRoot, setTargetRoot] = useState(config?.rootDirs?.[0] || "C:\\dev");
  const [cloningKey, setCloningKey] = useState<string | null>(null);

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
  }, [loadRepos]);

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    return repos.filter((r) => {
      if (filter === "cloud_only" && r.clonedLocalPath) return false;
      if (filter === "cloned" && !r.clonedLocalPath) return false;
      if (filter === "private" && !r.isPrivate) return false;
      if (filter === "archived" && !r.isArchived) return false;
      if (!q) return true;
      return `${r.name} ${r.description} ${r.primaryLanguage}`.toLowerCase().includes(q);
    });
  }, [repos, filter, search]);

  const cloudOnlyCount = repos.filter((r) => !r.clonedLocalPath).length;
  const clonedCount = repos.filter((r) => Boolean(r.clonedLocalPath)).length;
  const archivedLocal = config?.archivedProjects || [];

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

  return (
    <div className="flex-1 min-h-0 overflow-y-auto space-y-4 pr-1">
      {/* Header controls */}
      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-4 py-3 flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <Cloud className="h-4 w-4 text-sky-500" />
          <div>
            <h2 className="text-sm font-semibold">
              GitHub Cloud ({config?.githubUsername || "rubikon02"})
            </h2>
            <p className="text-[11px] text-[var(--text-muted)]">
              {repos.length} repositories · {clonedCount} on disk · {cloudOnlyCount} cloud-only (1-click clone back)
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
          <Button size="sm" onClick={loadRepos} disabled={loading}>
            <RefreshCw className={cn("h-3.5 w-3.5", loading && "animate-spin")} />
            <span>Refresh</span>
          </Button>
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
          <div className="px-4 py-2.5 border-b border-amber-500/20 text-xs font-semibold flex items-center gap-2">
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
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="relative w-full md:w-72">
          <Search className="h-3.5 w-3.5 text-[var(--text-muted)] absolute left-2.5 top-1/2 -translate-y-1/2" />
          <Input
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Filter GitHub repositories..."
            className="pl-8"
          />
        </div>

        <div className="flex items-center gap-1">
          {(
            [
              { id: "all", label: "All", count: repos.length },
              { id: "cloud_only", label: "Cloud Only", count: cloudOnlyCount },
              { id: "cloned", label: "On Disk", count: clonedCount },
              { id: "private", label: "Private", count: repos.filter((r) => r.isPrivate).length },
              { id: "archived", label: "Archived", count: repos.filter((r) => r.isArchived).length },
            ] as const
          ).map((f) => (
            <button
              key={f.id}
              onClick={() => setFilter(f.id)}
              className={cn(
                "inline-flex items-center gap-1.5 rounded-md px-2.5 py-1 text-[11px] font-medium border cursor-pointer",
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

      {/* Repo list */}
      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] divide-y divide-[var(--border-subtle)]">
        {loading && repos.length === 0 ? (
          <div className="p-10 text-center text-xs text-[var(--text-muted)]">
            Loading GitHub repositories...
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
            return (
              <div
                key={r.fullName}
                className="px-4 py-3 flex items-center justify-between gap-4 text-xs hover:bg-[var(--bg-elevated)]/50"
              >
                <div className="min-w-0 flex-1 space-y-1">
                  <div className="flex items-center gap-2 flex-wrap">
                    <span className="font-semibold text-[13px]">{r.name}</span>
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
                  {r.description && (
                    <div className="text-[11px] text-[var(--text-secondary)] truncate">
                      {r.description}
                    </div>
                  )}
                  <div className="text-[10px] text-[var(--text-muted)] tabular-nums">
                    Pushed {formatRelativeTime(r.pushedAt)} · {formatBytes((r.diskUsageKb || 0) * 1024)} on GitHub
                    {r.clonedLocalPath ? ` · ${r.clonedLocalPath}` : ""}
                  </div>
                </div>

                <div className="flex items-center gap-1.5 shrink-0">
                  {localMatch ? (
                    <Button size="sm" onClick={() => onOpenDrawer(localMatch, "overview")}>
                      <FolderGit2 className="h-3.5 w-3.5" /> Open Local
                    </Button>
                  ) : (
                    <Button
                      size="sm"
                      variant="primary"
                      disabled={cloningKey === r.url}
                      onClick={() => handleClone(r.url, r.name)}
                    >
                      <Download className="h-3.5 w-3.5" />
                      {cloningKey === r.url ? "Cloning..." : "Clone"}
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
  );
}
