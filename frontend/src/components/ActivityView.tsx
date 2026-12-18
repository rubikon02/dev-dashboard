import { useCallback, useEffect, useMemo, useState } from "react";
import {
  Activity,
  Calendar,
  Cloud,
  Flame,
  FolderGit2,
  FolderOpen,
  GitCommitHorizontal,
  RefreshCw,
  X,
} from "lucide-react";
import { GetActivityCommitsForDate, GetActivityReport } from "../../wailsjs/go/main/App";
import { types } from "../../wailsjs/go/models";
import { cn, DrawerTab, formatBytes, formatNumber, formatRelativeTime } from "../lib/utils";
import { Badge, Button, Switch } from "./ui/primitives";

interface ActivityViewProps {
  projects: types.Project[];
  onOpenDrawer: (project: types.Project, tab?: DrawerTab) => void;
}

const WEEKDAYS = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];
const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

function cellColorClass(count: number, maxCount: number): string {
  if (count <= 0) return "bg-zinc-200 dark:bg-zinc-800/80";
  const ratio = count / Math.max(4, maxCount);
  if (ratio <= 0.25) return "bg-emerald-300 dark:bg-emerald-900/90";
  if (ratio <= 0.5) return "bg-emerald-400 dark:bg-emerald-700";
  if (ratio <= 0.75) return "bg-emerald-500 dark:bg-emerald-500";
  return "bg-emerald-600 dark:bg-emerald-400";
}

export function ActivityView({ projects, onOpenDrawer }: ActivityViewProps) {
  const [days, setDays] = useState<30 | 90 | 365>(365);
  const [onlyMine, setOnlyMine] = useState(true);
  const [includeCloud, setIncludeCloud] = useState(true);
  const [report, setReport] = useState<types.ActivityReport | null>(null);
  const [loading, setLoading] = useState(true);
  const [hoveredDay, setHoveredDay] = useState<types.ActivityDay | null>(null);
  const [selectedDate, setSelectedDate] = useState<string | null>(null);
  const [selectedDayCommits, setSelectedDayCommits] = useState<types.RecentCommitEntry[]>([]);

  const loadReport = useCallback(async () => {
    setLoading(true);
    try {
      const res = await GetActivityReport(days, onlyMine, includeCloud);
      setReport(res);
      setSelectedDate(null);
      setSelectedDayCommits([]);
    } finally {
      setLoading(false);
    }
  }, [days, onlyMine, includeCloud]);

  useEffect(() => {
    loadReport();
  }, [loadReport]);

  const handleSelectDay = async (date: string) => {
    if (selectedDate === date) {
      setSelectedDate(null);
      setSelectedDayCommits([]);
      return;
    }
    setSelectedDate(date);
    try {
      const list = await GetActivityCommitsForDate(date);
      setSelectedDayCommits(Array.isArray(list) ? list : []);
    } catch {
      setSelectedDayCommits([]);
    }
  };

  const { weeks, monthLabels, maxDayCount } = useMemo(() => {
    const daily = report?.daily || [];
    if (daily.length === 0) {
      return { weeks: [] as (types.ActivityDay | null)[][], monthLabels: [] as string[], maxDayCount: 0 };
    }

    let maxC = 0;
    for (const d of daily) {
      if (d.count > maxC) maxC = d.count;
    }

    const firstDate = new Date(daily[0].date + "T00:00:00");
    const firstWd = (firstDate.getDay() + 6) % 7;

    const padded: (types.ActivityDay | null)[] = Array(firstWd).fill(null).concat(daily);
    const cols: (types.ActivityDay | null)[][] = [];
    for (let i = 0; i < padded.length; i += 7) {
      const slice = padded.slice(i, i + 7);
      while (slice.length < 7) slice.push(null);
      cols.push(slice);
    }

    const labels: string[] = [];
    let lastMonth = -1;
    for (const col of cols) {
      const firstReal = col.find((c) => c !== null);
      if (!firstReal) {
        labels.push("");
        continue;
      }
      const dt = new Date(firstReal.date + "T00:00:00");
      const m = dt.getMonth();
      if (m !== lastMonth) {
        labels.push(MONTHS[m]);
        lastMonth = m;
      } else {
        labels.push("");
      }
    }

    return { weeks: cols, monthLabels: labels, maxDayCount: maxC };
  }, [report]);

  const nonGitRecent = useMemo(
    () =>
      [...projects]
        .filter((p) => !p.git?.hasGit && !p.isHidden && !p.suggestedTool)
        .sort((a, b) => new Date(b.lastModified || 0).getTime() - new Date(a.lastModified || 0).getTime())
        .slice(0, 10),
    [projects]
  );

  const displayedCommits = selectedDate ? selectedDayCommits : report?.recentCommits || [];

  const openProjectByPath = (projPath: string, tab: DrawerTab = "git") => {
    const found = projects.find((p) => p.path.toLowerCase() === projPath.toLowerCase());
    if (found) onOpenDrawer(found, tab);
  };

  const weekdayMax = Math.max(1, ...(report?.weekdayCounts || [1]));
  const hourMax = Math.max(1, ...(report?.hourCounts || [1]));
  const topProject = report?.topProjects?.[0];
  const selectedDayMeta = selectedDate
    ? report?.daily?.find((d) => d.date === selectedDate)
    : undefined;

  return (
    <div
      className="flex-1 min-h-0 overflow-y-auto space-y-4 pr-1"
      onClick={(e) => {
        if (!selectedDate) return;
        const target = e.target as HTMLElement;
        if (target.closest("[data-keep-day-filter]")) return;
        setSelectedDate(null);
        setSelectedDayCommits([]);
      }}
    >
      {/* Controls bar */}
      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-4 py-3 flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <Activity className="h-4 w-4 text-emerald-500" />
          <div>
            <div className="flex items-center gap-2">
              <h2 className="text-sm font-semibold">Activity & Contribution Pulse</h2>
              {report?.cloudMerged && (
                <Badge tone="sky">
                  <Cloud className="h-3 w-3" /> GitHub Cloud Merged
                </Badge>
              )}
            </div>
            <p className="text-[11px] text-[var(--text-muted)]">
              {onlyMine
                ? `Filtered to your commits (${report?.userIdentity || "detecting..."})`
                : "Showing all contributors across local repositories"}
            </p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-3">
          <div className="flex items-center gap-1 rounded-lg bg-[var(--bg-elevated)] p-0.5 border border-[var(--border-subtle)] text-xs">
            {([
              { val: 30, label: "30d" },
              { val: 90, label: "90d" },
              { val: 365, label: "1 year" },
            ] as const).map((opt) => (
              <button
                key={opt.val}
                onClick={() => setDays(opt.val)}
                className={cn(
                  "px-2.5 py-1 rounded-md font-medium transition-colors cursor-pointer",
                  days === opt.val
                    ? "bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-xs"
                    : "text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                )}
              >
                {opt.label}
              </button>
            ))}
          </div>

          <label className="flex items-center gap-2 text-xs cursor-pointer">
            <Switch checked={onlyMine} onCheckedChange={setOnlyMine} />
            <span>Only my commits</span>
          </label>

          <label className="flex items-center gap-2 text-xs cursor-pointer" title="Include GitHub contribution calendar (captures deleted/archived remote-only repos)">
            <Switch checked={includeCloud} onCheckedChange={setIncludeCloud} />
            <span>GitHub Cloud</span>
          </label>

          <Button size="sm" onClick={loadReport} disabled={loading}>
            <RefreshCw className={cn("h-3.5 w-3.5", loading && "animate-spin")} />
            <span>Refresh</span>
          </Button>
        </div>
      </div>

      {/* KPI Cards */}
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-2.5">
        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3.5 py-2.5">
          <div className="flex items-center justify-between text-[11px] text-[var(--text-muted)]">
            <span>Total Contributions</span>
            <GitCommitHorizontal className="h-4 w-4 text-emerald-500" />
          </div>
          <div className="mt-1 text-lg font-semibold tabular-nums">
            {loading ? "..." : formatNumber(report?.totalCommits || 0)}
          </div>
          <div className="text-[11px] text-[var(--text-secondary)]">
            last {days}d · {report?.topProjects?.length || 0} local repos
          </div>
        </div>

        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3.5 py-2.5">
          <div className="flex items-center justify-between text-[11px] text-[var(--text-muted)]">
            <span>Active Coding Days</span>
            <Calendar className="h-4 w-4 text-sky-500" />
          </div>
          <div className="mt-1 text-lg font-semibold tabular-nums">
            {loading ? "..." : `${report?.activeDays || 0} / ${days}`}
          </div>
          <div className="text-[11px] text-[var(--text-secondary)]">
            {report ? `${Math.round((report.activeDays / days) * 100)}% of days active` : "—"}
          </div>
        </div>

        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3.5 py-2.5">
          <div className="flex items-center justify-between text-[11px] text-[var(--text-muted)]">
            <span>Streaks</span>
            <Flame className="h-4 w-4 text-amber-500" />
          </div>
          <div className="mt-1 text-lg font-semibold tabular-nums">
            {loading ? "..." : `${report?.currentStreak || 0}d current`}
          </div>
          <div className="text-[11px] text-[var(--text-secondary)]">
            Longest streak: {report?.longestStreak || 0} day(s)
          </div>
        </div>

        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3.5 py-2.5">
          <div className="flex items-center justify-between text-[11px] text-[var(--text-muted)]">
            <span>Top Local Project</span>
            <FolderGit2 className="h-4 w-4 text-violet-500" />
          </div>
          <div className="mt-1 text-lg font-semibold truncate">
            {loading ? "..." : topProject?.projectName || "—"}
          </div>
          <div className="text-[11px] text-[var(--text-secondary)] tabular-nums">
            {topProject
              ? `${topProject.commits} commits (${topProject.sharePercent.toFixed(0)}%)`
              : "No local commits in range"}
          </div>
        </div>
      </div>

      {/* GitHub-Style Contribution Heatmap (fixed-height readout = zero layout shift!) */}
      <div
        data-keep-day-filter
        className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 space-y-3"
      >
        <div className="flex items-center justify-between gap-2 text-xs">
          <div className="h-7 flex items-center gap-2 min-w-0 flex-1 overflow-hidden">
            {hoveredDay ? (
              <div className="flex items-center gap-2 min-w-0 whitespace-nowrap overflow-hidden">
                <span className="font-semibold tabular-nums shrink-0">{hoveredDay.date}</span>
                <Badge tone={hoveredDay.count > 0 ? "emerald" : "neutral"} className="shrink-0">
                  {hoveredDay.count} commit{hoveredDay.count === 1 ? "" : "s"}
                </Badge>
                {hoveredDay.cloudOnlyCount > 0 && (
                  <Badge tone="sky" className="shrink-0">
                    +{hoveredDay.cloudOnlyCount} GitHub cloud
                  </Badge>
                )}
                {hoveredDay.topProjects?.length > 0 && (
                  <span className="text-[11px] text-[var(--text-secondary)] truncate">
                    {hoveredDay.topProjects
                      .map((tp) => `${tp.projectName} (${tp.count})`)
                      .join(" · ")}
                  </span>
                )}
              </div>
            ) : selectedDate ? (
              <div className="flex items-center gap-2 min-w-0 whitespace-nowrap">
                <Badge tone="sky">Filtering: {selectedDate}</Badge>
                {selectedDayMeta && (
                  <span className="text-[11px] text-[var(--text-secondary)] tabular-nums">
                    {selectedDayMeta.count} total ({displayedCommits.length} local)
                  </span>
                )}
                <button
                  onClick={() => {
                    setSelectedDate(null);
                    setSelectedDayCommits([]);
                  }}
                  className="inline-flex items-center gap-1 text-[11px] text-sky-500 hover:underline cursor-pointer"
                >
                  <X className="h-3 w-3" /> Clear
                </button>
              </div>
            ) : (
              <span className="text-[11px] text-[var(--text-muted)] truncate">
                Hover a square to inspect projects · Click a day to filter commits (click outside to clear)
              </span>
            )}
          </div>

          <div className="flex items-center gap-1.5 text-[10px] text-[var(--text-muted)] shrink-0">
            <span>Less</span>
            <span className="h-2.5 w-2.5 rounded-[2px] bg-zinc-200 dark:bg-zinc-800/80" />
            <span className="h-2.5 w-2.5 rounded-[2px] bg-emerald-300 dark:bg-emerald-900/90" />
            <span className="h-2.5 w-2.5 rounded-[2px] bg-emerald-400 dark:bg-emerald-700" />
            <span className="h-2.5 w-2.5 rounded-[2px] bg-emerald-500" />
            <span className="h-2.5 w-2.5 rounded-[2px] bg-emerald-600 dark:bg-emerald-400" />
            <span>More</span>
          </div>
        </div>

        <div className="overflow-x-auto pb-1">
          <div className="inline-flex gap-1.5 min-w-max">
            <div className="flex flex-col gap-1 pt-5 pr-1 text-[10px] text-[var(--text-muted)] select-none">
              {WEEKDAYS.map((wd, idx) => (
                <div key={wd} className="h-3 leading-3 flex items-center">
                  {idx % 2 === 0 ? wd : ""}
                </div>
              ))}
            </div>

            <div className="flex gap-1">
              {weeks.map((col, wIdx) => (
                <div key={wIdx} className="flex flex-col gap-1">
                  <div className="h-4 text-[10px] text-[var(--text-muted)] leading-4 select-none">
                    {monthLabels[wIdx]}
                  </div>
                  {col.map((day, dIdx) =>
                    day ? (
                      <button
                        key={day.date}
                        onMouseEnter={() => setHoveredDay(day)}
                        onMouseLeave={() => setHoveredDay(null)}
                        onClick={() => handleSelectDay(day.date)}
                        title={`${day.date}: ${day.count} commit(s)`}
                        className={cn(
                          "h-3 w-3 rounded-[2px] transition-transform cursor-pointer hover:scale-125",
                          cellColorClass(day.count, maxDayCount),
                          selectedDate === day.date && "ring-2 ring-sky-500 ring-offset-1 ring-offset-[var(--bg-surface)]"
                        )}
                      />
                    ) : (
                      <div key={`empty-${wIdx}-${dIdx}`} className="h-3 w-3" />
                    )
                  )}
                </div>
              ))}
            </div>
          </div>
        </div>
      </div>

      {/* Middle 2-column section: Projects Worked On + Coding Rhythms (Weekday + Hourly) */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
        {/* Top Projects Breakdown */}
        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] overflow-hidden flex flex-col">
          <div className="px-4 py-2.5 border-b border-[var(--border-subtle)] text-xs font-semibold flex items-center justify-between">
            <span>Local Projects Worked On ({report?.topProjects?.length || 0})</span>
            <span className="text-[11px] text-[var(--text-muted)]">Click to inspect</span>
          </div>
          <div className="divide-y divide-[var(--border-subtle)] max-h-80 overflow-y-auto">
            {(report?.topProjects || []).length === 0 ? (
              <div className="p-6 text-center text-xs text-[var(--text-muted)]">
                No local git commits found in this period.
              </div>
            ) : (
              report!.topProjects.map((tp) => (
                <button
                  key={tp.projectPath}
                  onClick={() => openProjectByPath(tp.projectPath, "git")}
                  className="w-full text-left px-4 py-2.5 hover:bg-[var(--bg-elevated)]/60 transition-colors cursor-pointer space-y-1.5"
                >
                  <div className="flex items-center justify-between gap-2 text-xs">
                    <div className="flex items-center gap-2 min-w-0">
                      <span
                        className="h-2.5 w-2.5 rounded-full shrink-0"
                        style={{ backgroundColor: tp.color || "#10b981" }}
                      />
                      <span className="font-semibold truncate">{tp.projectName}</span>
                      <span className="text-[11px] text-[var(--text-muted)]">
                        {tp.activeDays}d active
                      </span>
                    </div>
                    <div className="flex items-center gap-2 tabular-nums shrink-0">
                      <span className="font-semibold">{tp.commits} commits</span>
                      <span className="text-[11px] text-[var(--text-muted)] w-10 text-right">
                        {tp.sharePercent.toFixed(0)}%
                      </span>
                    </div>
                  </div>
                  <div className="h-1.5 w-full rounded-full bg-[var(--bg-elevated)] overflow-hidden">
                    <div
                      className="h-full rounded-full"
                      style={{
                        width: `${Math.max(3, tp.sharePercent)}%`,
                        backgroundColor: tp.color || "#10b981",
                      }}
                    />
                  </div>
                </button>
              ))
            )}
          </div>
        </div>

        {/* Coding Rhythms: Weekday + Hour of Day */}
        <div className="flex flex-col gap-4 h-full">
          <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 flex-1 flex flex-col gap-2">
            <div className="text-xs font-semibold">Coding Rhythm by Weekday</div>
            <div className="flex-1 flex flex-col min-h-24">
              <div className="grid grid-cols-7 gap-2 flex-1 pt-2 border-b border-[var(--border-subtle)]">
                {WEEKDAYS.map((wd, idx) => {
                  const count = report?.weekdayCounts?.[idx] || 0;
                  const hPct = Math.round((count / weekdayMax) * 100);
                  return (
                    <div key={wd} className="flex flex-col items-center gap-1 h-full justify-end">
                      <span className="text-[10px] tabular-nums text-[var(--text-muted)] leading-none">
                        {count}
                      </span>
                      <div className="w-full flex-1 flex items-end">
                        <div
                          className="w-full rounded-t bg-emerald-500/80 transition-all"
                          style={{ height: `${Math.max(count > 0 ? 8 : 2, hPct)}%` }}
                        />
                      </div>
                    </div>
                  );
                })}
              </div>
              <div className="grid grid-cols-7 gap-2 pt-1.5">
                {WEEKDAYS.map((wd) => (
                  <span key={wd} className="text-[10px] text-center text-[var(--text-secondary)] leading-none">
                    {wd}
                  </span>
                ))}
              </div>
            </div>
          </div>

          <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 flex-1 flex flex-col gap-2">
            <div className="flex items-center justify-between">
              <div className="text-xs font-semibold">Coding Rhythm by Hour of Day (00–23)</div>
              <span className="text-[10px] text-[var(--text-muted)]">Local time</span>
            </div>
            <div className="flex-1 flex flex-col min-h-24">
              <div className="grid grid-cols-24 gap-1 flex-1 pt-2 border-b border-[var(--border-subtle)]">
                {Array.from({ length: 24 }, (_, hr) => {
                  const count = report?.hourCounts?.[hr] || 0;
                  const hPct = Math.round((count / hourMax) * 100);
                  return (
                    <div
                      key={hr}
                      title={`${String(hr).padStart(2, "0")}:00 — ${count} commit(s)`}
                      className="h-full flex items-end"
                    >
                      <div
                        className="w-full rounded-t bg-sky-500/80 hover:bg-sky-400 transition-all"
                        style={{ height: `${Math.max(count > 0 ? 8 : 2, hPct)}%` }}
                      />
                    </div>
                  );
                })}
              </div>
              <div className="grid grid-cols-24 gap-1 pt-1.5">
                {Array.from({ length: 24 }, (_, hr) => (
                  <span
                    key={hr}
                    className="text-[9px] text-center tabular-nums text-[var(--text-muted)] leading-none"
                  >
                    {String(hr).padStart(2, "0")}
                  </span>
                ))}
              </div>
            </div>
          </div>
        </div>
      </div>

      {/* Bottom 2-column section: Recent/Day Commits + Non-Git Projects Modified Recently */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
        <div
          data-keep-day-filter
          className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] overflow-hidden"
        >
          <div className="px-4 py-2.5 border-b border-[var(--border-subtle)] text-xs font-semibold flex items-center justify-between gap-2">
            <span>
              {selectedDate ? `Commits on ${selectedDate}` : "Recent Commits"} ({displayedCommits.length})
            </span>
            {selectedDate && (
              <button
                onClick={() => {
                  setSelectedDate(null);
                  setSelectedDayCommits([]);
                }}
                className="inline-flex items-center gap-1 text-[11px] text-sky-500 hover:underline cursor-pointer"
              >
                <X className="h-3 w-3" /> Clear day filter
              </button>
            )}
          </div>
          <div className="divide-y divide-[var(--border-subtle)] max-h-72 overflow-y-auto">
            {displayedCommits.length === 0 ? (
              <div className="p-6 text-center text-xs text-[var(--text-muted)]">
                {selectedDate && selectedDayMeta?.cloudOnlyCount
                  ? `${selectedDayMeta.cloudOnlyCount} contribution(s) recorded on GitHub cloud (from deleted/uncloned or private remote repo).`
                  : "No local commits on this day."}
              </div>
            ) : (
              displayedCommits.map((c) => (
                <button
                  key={`${c.projectPath}-${c.hash}-${c.dateIso}`}
                  onClick={() => openProjectByPath(c.projectPath, "git")}
                  className="w-full text-left px-4 py-2 hover:bg-[var(--bg-elevated)]/60 flex items-center justify-between gap-3 text-xs cursor-pointer"
                >
                  <div className="min-w-0">
                    <div className="flex items-center gap-1.5">
                      <Badge tone="neutral" className="text-[10px] shrink-0">
                        {c.projectName}
                      </Badge>
                      <span className="font-medium truncate">{c.message}</span>
                    </div>
                    <div className="text-[10px] text-[var(--text-muted)] font-mono mt-0.5">
                      {c.hash} · {c.author}
                    </div>
                  </div>
                  <span className="text-[11px] text-[var(--text-secondary)] shrink-0">
                    {formatRelativeTime(c.dateIso)}
                  </span>
                </button>
              ))
            )}
          </div>
        </div>

        {/* Non-Git Projects Recently Modified */}
        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] overflow-hidden">
          <div className="px-4 py-2.5 border-b border-[var(--border-subtle)] text-xs font-semibold flex items-center justify-between">
            <span>Recently Modified Non-Git Projects ({nonGitRecent.length})</span>
            <span className="text-[11px] text-[var(--text-muted)]">Tracked by file timestamps</span>
          </div>
          <div className="divide-y divide-[var(--border-subtle)] max-h-72 overflow-y-auto">
            {nonGitRecent.length === 0 ? (
              <div className="p-6 text-center text-xs text-[var(--text-muted)]">
                All active projects use Git!
              </div>
            ) : (
              nonGitRecent.map((p) => (
                <button
                  key={p.path}
                  onClick={() => onOpenDrawer(p, "overview")}
                  className="w-full text-left px-4 py-2 hover:bg-[var(--bg-elevated)]/60 flex items-center justify-between gap-3 text-xs cursor-pointer"
                >
                  <div className="flex items-center gap-2 min-w-0">
                    <FolderOpen className="h-3.5 w-3.5 text-amber-500 shrink-0" />
                    <div className="min-w-0">
                      <div className="font-semibold truncate">{p.name}</div>
                      <div className="text-[10px] text-[var(--text-muted)] truncate">
                        {formatBytes(p.totalBytes)} · {p.stacks?.join(", ") || "Plain folder"}
                      </div>
                    </div>
                  </div>
                  <span className="text-[11px] text-[var(--text-secondary)] shrink-0">
                    {formatRelativeTime(p.lastModified)}
                  </span>
                </button>
              ))
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
