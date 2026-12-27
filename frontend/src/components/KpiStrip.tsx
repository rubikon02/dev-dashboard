import { AlertTriangle, CheckCircle2, Clock, GitPullRequest, HardDrive, Sparkles } from "lucide-react";
import { types } from "../../wailsjs/go/models";
import { AppView, cn, daysSince, FilterPreset, formatBytes, formatNumber } from "../lib/utils";

interface KpiStripProps {
  snapshot: types.DashboardSnapshot | null;
  activeView: AppView;
  activeFilter: FilterPreset;
  onSelectFilter: (f: FilterPreset) => void;
  onOpenView: (v: AppView) => void;
}

export function KpiStrip({ snapshot, activeView, activeFilter, onSelectFilter, onOpenView }: KpiStripProps) {
  const projects = snapshot?.projects || [];
  const visible = projects.filter((p) => !p.isHidden);

  const backedUpCount = visible.filter((p) => p.git?.backupStatus === "backed_up").length;
  const needsPushCount = visible.filter((p) => p.git?.backupStatus === "needs_push").length;
  const localOnlyCount = visible.filter((p) => p.git?.backupStatus === "local_only").length;
  const noGitCount = visible.filter((p) => !p.git?.hasGit).length;

  const remoteUpdatesCount = visible.filter(
    (p) =>
      p.git?.activityState === "remote_newer" ||
      p.git?.activityState === "behind" ||
      p.git?.activityState === "diverged"
  ).length;

  const staleHeavyCount = visible.filter((p) => {
    const days = daysSince(p.lastModified);
    return days !== null && days >= 90 && p.totalBytes >= 500 * 1024 * 1024;
  }).length;

  const cards = [
    {
      id: "footprint",
      title: "Workspace Footprint",
      value: formatBytes(snapshot?.totalBytes || 0),
      sub: `${visible.length} projects · ${formatNumber(snapshot?.totalFiles || 0)} files`,
      icon: <HardDrive className="h-4 w-4 text-sky-500" />,
      active: activeView === "projects" && activeFilter === "all",
      onClick: () => onSelectFilter("all"),
    },
    {
      id: "reclaim",
      title: "Reclaimable Artifacts",
      value: formatBytes(snapshot?.reclaimableBytes || 0),
      sub: "node_modules, Unity Library, .venv...",
      icon: <Sparkles className="h-4 w-4 text-amber-500" />,
      active: activeView === "optimizer",
      onClick: () => onOpenView("optimizer"),
    },
    {
      id: "backup",
      title: "Backup Health",
      value: `${backedUpCount} safe · ${needsPushCount} dirty`,
      sub: `${localOnlyCount} local-only · ${noGitCount} no git`,
      icon:
        needsPushCount > 0 ? (
          <AlertTriangle className="h-4 w-4 text-amber-500" />
        ) : (
          <CheckCircle2 className="h-4 w-4 text-emerald-500" />
        ),
      active: activeView === "projects" && activeFilter === "needs_push",
      onClick: () => onSelectFilter(activeFilter === "needs_push" && activeView === "projects" ? "all" : "needs_push"),
    },
    {
      id: "remote",
      title: "Remote Activity",
      value: `${remoteUpdatesCount} updated`,
      sub: "Repos with newer commits on origin",
      icon: <GitPullRequest className="h-4 w-4 text-violet-500" />,
      active: activeView === "projects" && activeFilter === "remote_updates",
      onClick: () => onSelectFilter(activeFilter === "remote_updates" && activeView === "projects" ? "all" : "remote_updates"),
    },
    {
      id: "stale",
      title: "Stale & Heavy",
      value: `${staleHeavyCount} projects`,
      sub: ">90 days untouched & ≥500 MB",
      icon: <Clock className="h-4 w-4 text-rose-500" />,
      active: activeView === "projects" && activeFilter === "stale",
      onClick: () => onSelectFilter(activeFilter === "stale" && activeView === "projects" ? "all" : "stale"),
    },
  ];

  return (
    <div className="grid grid-cols-2 lg:grid-cols-5 gap-2.5">
      {cards.map((c) => (
        <button
          key={c.id}
          onClick={c.onClick}
          className={cn(
            "text-left rounded-xl border px-3.5 py-2.5 transition-all cursor-pointer bg-[var(--bg-surface)] hover:border-[var(--border-strong)]",
            c.active
              ? "border-sky-500/60 ring-1 ring-sky-500/30"
              : "border-[var(--border-subtle)]"
          )}
        >
          <div className="flex items-center justify-between gap-2">
            <span className="text-[11px] font-medium text-[var(--text-muted)]">{c.title}</span>
            {c.icon}
          </div>
          <div className="mt-1 text-base font-semibold tracking-tight tabular-nums text-[var(--text-primary)] truncate">
            {c.value}
          </div>
          <div className="mt-0.5 text-[11px] text-[var(--text-secondary)] truncate">{c.sub}</div>
        </button>
      ))}
    </div>
  );
}
