import { useCallback, useEffect, useMemo, useState } from "react";
import {
  AlertTriangle,
  ArrowRight,
  BarChart3,
  CheckCircle2,
  Clock,
  Cpu,
  Flame,
  FolderOpen,
  Gauge,
  Layers,
  Lightbulb,
  MessageSquare,
  RefreshCw,
  Sliders,
  Sparkles,
  TrendingUp,
  Zap,
} from "lucide-react";
import {
  CalibrateAIQuota,
  GetAIUsageReport,
  UpdateAIQuotaBudgets,
} from "../../wailsjs/go/main/App";
import { types } from "../../wailsjs/go/models";
import {
  cn,
  DrawerTab,
  formatNumber,
  formatRelativeTime,
  formatTokens,
  formatUSD,
  normalizePath,
} from "../lib/utils";
import { Badge, Button, Input } from "./ui/primitives";

interface AIUsageViewProps {
  projects: types.Project[];
  onOpenDrawer: (project: types.Project, tab?: DrawerTab) => void;
  onConfigUpdated: (cfg: types.AppConfig) => void;
  onNotify: (text: string, tone?: "info" | "success" | "error") => void;
}

const EFFORT_FACTORS: Record<string, number> = {
  low: 0.65,
  medium: 1.0,
  high: 1.45,
  xhigh: 2.1,
  default: 1.0,
};

function effortFactorOf(effort?: string): number {
  return EFFORT_FACTORS[(effort || "default").toLowerCase()] ?? 1.0;
}

function quotaTone(pct: number): "emerald" | "amber" | "rose" {
  if (pct >= 100) return "rose";
  if (pct >= 80) return "amber";
  return "emerald";
}

function quotaBarClass(pct: number): string {
  if (pct >= 100) return "bg-rose-500";
  if (pct >= 80) return "bg-amber-500";
  return "bg-emerald-500";
}

function formatMinutesShort(mins?: number): string {
  if (!mins || mins <= 0) return "soon";
  const h = Math.floor(mins / 60);
  const m = mins % 60;
  if (h <= 0) return `${m}m`;
  if (m <= 0) return `${h}h`;
  return `${h}h ${m}m`;
}

export function AIUsageView({
  projects,
  onOpenDrawer,
  onConfigUpdated,
  onNotify,
}: AIUsageViewProps) {
  const [days, setDays] = useState<7 | 30 | 90 | 0>(30);
  const [sourceFilter, setSourceFilter] = useState<"all" | "antigravity" | "gemini-cli">("all");
  const [report, setReport] = useState<types.AIUsageReport | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  // Calibration drawer state
  const [showCalibrate, setShowCalibrate] = useState(false);
  const [presetInput, setPresetInput] = useState("pro");
  const [budget5hInput, setBudget5hInput] = useState("15");
  const [budgetWeeklyInput, setBudgetWeeklyInput] = useState("60");
  const [calWindowType, setCalWindowType] = useState<"5h" | "weekly">("5h");
  const [calPctInput, setCalPctInput] = useState("");
  const [savingCal, setSavingCal] = useState(false);

  // Window inspector state
  const [windowTab, setWindowTab] = useState<"5h" | "weekly">("5h");
  const [onlyHeavyWindows, setOnlyHeavyWindows] = useState(false);
  const [selectedWindowId, setSelectedWindowId] = useState<string | null>(null);

  // What-If Simulator state
  const [simSourceKey, setSimSourceKey] = useState<string>("");
  const [simTargetId, setSimTargetId] = useState<string>("");
  const [simShare, setSimShare] = useState<0.25 | 0.5 | 1>(1);

  // Daily chart hover
  const [hoveredDaily, setHoveredDaily] = useState<types.AIDailyUsage | null>(null);

  const projectByPath = useMemo(() => {
    const m = new Map<string, types.Project>();
    for (const p of projects) {
      m.set(normalizePath(p.path), p);
    }
    return m;
  }, [projects]);

  const findLocalProject = useCallback(
    (pPath?: string, pName?: string): types.Project | null => {
      if (pPath) {
        const direct = projectByPath.get(normalizePath(pPath));
        if (direct) return direct;
      }
      if (pName) {
        const lower = pName.toLowerCase();
        return projects.find((p) => p.name.toLowerCase() === lower) || null;
      }
      return null;
    },
    [projectByPath, projects]
  );

  const loadReport = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const res = await GetAIUsageReport(days, sourceFilter);
      setReport(res);
      setPresetInput(res.planPreset || "pro");
      setBudget5hInput(String(res.budget5hUsd || 15));
      setBudgetWeeklyInput(String(res.budgetWeeklyUsd || 60));
    } catch (err) {
      setError(String(err));
    } finally {
      setLoading(false);
    }
  }, [days, sourceFilter]);

  useEffect(() => {
    loadReport();
  }, [loadReport]);

  // Initialize simulator selections when report loads
  useEffect(() => {
    if (!report) return;
    const models = Array.isArray(report.models) ? report.models : [];
    const options = Array.isArray(report.modelOptions) ? report.modelOptions : [];
    if (models.length > 0) {
      const validSrc = models.some((m) => `${m.source}|${m.modelId}` === simSourceKey);
      if (!validSrc) {
        setSimSourceKey(`${models[0].source}|${models[0].modelId}`);
      }
    }
    if (options.length > 0 && !options.some((o) => o.id === simTargetId)) {
      const topModel = models[0];
      const preferred =
        options.find((o) => topModel && o.label !== topModel.label && o.id === "gemini-4-neon-medium") ||
        options.find((o) => !topModel || o.label !== topModel.label) ||
        options[0];
      if (preferred) setSimTargetId(preferred.id);
    }
  }, [report, simSourceKey, simTargetId]);

  const displayedWindows = useMemo(() => {
    if (!report) return [] as types.AIQuotaWindow[];
    const list =
      windowTab === "5h"
        ? Array.isArray(report.windows5h)
          ? report.windows5h
          : []
        : Array.isArray(report.weeks)
          ? report.weeks
          : [];
    if (!onlyHeavyWindows) return list;
    return list.filter((w) => w.hitWarning || w.hitCap);
  }, [report, windowTab, onlyHeavyWindows]);

  const selectedWindow = useMemo(() => {
    if (displayedWindows.length === 0) return null;
    if (selectedWindowId) {
      const found = displayedWindows.find((w) => w.id === selectedWindowId);
      if (found) return found;
    }
    return displayedWindows[0];
  }, [displayedWindows, selectedWindowId]);

  // Simulator math
  const simResult = useMemo(() => {
    if (!report) return null;
    const models = Array.isArray(report.models) ? report.models : [];
    const options = Array.isArray(report.modelOptions) ? report.modelOptions : [];
    const src = models.find((m) => `${m.source}|${m.modelId}` === simSourceKey) || models[0];
    const dst = options.find((o) => o.id === simTargetId) || options[0];
    if (!src || !dst || src.estCostUsd <= 0) return null;

    const srcFactor = effortFactorOf(src.effort);
    const dstFactor = dst.effortFactor || effortFactorOf(dst.effort);
    const adjOut = src.outputTokens * (dstFactor / Math.max(0.1, srcFactor));
    const dstCost =
      (src.inputTokens * dst.inputRatePerM +
        src.cacheReadTokens * dst.cacheRatePerM +
        adjOut * dst.outputRatePerM) /
      1_000_000;

    const multiplier = dstCost / src.estCostUsd;
    const activeWeeks = Math.max(1, report.totalWeeks || 1);
    const srcWeekly = src.estCostUsd / activeWeeks;
    const deltaWeeklyUsd = srcWeekly * simShare * (multiplier - 1);

    const budgetWeekly = Math.max(1, report.budgetWeeklyUsd || 60);
    const budget5h = Math.max(1, report.budget5hUsd || 15);

    const baseAvgWeeklyPct = (report.avgWeeklyUsd / budgetWeekly) * 100;
    const projAvgWeeklyUsd = Math.max(0, report.avgWeeklyUsd + deltaWeeklyUsd);
    const projAvgWeeklyPct = (projAvgWeeklyUsd / budgetWeekly) * 100;

    const projPeakWeeklyUsd = Math.max(0, report.peakWeeklyUsd + deltaWeeklyUsd);
    const projPeakWeeklyPct = (projPeakWeeklyUsd / budgetWeekly) * 100;

    const srcShareRatio = Math.min(1, Math.max(0, (src.sharePercent || 0) / 100));
    const basePeak5hPct = (report.peak5hUsd / budget5h) * 100;
    const projPeak5hUsd = Math.max(
      0,
      report.peak5hUsd * (1 + srcShareRatio * simShare * (multiplier - 1))
    );
    const projPeak5hPct = (projPeak5hUsd / budget5h) * 100;

    let verdict: { label: string; tone: "emerald" | "amber" | "rose"; detail: string };
    if (projAvgWeeklyPct > 95) {
      verdict = {
        label: "Exceeds weekly budget",
        tone: "rose",
        detail: "Would regularly push your weekly quota past 95%. Consider switching 25-50% of sessions or lowering effort.",
      };
    } else if (projPeak5hPct > 100) {
      verdict = {
        label: "Fits weekly, tight on 5h bursts",
        tone: "amber",
        detail: "Weekly average stays safe, but heavy coding marathons may hit the 5-hour rolling cap.",
      };
    } else {
      verdict = {
        label: "Fits comfortably within limits",
        tone: "emerald",
        detail: "Both your average weekly usage and peak 5-hour bursts stay within your configured quota.",
      };
    }

    return {
      src,
      dst,
      multiplier,
      deltaWeeklyUsd,
      baseAvgWeeklyPct,
      projAvgWeeklyPct,
      projPeakWeeklyPct,
      basePeak5hPct,
      projPeak5hPct,
      verdict,
    };
  }, [report, simSourceKey, simTargetId, simShare]);

  const handleSaveBudgets = async (preset: string, b5h: number, bWeek: number) => {
    setSavingCal(true);
    try {
      const cfg = await UpdateAIQuotaBudgets(preset, b5h, bWeek);
      onConfigUpdated(cfg);
      await loadReport();
      onNotify("Updated AI quota budgets", "success");
    } catch (err) {
      onNotify(`Failed to update budgets: ${String(err)}`, "error");
    } finally {
      setSavingCal(false);
    }
  };

  const handleCalibratePercent = async () => {
    const pct = parseFloat(calPctInput);
    if (!Number.isFinite(pct) || pct <= 0 || pct > 100) {
      onNotify("Enter a percentage between 1 and 100", "error");
      return;
    }
    setSavingCal(true);
    try {
      const cfg = await CalibrateAIQuota(calWindowType, pct);
      onConfigUpdated(cfg);
      setCalPctInput("");
      await loadReport();
      onNotify(
        `Calibrated ${calWindowType === "5h" ? "5-hour" : "weekly"} budget from ${pct}% live usage`,
        "success"
      );
    } catch (err) {
      onNotify(String(err), "error");
    } finally {
      setSavingCal(false);
    }
  };

  const handleJumpToPeak5h = () => {
    if (!report || !Array.isArray(report.windows5h) || report.windows5h.length === 0) return;
    let peak = report.windows5h[0];
    for (const w of report.windows5h) {
      if (w.estCostUsd > peak.estCostUsd) peak = w;
    }
    setWindowTab("5h");
    setOnlyHeavyWindows(false);
    setSelectedWindowId(peak.id);
  };

  const handleLoadRecommendationInSim = (rec: types.AIRecommendation) => {
    if (!report) return;
    const models = Array.isArray(report.models) ? report.models : [];
    const options = Array.isArray(report.modelOptions) ? report.modelOptions : [];
    if (rec.fromModel) {
      const m = models.find((x) => x.label === rec.fromModel);
      if (m) setSimSourceKey(`${m.source}|${m.modelId}`);
    }
    if (rec.toModel) {
      const o = options.find((x) => x.label === rec.toModel || rec.toModel!.includes(x.label));
      if (o) setSimTargetId(o.id);
    }
    setSimShare(rec.kind === "save_5h" ? 0.5 : 1);
  };

  const dailySlice = useMemo(() => {
    const d = Array.isArray(report?.daily) ? report!.daily : [];
    return d.length > 45 ? d.slice(-45) : d;
  }, [report]);

  const maxDailyUsd = useMemo(
    () => Math.max(0.01, ...dailySlice.map((d) => d.estCostUsd || 0)),
    [dailySlice]
  );

  const cur5h = report?.current5h;
  const curWeek = report?.currentWeek;
  const cur5hDrivers = Array.isArray(cur5h?.topDrivers) ? cur5h!.topDrivers : [];
  const recs = Array.isArray(report?.recommendations) ? report!.recommendations : [];
  const projList = Array.isArray(report?.projects) ? report!.projects : [];
  const modelList = Array.isArray(report?.models) ? report!.models : [];
  const modelOptions = Array.isArray(report?.modelOptions) ? report!.modelOptions : [];
  const topConvs = Array.isArray(report?.topConversations) ? report!.topConversations : [];

  return (
    <div className="flex-1 min-h-0 overflow-y-auto pr-1 space-y-4">
      {/* Header & Controls */}
      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2.5">
            <Cpu className="h-4 w-4 text-violet-500" />
            <div>
              <div className="flex items-center gap-2 flex-wrap">
                <h2 className="text-sm font-semibold">AI Token Usage & Quota Advisor</h2>
                {report?.sourcesSummary && (
                  <Badge tone="neutral">{report.sourcesSummary}</Badge>
                )}
                {report && (
                  <Badge tone="violet">
                    {report.planPreset.toUpperCase()} · 5h {formatUSD(report.budget5hUsd)} · Wk{" "}
                    {formatUSD(report.budgetWeeklyUsd)}
                  </Badge>
                )}
              </div>
              <p className="text-[11px] text-[var(--text-muted)]">
                Exact local token logs from Antigravity & Gemini CLI with 5-hour rolling burst diagnostics and model/effort optimization
              </p>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {/* Source Filter */}
            <div className="flex items-center gap-0.5 rounded-lg bg-[var(--bg-elevated)] p-0.5 border border-[var(--border-subtle)]">
              {(
                [
                  { id: "all", label: "All Sources" },
                  { id: "antigravity", label: "Antigravity" },
                  { id: "gemini-cli", label: "Gemini CLI" },
                ] as const
              ).map((s) => (
                <button
                  key={s.id}
                  onClick={() => setSourceFilter(s.id)}
                  className={cn(
                    "rounded-md px-2 py-1 text-xs font-medium cursor-pointer transition-colors",
                    sourceFilter === s.id
                      ? "bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-xs"
                      : "text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                  )}
                >
                  {s.label}
                </button>
              ))}
            </div>

            {/* Range Selector */}
            <div className="flex items-center gap-0.5 rounded-lg bg-[var(--bg-elevated)] p-0.5 border border-[var(--border-subtle)]">
              {(
                [
                  { d: 7, label: "7d" },
                  { d: 30, label: "30d" },
                  { d: 90, label: "90d" },
                  { d: 0, label: "All" },
                ] as const
              ).map((r) => (
                <button
                  key={r.d}
                  onClick={() => setDays(r.d)}
                  className={cn(
                    "rounded-md px-2 py-1 text-xs font-medium cursor-pointer transition-colors",
                    days === r.d
                      ? "bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-xs"
                      : "text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                  )}
                >
                  {r.label}
                </button>
              ))}
            </div>

            <Button
              size="sm"
              variant={showCalibrate ? "primary" : "default"}
              onClick={() => setShowCalibrate((v) => !v)}
            >
              <Sliders className="h-3.5 w-3.5" />
              Calibrate Quotas
            </Button>

            <Button size="sm" onClick={loadReport} disabled={loading}>
              <RefreshCw className={cn("h-3.5 w-3.5", loading && "animate-spin")} />
              Refresh
            </Button>
          </div>
        </div>

        {/* Collapsible Quota Calibration Panel */}
        {showCalibrate && (
          <div className="rounded-lg border border-violet-500/30 bg-violet-500/5 p-3.5 space-y-3">
            <div className="flex items-start justify-between gap-3">
              <div className="space-y-0.5">
                <div className="text-xs font-semibold flex items-center gap-1.5">
                  <Gauge className="h-3.5 w-3.5 text-violet-400" />
                  Quota Calibration (API-Equivalent Weight)
                </div>
                <p className="text-[11px] text-[var(--text-secondary)]">
                  Antigravity does not publish exact token caps per subscription tier, so 5h & weekly % meters are estimated using weighted API-equivalent token cost. Pick a preset or enter your current % from Antigravity to lock in your personal limit.
                </p>
              </div>
            </div>

            <div className="grid grid-cols-1 lg:grid-cols-2 gap-3">
              {/* Presets & Manual USD */}
              <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3 space-y-2.5">
                <div className="text-[11px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                  Plan Preset or Manual Budgets
                </div>
                <div className="flex flex-wrap gap-1.5">
                  <Button
                    size="sm"
                    variant={presetInput === "pro" ? "primary" : "outline"}
                    disabled={savingCal}
                    onClick={() => handleSaveBudgets("pro", 15, 60)}
                  >
                    AI Pro ($15 / 5h · $60 / wk)
                  </Button>
                  <Button
                    size="sm"
                    variant={presetInput === "ultra" ? "primary" : "outline"}
                    disabled={savingCal}
                    onClick={() => handleSaveBudgets("ultra", 75, 300)}
                  >
                    AI Ultra ($75 / 5h · $300 / wk)
                  </Button>
                </div>
                <div className="flex flex-wrap items-end gap-2">
                  <label className="space-y-1 text-[11px] text-[var(--text-secondary)]">
                    <span>5h Cap (USD eq.)</span>
                    <Input
                      type="number"
                      step="1"
                      min="1"
                      value={budget5hInput}
                      onChange={(e) => {
                        setBudget5hInput(e.target.value);
                        setPresetInput("custom");
                      }}
                      className="w-28"
                    />
                  </label>
                  <label className="space-y-1 text-[11px] text-[var(--text-secondary)]">
                    <span>Weekly Cap (USD eq.)</span>
                    <Input
                      type="number"
                      step="1"
                      min="1"
                      value={budgetWeeklyInput}
                      onChange={(e) => {
                        setBudgetWeeklyInput(e.target.value);
                        setPresetInput("custom");
                      }}
                      className="w-28"
                    />
                  </label>
                  <Button
                    size="sm"
                    variant="primary"
                    disabled={savingCal}
                    onClick={() => {
                      const b5 = parseFloat(budget5hInput);
                      const bw = parseFloat(budgetWeeklyInput);
                      if (!Number.isFinite(b5) || b5 <= 0 || !Number.isFinite(bw) || bw <= 0) {
                        onNotify("Budgets must be positive numbers", "error");
                        return;
                      }
                      handleSaveBudgets("custom", b5, bw);
                    }}
                  >
                    Save Custom
                  </Button>
                </div>
              </div>

              {/* 1-Click Live % Calibrator */}
              <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3 space-y-2.5">
                <div className="text-[11px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                  1-Click Calibrate From Live Antigravity Meter
                </div>
                <p className="text-[11px] text-[var(--text-muted)]">
                  Check your live % in Antigravity right now and enter it here — we divide your current rolling spend by that % to compute your exact cap.
                </p>
                <div className="flex flex-wrap items-center gap-2">
                  <div className="flex items-center gap-0.5 rounded-md bg-[var(--bg-elevated)] p-0.5 border border-[var(--border-subtle)]">
                    {(
                      [
                        { id: "5h", label: "5-Hour" },
                        { id: "weekly", label: "Weekly" },
                      ] as const
                    ).map((t) => (
                      <button
                        key={t.id}
                        onClick={() => setCalWindowType(t.id)}
                        className={cn(
                          "rounded px-2 py-1 text-[11px] font-medium cursor-pointer transition-colors",
                          calWindowType === t.id
                            ? "bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-xs"
                            : "text-[var(--text-secondary)]"
                        )}
                      >
                        {t.label}
                      </button>
                    ))}
                  </div>
                  <Input
                    type="number"
                    min="1"
                    max="100"
                    placeholder="e.g. 65"
                    value={calPctInput}
                    onChange={(e) => setCalPctInput(e.target.value)}
                    className="w-24"
                  />
                  <span className="text-xs text-[var(--text-muted)]">% used</span>
                  <Button
                    size="sm"
                    variant="primary"
                    disabled={
                      savingCal ||
                      (calWindowType === "5h"
                        ? (cur5h?.estCostUsd || 0) <= 0.01
                        : (curWeek?.estCostUsd || 0) <= 0.01)
                    }
                    onClick={handleCalibratePercent}
                  >
                    Calibrate Now
                  </Button>
                </div>
                {((calWindowType === "5h" && (cur5h?.estCostUsd || 0) <= 0.01) ||
                  (calWindowType === "weekly" && (curWeek?.estCostUsd || 0) <= 0.01)) && (
                  <div className="text-[11px] text-amber-500">
                    Current {calWindowType === "5h" ? "5-hour" : "weekly"} window has $0.00 logged activity — use it after an active session or set manual budgets on the left.
                  </div>
                )}
              </div>
            </div>
          </div>
        )}
      </div>

      {error && (
        <div className="rounded-xl border border-rose-500/40 bg-rose-500/10 p-4 text-xs text-rose-400">
          Failed to load AI usage report: {error}
        </div>
      )}

      {loading && !report ? (
        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-10 text-center text-xs text-[var(--text-muted)]">
          Scanning local Antigravity & Gemini CLI token logs...
        </div>
      ) : report ? (
        <>
          {/* Summary KPI Row */}
          <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3.5">
              <div className="text-[11px] text-[var(--text-muted)]">Quota Weight ({days === 0 ? "All Time" : `Last ${days}d`})</div>
              <div className="text-xl font-bold tabular-nums mt-0.5 text-violet-400">
                {formatUSD(report.estTotalCostUsd)}
              </div>
              <div className="text-[11px] text-[var(--text-secondary)] tabular-nums mt-0.5">
                {formatNumber(report.totalConversations)} chats · {formatNumber(report.totalTurns)} turns
              </div>
            </div>

            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3.5">
              <div className="text-[11px] text-[var(--text-muted)]">Fresh Input + Output</div>
              <div className="text-xl font-bold tabular-nums mt-0.5">
                {formatTokens(report.inputTokens + report.outputTokens)}
              </div>
              <div className="text-[11px] text-[var(--text-secondary)] tabular-nums mt-0.5">
                {formatTokens(report.inputTokens)} in · {formatTokens(report.outputTokens)} out
              </div>
            </div>

            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3.5">
              <div className="text-[11px] text-[var(--text-muted)]">Prompt Cache Read</div>
              <div className="text-xl font-bold tabular-nums mt-0.5 text-sky-400">
                {formatTokens(report.cacheReadTokens)}
              </div>
              <div className="text-[11px] text-[var(--text-secondary)] tabular-nums mt-0.5">
                {report.cacheHitPercent.toFixed(1)}% cache hit ratio
              </div>
            </div>

            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3.5">
              <div className="text-[11px] text-[var(--text-muted)]">Quota Caps Hit ({days === 0 ? "All Time" : `Last ${days}d`})</div>
              <div className="text-xl font-bold tabular-nums mt-0.5 flex items-baseline gap-2">
                <span className={report.capped5hWindows > 0 ? "text-rose-400" : "text-emerald-400"}>
                  {report.capped5hWindows}
                </span>
                <span className="text-xs font-normal text-[var(--text-muted)]">
                  / {report.total5hWindows} 5h sessions
                </span>
              </div>
              <div className="text-[11px] text-[var(--text-secondary)] tabular-nums mt-0.5">
                {report.heavy5hWindows} near-cap (≥80%) · {report.cappedWeeks}/{report.totalWeeks} wks capped
              </div>
            </div>
          </div>

          {/* Live 5-Hour & Weekly Quota Gauges */}
          <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
            {/* Current 5-Hour Rolling Window */}
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 flex flex-col gap-3">
              <div className="flex items-start justify-between gap-2">
                <div>
                  <div className="flex items-center gap-1.5 text-xs font-semibold">
                    <Zap className="h-3.5 w-3.5 text-amber-500" />
                    Live 5-Hour Rolling Window
                  </div>
                  <div className="text-[11px] text-[var(--text-muted)] mt-0.5">
                    Why your short-term limit is filling up right now
                  </div>
                </div>
                {cur5h && (
                  <Badge tone={quotaTone(cur5h.budgetPercent)} className="text-xs font-semibold tabular-nums">
                    {cur5h.budgetPercent.toFixed(0)}% used
                  </Badge>
                )}
              </div>

              {cur5h && (
                <>
                  <div className="space-y-1.5">
                    <div className="flex items-center justify-between text-xs tabular-nums">
                      <span className="font-semibold">
                        {formatUSD(cur5h.estCostUsd)}{" "}
                        <span className="font-normal text-[var(--text-muted)]">
                          / {formatUSD(report.budget5hUsd)} est. 5h cap
                        </span>
                      </span>
                      <span className="text-[11px] text-[var(--text-secondary)]">
                        {formatNumber(cur5h.turns)} turns · {formatTokens(cur5h.inputTokens)} in ·{" "}
                        {formatTokens(cur5h.outputTokens)} out
                      </span>
                    </div>
                    <div className="h-2.5 rounded-full bg-[var(--bg-elevated)] overflow-hidden">
                      <div
                        className={cn("h-full rounded-full transition-all", quotaBarClass(cur5h.budgetPercent))}
                        style={{ width: `${Math.min(100, Math.max(0, cur5h.budgetPercent))}%` }}
                      />
                    </div>
                    {cur5h.nextDropInMinutes && cur5h.nextDropInMinutes > 0 ? (
                      <div className="flex items-center gap-1.5 text-[11px] text-[var(--text-secondary)]">
                        <Clock className="h-3 w-3 text-sky-400 shrink-0" />
                        <span>
                          Oldest burst (~{formatUSD(cur5h.nextDropUsd || 0)}) rolls off in{" "}
                          <strong className="text-[var(--text-primary)]">
                            {formatMinutesShort(cur5h.nextDropInMinutes)}
                          </strong>
                        </span>
                      </div>
                    ) : null}
                  </div>

                  {/* Live 5h Top Drivers */}
                  <div className="flex-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)]/60 p-3 space-y-2">
                    <div className="flex items-center justify-between">
                      <span className="text-[11px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                        Top Drivers in Last 5 Hours
                      </span>
                      {cur5hDrivers.length === 0 && (report.windows5h?.length || 0) > 0 && (
                        <button
                          onClick={handleJumpToPeak5h}
                          className="text-[11px] text-sky-400 hover:underline cursor-pointer"
                        >
                          Inspect Peak 5h Window ↓
                        </button>
                      )}
                    </div>
                    {cur5hDrivers.length === 0 ? (
                      <div className="text-xs text-[var(--text-muted)] py-3 text-center">
                        No model turns recorded in the last 5 hours — your 5-hour quota is completely fresh.
                      </div>
                    ) : (
                      <div className="space-y-1.5">
                        {cur5hDrivers.slice(0, 4).map((d, idx) => {
                          const localProj = findLocalProject(d.projectPath, d.projectName);
                          return (
                            <div
                              key={`${d.conversationId}-${d.model}-${idx}`}
                              className="flex items-center justify-between gap-2 text-xs"
                            >
                              <div className="min-w-0 flex items-center gap-1.5">
                                <span className="text-[10px] font-mono text-[var(--text-muted)] w-3.5 shrink-0">
                                  #{idx + 1}
                                </span>
                                {localProj ? (
                                  <button
                                    onClick={() => onOpenDrawer(localProj, "overview")}
                                    className="font-medium text-sky-400 hover:underline truncate cursor-pointer shrink-0 max-w-[120px]"
                                  >
                                    {d.projectName}
                                  </button>
                                ) : (
                                  <span className="font-medium truncate shrink-0 max-w-[120px]">
                                    {d.projectName}
                                  </span>
                                )}
                                <span className="text-[var(--text-muted)] truncate">
                                  · {d.title}
                                </span>
                              </div>
                              <div className="flex items-center gap-2 shrink-0 tabular-nums">
                                <Badge tone="neutral">{d.model}</Badge>
                                <span className="font-semibold">{formatUSD(d.estCostUsd)}</span>
                                <span className="text-[11px] text-[var(--text-muted)] w-9 text-right">
                                  {d.sharePercent.toFixed(0)}%
                                </span>
                              </div>
                            </div>
                          );
                        })}
                      </div>
                    )}
                  </div>
                </>
              )}
            </div>

            {/* Current 7-Day Rolling Week & Limit Fill Stats */}
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 flex flex-col gap-3">
              <div className="flex items-start justify-between gap-2">
                <div>
                  <div className="flex items-center gap-1.5 text-xs font-semibold">
                    <Flame className="h-3.5 w-3.5 text-violet-500" />
                    Rolling 7-Day Week & Limit Fill Statistics
                  </div>
                  <div className="text-[11px] text-[var(--text-muted)] mt-0.5">
                    How often you approach 5-hour bursts vs weekly subscription limits
                  </div>
                </div>
                {curWeek && (
                  <Badge tone={quotaTone(curWeek.budgetPercent)} className="text-xs font-semibold tabular-nums">
                    {curWeek.budgetPercent.toFixed(0)}% of week
                  </Badge>
                )}
              </div>

              {curWeek && (
                <div className="space-y-1.5">
                  <div className="flex items-center justify-between text-xs tabular-nums">
                    <span className="font-semibold">
                      {formatUSD(curWeek.estCostUsd)}{" "}
                      <span className="font-normal text-[var(--text-muted)]">
                        / {formatUSD(report.budgetWeeklyUsd)} est. weekly cap
                      </span>
                    </span>
                    <span className="text-[11px] text-[var(--text-secondary)]">
                      {formatNumber(curWeek.turns)} turns · {formatTokens(curWeek.cacheReadTokens)} cache
                    </span>
                  </div>
                  <div className="h-2.5 rounded-full bg-[var(--bg-elevated)] overflow-hidden">
                    <div
                      className={cn("h-full rounded-full transition-all", quotaBarClass(curWeek.budgetPercent))}
                      style={{ width: `${Math.min(100, Math.max(0, curWeek.budgetPercent))}%` }}
                    />
                  </div>
                </div>
              )}

              <div className="grid grid-cols-2 gap-2.5 flex-1">
                <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)]/60 p-2.5 flex flex-col justify-between">
                  <div className="text-[11px] text-[var(--text-muted)]">5-Hour Windows Logged</div>
                  <div className="text-base font-bold tabular-nums mt-0.5">
                    {report.total5hWindows} sessions
                  </div>
                  <div className="text-[11px] text-[var(--text-secondary)] tabular-nums">
                    <span className="text-amber-500 font-medium">{report.heavy5hWindows}</span> ≥80% ·{" "}
                    <span className="text-rose-400 font-medium">{report.capped5hWindows}</span> ≥100%
                  </div>
                </div>

                <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)]/60 p-2.5 flex flex-col justify-between">
                  <div className="text-[11px] text-[var(--text-muted)]">Active Weeks Tracked</div>
                  <div className="text-base font-bold tabular-nums mt-0.5">
                    {report.totalWeeks} week(s)
                  </div>
                  <div className="text-[11px] text-[var(--text-secondary)] tabular-nums">
                    <span className="text-amber-500 font-medium">{report.heavyWeeks}</span> ≥80% ·{" "}
                    <span className="text-rose-400 font-medium">{report.cappedWeeks}</span> ≥100%
                  </div>
                </div>

                <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)]/60 p-2.5 flex flex-col justify-between">
                  <div className="text-[11px] text-[var(--text-muted)]">Peak 5-Hour Burst</div>
                  <div className="text-base font-bold tabular-nums mt-0.5">
                    {formatUSD(report.peak5hUsd)}
                  </div>
                  <div className="text-[11px] text-[var(--text-secondary)] tabular-nums">
                    {((report.peak5hUsd / Math.max(1, report.budget5hUsd)) * 100).toFixed(0)}% of 5h cap
                  </div>
                </div>

                <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)]/60 p-2.5 flex flex-col justify-between">
                  <div className="text-[11px] text-[var(--text-muted)]">Avg / Peak Weekly Usage</div>
                  <div className="text-base font-bold tabular-nums mt-0.5">
                    {report.avgWeeklyPercent.toFixed(0)}% avg
                  </div>
                  <div className="text-[11px] text-[var(--text-secondary)] tabular-nums">
                    {formatUSD(report.avgWeeklyUsd)} avg · {formatUSD(report.peakWeeklyUsd)} peak
                  </div>
                </div>
              </div>
            </div>
          </div>

          {/* Smart Optimization Advisor + What-If Simulator */}
          <div className="grid grid-cols-1 xl:grid-cols-12 gap-4">
            {/* Advisor Cards */}
            <div className="xl:col-span-7 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 space-y-3">
              <div className="flex items-center justify-between gap-2">
                <div className="flex items-center gap-1.5 text-xs font-semibold">
                  <Sparkles className="h-3.5 w-3.5 text-emerald-500" />
                  Smart Model & Effort Optimization Advisor
                </div>
                <span className="text-[11px] text-[var(--text-muted)]">
                  Calculated from your real token & effort mix
                </span>
              </div>

              {recs.length === 0 ? (
                <div className="text-xs text-[var(--text-muted)] py-6 text-center">
                  Not enough recent token data yet to generate model/effort recommendations.
                </div>
              ) : (
                <div className="space-y-2.5">
                  {recs.map((rec) => {
                    const isOpp = rec.severity === "opportunity";
                    const isWarn = rec.severity === "warn";
                    return (
                      <div
                        key={rec.id}
                        className={cn(
                          "rounded-lg border p-3 space-y-2",
                          isOpp
                            ? "border-emerald-500/30 bg-emerald-500/5"
                            : isWarn
                              ? "border-amber-500/35 bg-amber-500/5"
                              : "border-sky-500/30 bg-sky-500/5"
                        )}
                      >
                        <div className="flex items-start justify-between gap-2">
                          <div className="flex items-center gap-1.5 min-w-0">
                            {isOpp ? (
                              <TrendingUp className="h-3.5 w-3.5 text-emerald-500 shrink-0" />
                            ) : isWarn ? (
                              <AlertTriangle className="h-3.5 w-3.5 text-amber-500 shrink-0" />
                            ) : (
                              <Lightbulb className="h-3.5 w-3.5 text-sky-400 shrink-0" />
                            )}
                            <span className="text-xs font-semibold">{rec.title}</span>
                          </div>
                          <Badge tone={isOpp ? "emerald" : isWarn ? "amber" : "sky"}>
                            {isOpp ? "Quality Upgrade" : isWarn ? "Quota Alert" : "Efficiency Tip"}
                          </Badge>
                        </div>

                        <p className="text-xs text-[var(--text-secondary)] leading-relaxed">
                          {rec.summary}
                        </p>

                        <div className="flex flex-wrap items-center justify-between gap-2 pt-0.5">
                          <div className="flex flex-wrap items-center gap-1.5">
                            {rec.fromModel && rec.toModel && (
                              <Badge tone="neutral" className="gap-1">
                                <span>{rec.fromModel}</span>
                                <ArrowRight className="h-2.5 w-2.5" />
                                <span className="text-[var(--text-primary)]">{rec.toModel}</span>
                              </Badge>
                            )}
                            {rec.costMultiplier && rec.costMultiplier > 0 ? (
                              <Badge tone={rec.costMultiplier <= 1 ? "emerald" : "violet"}>
                                {rec.costMultiplier.toFixed(2)}× cost
                              </Badge>
                            ) : null}
                            {rec.deltaWeeklyUsd ? (
                              <Badge tone={rec.deltaWeeklyUsd <= 0 ? "emerald" : "neutral"}>
                                {rec.deltaWeeklyUsd >= 0 ? "+" : ""}
                                {formatUSD(rec.deltaWeeklyUsd)}/wk
                              </Badge>
                            ) : null}
                            {rec.projectedWeeklyPercent && rec.projectedWeeklyPercent > 0 ? (
                              <Badge tone={quotaTone(rec.projectedWeeklyPercent)}>
                                ~{rec.projectedWeeklyPercent.toFixed(0)}% weekly fill
                              </Badge>
                            ) : null}
                          </div>

                          {rec.fromModel && rec.toModel && (
                            <Button
                              size="sm"
                              variant="outline"
                              onClick={() => handleLoadRecommendationInSim(rec)}
                            >
                              Try in Simulator →
                            </Button>
                          )}
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}
            </div>

            {/* Interactive What-If Simulator */}
            <div className="xl:col-span-5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 flex flex-col gap-3">
              <div>
                <div className="flex items-center gap-1.5 text-xs font-semibold">
                  <Gauge className="h-3.5 w-3.5 text-sky-400" />
                  Interactive Model & Effort What-If Simulator
                </div>
                <p className="text-[11px] text-[var(--text-muted)] mt-0.5">
                  Simulate switching a model+effort you already use to another tier using your real token ratios
                </p>
              </div>

              {modelList.length === 0 || modelOptions.length === 0 ? (
                <div className="text-xs text-[var(--text-muted)] py-6 text-center">
                  No model usage data available in this time range.
                </div>
              ) : (
                <>
                  <div className="space-y-2.5">
                    <label className="block space-y-1">
                      <span className="text-[11px] font-medium text-[var(--text-secondary)]">
                        Replace usage from (your actual logs)
                      </span>
                      <select
                        value={simSourceKey}
                        onChange={(e) => setSimSourceKey(e.target.value)}
                        className="w-full h-8 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-2.5 text-xs text-[var(--text-primary)] focus:outline-none focus:ring-2 focus:ring-sky-500/50"
                      >
                        {modelList.map((m) => (
                          <option key={`${m.source}|${m.modelId}`} value={`${m.source}|${m.modelId}`}>
                            {m.label} ({m.sharePercent.toFixed(0)}% share · {formatUSD(m.estCostUsd)})
                          </option>
                        ))}
                      </select>
                    </label>

                    <label className="block space-y-1">
                      <span className="text-[11px] font-medium text-[var(--text-secondary)]">
                        Switch to Model & Effort
                      </span>
                      <select
                        value={simTargetId}
                        onChange={(e) => setSimTargetId(e.target.value)}
                        className="w-full h-8 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-2.5 text-xs text-[var(--text-primary)] focus:outline-none focus:ring-2 focus:ring-sky-500/50"
                      >
                        {modelOptions.map((o) => (
                          <option key={o.id} value={o.id}>
                            {o.label} (${o.inputRatePerM}/${o.outputRatePerM} per 1M · {o.effortFactor}× effort)
                          </option>
                        ))}
                      </select>
                    </label>

                    <div className="flex items-center justify-between gap-2">
                      <span className="text-[11px] font-medium text-[var(--text-secondary)]">
                        Portion of turns switched
                      </span>
                      <div className="flex items-center gap-0.5 rounded-md bg-[var(--bg-elevated)] p-0.5 border border-[var(--border-subtle)]">
                        {([0.25, 0.5, 1] as const).map((sh) => (
                          <button
                            key={sh}
                            onClick={() => setSimShare(sh)}
                            className={cn(
                              "rounded px-2.5 py-1 text-[11px] font-medium cursor-pointer transition-colors tabular-nums",
                              simShare === sh
                                ? "bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-xs"
                                : "text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                            )}
                          >
                            {Math.round(sh * 100)}%
                          </button>
                        ))}
                      </div>
                    </div>
                  </div>

                  {simResult && (
                    <div className="mt-auto rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)]/70 p-3 space-y-2.5">
                      <div className="flex items-center justify-between gap-2">
                        <Badge tone={simResult.verdict.tone} className="gap-1">
                          {simResult.verdict.tone === "emerald" ? (
                            <CheckCircle2 className="h-3 w-3" />
                          ) : (
                            <AlertTriangle className="h-3 w-3" />
                          )}
                          {simResult.verdict.label}
                        </Badge>
                        <span className="text-xs font-semibold tabular-nums">
                          {simResult.multiplier.toFixed(2)}×{" "}
                          <span className="text-[11px] font-normal text-[var(--text-muted)]">
                            cost/turn
                          </span>
                        </span>
                      </div>

                      <div className="grid grid-cols-3 gap-2 text-center">
                        <div className="rounded-md bg-[var(--bg-surface)] border border-[var(--border-subtle)] p-2">
                          <div className="text-[10px] text-[var(--text-muted)]">Weekly Δ</div>
                          <div
                            className={cn(
                              "text-xs font-bold tabular-nums mt-0.5",
                              simResult.deltaWeeklyUsd <= 0 ? "text-emerald-400" : "text-violet-400"
                            )}
                          >
                            {simResult.deltaWeeklyUsd >= 0 ? "+" : ""}
                            {formatUSD(simResult.deltaWeeklyUsd)}
                          </div>
                        </div>

                        <div className="rounded-md bg-[var(--bg-surface)] border border-[var(--border-subtle)] p-2">
                          <div className="text-[10px] text-[var(--text-muted)]">Avg Weekly</div>
                          <div className="text-xs font-bold tabular-nums mt-0.5">
                            {simResult.baseAvgWeeklyPct.toFixed(0)}% →{" "}
                            <span
                              className={
                                simResult.projAvgWeeklyPct >= 95
                                  ? "text-rose-400"
                                  : simResult.projAvgWeeklyPct >= 80
                                    ? "text-amber-400"
                                    : "text-emerald-400"
                              }
                            >
                              {simResult.projAvgWeeklyPct.toFixed(0)}%
                            </span>
                          </div>
                        </div>

                        <div className="rounded-md bg-[var(--bg-surface)] border border-[var(--border-subtle)] p-2">
                          <div className="text-[10px] text-[var(--text-muted)]">Peak 5h Est.</div>
                          <div className="text-xs font-bold tabular-nums mt-0.5">
                            {simResult.basePeak5hPct.toFixed(0)}% →{" "}
                            <span
                              className={
                                simResult.projPeak5hPct >= 100
                                  ? "text-rose-400"
                                  : simResult.projPeak5hPct >= 80
                                    ? "text-amber-400"
                                    : "text-emerald-400"
                              }
                            >
                              {simResult.projPeak5hPct.toFixed(0)}%
                            </span>
                          </div>
                        </div>
                      </div>

                      <p className="text-[11px] text-[var(--text-secondary)]">
                        {simResult.verdict.detail}
                      </p>
                    </div>
                  )}
                </>
              )}
            </div>
          </div>

          {/* 5-Hour Windows & Weekly Limits Inspector (Click any window to see WHY it filled up) */}
          <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Clock className="h-4 w-4 text-sky-400" />
                <div>
                  <h3 className="text-xs font-semibold">
                    5-Hour Windows & Weekly Limits Inspector
                  </h3>
                  <p className="text-[11px] text-[var(--text-muted)]">
                    Click any 5-hour session or week to inspect exactly which projects, conversations, and models burned that quota
                  </p>
                </div>
              </div>

              <div className="flex items-center gap-2">
                <div className="flex items-center gap-0.5 rounded-lg bg-[var(--bg-elevated)] p-0.5 border border-[var(--border-subtle)]">
                  <button
                    onClick={() => {
                      setWindowTab("5h");
                      setSelectedWindowId(null);
                    }}
                    className={cn(
                      "rounded-md px-2.5 py-1 text-xs font-medium cursor-pointer transition-colors",
                      windowTab === "5h"
                        ? "bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-xs"
                        : "text-[var(--text-secondary)]"
                    )}
                  >
                    5-Hour Windows ({report.windows5h?.length || 0})
                  </button>
                  <button
                    onClick={() => {
                      setWindowTab("weekly");
                      setSelectedWindowId(null);
                    }}
                    className={cn(
                      "rounded-md px-2.5 py-1 text-xs font-medium cursor-pointer transition-colors",
                      windowTab === "weekly"
                        ? "bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-xs"
                        : "text-[var(--text-secondary)]"
                    )}
                  >
                    Weekly Limits ({report.weeks?.length || 0})
                  </button>
                </div>

                <Button
                  size="sm"
                  variant={onlyHeavyWindows ? "primary" : "outline"}
                  onClick={() => setOnlyHeavyWindows((v) => !v)}
                >
                  Only Heavy (≥80%)
                </Button>
              </div>
            </div>

            {displayedWindows.length === 0 ? (
              <div className="text-xs text-[var(--text-muted)] py-8 text-center">
                No {onlyHeavyWindows ? "heavy (≥80%) " : ""}
                {windowTab === "5h" ? "5-hour windows" : "weeks"} found in this range.
              </div>
            ) : (
              <div className="grid grid-cols-1 lg:grid-cols-12 gap-4">
                {/* Left Window List */}
                <div className="lg:col-span-5 max-h-[340px] overflow-y-auto pr-1 space-y-1.5">
                  {displayedWindows.map((w) => {
                    const active = selectedWindow?.id === w.id;
                    return (
                      <button
                        key={w.id}
                        onClick={() => setSelectedWindowId(w.id)}
                        className={cn(
                          "w-full text-left rounded-lg border p-2.5 transition-colors cursor-pointer space-y-1.5",
                          active
                            ? "border-sky-500/60 bg-sky-500/10"
                            : "border-[var(--border-subtle)] bg-[var(--bg-canvas)]/50 hover:bg-[var(--bg-elevated)]"
                        )}
                      >
                        <div className="flex items-center justify-between gap-2">
                          <span className="text-xs font-medium truncate">{w.label}</span>
                          <div className="flex items-center gap-1.5 shrink-0 tabular-nums">
                            {w.hitCap ? (
                              <Badge tone="rose">CAP</Badge>
                            ) : w.hitWarning ? (
                              <Badge tone="amber">≥80%</Badge>
                            ) : null}
                            <span className="text-xs font-semibold">
                              {w.budgetPercent.toFixed(0)}%
                            </span>
                          </div>
                        </div>
                        <div className="h-1.5 rounded-full bg-[var(--bg-elevated)] overflow-hidden">
                          <div
                            className={cn("h-full rounded-full", quotaBarClass(w.budgetPercent))}
                            style={{ width: `${Math.min(100, Math.max(2, w.budgetPercent))}%` }}
                          />
                        </div>
                        <div className="flex items-center justify-between text-[11px] text-[var(--text-muted)] tabular-nums">
                          <span>
                            {formatUSD(w.estCostUsd)} · {formatNumber(w.turns)} turns
                          </span>
                          <span>
                            {formatTokens(w.inputTokens)} in · {formatTokens(w.outputTokens)} out
                          </span>
                        </div>
                      </button>
                    );
                  })}
                </div>

                {/* Right Window Drill-Down */}
                <div className="lg:col-span-7 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)]/50 p-3.5 space-y-3">
                  {selectedWindow ? (
                    <>
                      <div className="flex flex-wrap items-center justify-between gap-2 pb-2 border-b border-[var(--border-subtle)]">
                        <div>
                          <div className="text-xs font-semibold flex items-center gap-2">
                            <span>{selectedWindow.label}</span>
                            <Badge tone={quotaTone(selectedWindow.budgetPercent)}>
                              {selectedWindow.budgetPercent.toFixed(0)}% of{" "}
                              {windowTab === "5h" ? "5h cap" : "weekly cap"}
                            </Badge>
                          </div>
                          <div className="text-[11px] text-[var(--text-secondary)] tabular-nums mt-0.5">
                            {formatUSD(selectedWindow.estCostUsd)} · {formatNumber(selectedWindow.turns)} turns ·{" "}
                            {formatTokens(selectedWindow.inputTokens)} fresh in ·{" "}
                            {formatTokens(selectedWindow.outputTokens)} out ·{" "}
                            {formatTokens(selectedWindow.cacheReadTokens)} cache read
                          </div>
                        </div>
                      </div>

                      <div className="space-y-2">
                        <div className="text-[11px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                          Why this {windowTab === "5h" ? "5-hour window" : "week"} filled up
                        </div>
                        {(selectedWindow.topDrivers || []).length === 0 ? (
                          <div className="text-xs text-[var(--text-muted)] py-4 text-center">
                            No driver breakdown available.
                          </div>
                        ) : (
                          <div className="space-y-2 max-h-[230px] overflow-y-auto pr-1">
                            {(selectedWindow.topDrivers || []).map((drv, idx) => {
                              const localProj = findLocalProject(drv.projectPath, drv.projectName);
                              return (
                                <div
                                  key={`${drv.conversationId}-${drv.model}-${idx}`}
                                  className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-2.5 space-y-1.5"
                                >
                                  <div className="flex items-center justify-between gap-2">
                                    <div className="min-w-0 flex items-center gap-1.5">
                                      <span className="text-[10px] font-mono text-[var(--text-muted)]">
                                        #{idx + 1}
                                      </span>
                                      {localProj ? (
                                        <button
                                          onClick={() => onOpenDrawer(localProj, "overview")}
                                          className="text-xs font-semibold text-sky-400 hover:underline cursor-pointer shrink-0"
                                        >
                                          {drv.projectName}
                                        </button>
                                      ) : (
                                        <span className="text-xs font-semibold shrink-0">
                                          {drv.projectName}
                                        </span>
                                      )}
                                      <span className="text-xs text-[var(--text-secondary)] truncate">
                                        — {drv.title}
                                      </span>
                                    </div>
                                    <div className="flex items-center gap-1.5 shrink-0 tabular-nums">
                                      <span className="text-xs font-bold">
                                        {formatUSD(drv.estCostUsd)}
                                      </span>
                                      <Badge tone="violet">{drv.sharePercent.toFixed(0)}%</Badge>
                                    </div>
                                  </div>
                                  <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] text-[var(--text-muted)] tabular-nums">
                                    <div className="flex items-center gap-1.5">
                                      <Badge tone="neutral">{drv.model}</Badge>
                                      <span>{formatNumber(drv.turns)} turns</span>
                                    </div>
                                    <span>
                                      {formatTokens(drv.inputTokens)} in ·{" "}
                                      {formatTokens(drv.outputTokens)} out
                                    </span>
                                  </div>
                                  <div className="h-1 rounded-full bg-[var(--bg-elevated)] overflow-hidden">
                                    <div
                                      className="h-full rounded-full bg-violet-500"
                                      style={{ width: `${Math.min(100, drv.sharePercent)}%` }}
                                    />
                                  </div>
                                </div>
                              );
                            })}
                          </div>
                        )}
                      </div>
                    </>
                  ) : null}
                </div>
              </div>
            )}
          </div>

          {/* Projects Breakdown + Models & Effort Breakdown */}
          <div className="grid grid-cols-1 xl:grid-cols-2 gap-4">
            {/* Projects Breakdown */}
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 space-y-3">
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-1.5 text-xs font-semibold">
                  <FolderOpen className="h-3.5 w-3.5 text-sky-400" />
                  Token Usage by Project ({projList.length})
                </div>
                <span className="text-[11px] text-[var(--text-muted)]">
                  Click local project to open details
                </span>
              </div>

              {projList.length === 0 ? (
                <div className="text-xs text-[var(--text-muted)] py-8 text-center">
                  No project token usage recorded in this period.
                </div>
              ) : (
                <div className="space-y-2.5 max-h-[380px] overflow-y-auto pr-1">
                  {projList.map((p) => {
                    const localProj = findLocalProject(p.projectPath, p.projectName);
                    return (
                      <div
                        key={`${p.projectPath || p.projectName}`}
                        className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)]/40 p-2.5 space-y-1.5"
                      >
                        <div className="flex items-center justify-between gap-2">
                          <div className="flex items-center gap-2 min-w-0">
                            <span
                              className="h-2.5 w-2.5 rounded-full shrink-0"
                              style={{ backgroundColor: p.color || "#8b5cf6" }}
                            />
                            {localProj ? (
                              <button
                                onClick={() => onOpenDrawer(localProj, "overview")}
                                className="text-xs font-semibold text-sky-400 hover:underline truncate cursor-pointer"
                              >
                                {p.projectName}
                              </button>
                            ) : (
                              <span className="text-xs font-semibold truncate">{p.projectName}</span>
                            )}
                            {!localProj && <Badge tone="neutral">External / Global</Badge>}
                            <Badge tone="neutral">{p.topModel}</Badge>
                          </div>
                          <div className="flex items-center gap-2 shrink-0 tabular-nums text-xs">
                            <span className="font-bold">{formatUSD(p.estCostUsd)}</span>
                            <span className="text-[11px] text-[var(--text-muted)] w-9 text-right">
                              {p.sharePercent.toFixed(0)}%
                            </span>
                          </div>
                        </div>

                        <div className="h-1.5 rounded-full bg-[var(--bg-elevated)] overflow-hidden">
                          <div
                            className="h-full rounded-full"
                            style={{
                              width: `${Math.min(100, Math.max(2, p.sharePercent))}%`,
                              backgroundColor: p.color || "#8b5cf6",
                            }}
                          />
                        </div>

                        <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] text-[var(--text-muted)] tabular-nums">
                          <span>
                            {formatNumber(p.conversations)} chats · {formatNumber(p.turns)} turns ·{" "}
                            {formatRelativeTime(p.lastActive)}
                          </span>
                          <span>
                            {formatTokens(p.inputTokens)} in · {formatTokens(p.outputTokens)} out ·{" "}
                            {formatTokens(p.cacheReadTokens)} cache ({p.cacheHitPercent.toFixed(0)}%)
                          </span>
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}
            </div>

            {/* Models & Effort Breakdown */}
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 space-y-3">
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-1.5 text-xs font-semibold">
                  <Layers className="h-3.5 w-3.5 text-violet-400" />
                  Models & Effort Breakdown ({modelList.length})
                </div>
                <span className="text-[11px] text-[var(--text-muted)]">
                  Weighted by API-equivalent token rates
                </span>
              </div>

              {modelList.length === 0 ? (
                <div className="text-xs text-[var(--text-muted)] py-8 text-center">
                  No model usage recorded in this period.
                </div>
              ) : (
                <div className="space-y-2.5 max-h-[380px] overflow-y-auto pr-1">
                  {modelList.map((m) => (
                    <div
                      key={`${m.source}|${m.modelId}`}
                      className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)]/40 p-2.5 space-y-1.5"
                    >
                      <div className="flex items-center justify-between gap-2">
                        <div className="flex items-center gap-1.5 min-w-0 flex-wrap">
                          <span className="text-xs font-semibold truncate">{m.label}</span>
                          <Badge tone={m.source === "gemini-cli" ? "sky" : "violet"}>
                            {m.source === "gemini-cli" ? "Gemini CLI" : "Antigravity"}
                          </Badge>
                        </div>
                        <div className="flex items-center gap-2 shrink-0 tabular-nums text-xs">
                          <span className="font-bold">{formatUSD(m.estCostUsd)}</span>
                          <span className="text-[11px] text-[var(--text-muted)] w-9 text-right">
                            {m.sharePercent.toFixed(0)}%
                          </span>
                        </div>
                      </div>

                      <div className="h-1.5 rounded-full bg-[var(--bg-elevated)] overflow-hidden">
                        <div
                          className="h-full rounded-full bg-violet-500"
                          style={{ width: `${Math.min(100, Math.max(2, m.sharePercent))}%` }}
                        />
                      </div>

                      <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] text-[var(--text-muted)] tabular-nums">
                        <span>
                          {formatNumber(m.turns)} turns · ~{formatTokens(m.avgOutputPerTurn)} out/turn
                        </span>
                        <span>
                          {formatTokens(m.inputTokens)} in · {formatTokens(m.outputTokens)} out ·{" "}
                          {formatTokens(m.cacheReadTokens)} cache
                        </span>
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </div>

          {/* Daily Trend Bar Chart + Top Heaviest Conversations */}
          <div className="grid grid-cols-1 xl:grid-cols-12 gap-4">
            {/* Daily Bar Chart (strict baseline separation, zero layout shift) */}
            <div className="xl:col-span-5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 flex flex-col gap-3">
              <div className="flex items-center justify-between gap-2 min-h-[20px]">
                <div className="flex items-center gap-1.5 text-xs font-semibold">
                  <BarChart3 className="h-3.5 w-3.5 text-emerald-500" />
                  Daily Quota Spend
                </div>
                <div className="text-[11px] text-[var(--text-secondary)] tabular-nums truncate">
                  {hoveredDaily
                    ? `${hoveredDaily.date}: ${formatUSD(hoveredDaily.estCostUsd)} · ${formatNumber(hoveredDaily.turns)} turns · ${formatTokens(hoveredDaily.inputTokens + hoveredDaily.outputTokens)} tok`
                    : `${dailySlice.length} active day(s)`}
                </div>
              </div>

              {dailySlice.length === 0 ? (
                <div className="flex-1 flex items-center justify-center text-xs text-[var(--text-muted)] py-8">
                  No daily usage data in this period.
                </div>
              ) : (
                <div
                  className="flex-1 flex flex-col justify-end min-h-[180px]"
                  onMouseLeave={() => setHoveredDaily(null)}
                >
                  {/* Bars Row */}
                  <div
                    className="flex-1 flex items-end gap-1 border-b border-[var(--border-subtle)] pb-1"
                    style={{ minHeight: 140 }}
                  >
                    {dailySlice.map((d) => {
                      const pct = Math.max(4, Math.round((d.estCostUsd / maxDailyUsd) * 100));
                      const isHigh = d.estCostUsd >= report.budget5hUsd;
                      return (
                        <div
                          key={d.date}
                          onMouseEnter={() => setHoveredDaily(d)}
                          className="flex-1 h-full flex items-end justify-center cursor-pointer group"
                        >
                          <div
                            className={cn(
                              "w-full max-w-[22px] rounded-t transition-opacity",
                              isHigh
                                ? "bg-rose-500/85 group-hover:bg-rose-400"
                                : "bg-violet-500/80 group-hover:bg-violet-400"
                            )}
                            style={{ height: `${pct}%` }}
                          />
                        </div>
                      );
                    })}
                  </div>
                  {/* Separate Labels Row below border-b so every bar rests on exact same baseline */}
                  <div className="flex items-center gap-1 pt-1">
                    {dailySlice.map((d, idx) => {
                      const step = Math.max(1, Math.ceil(dailySlice.length / 6));
                      const showLabel = idx === 0 || idx === dailySlice.length - 1 || idx % step === 0;
                      return (
                        <div
                          key={d.date}
                          className="flex-1 text-center text-[9px] text-[var(--text-muted)] tabular-nums truncate"
                        >
                          {showLabel ? d.date.slice(5) : ""}
                        </div>
                      );
                    })}
                  </div>
                </div>
              )}
            </div>

            {/* Top Heaviest Conversations */}
            <div className="xl:col-span-7 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 space-y-3">
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-1.5 text-xs font-semibold">
                  <MessageSquare className="h-3.5 w-3.5 text-amber-500" />
                  Heaviest Conversations (Top {topConvs.length})
                </div>
                <span className="text-[11px] text-[var(--text-muted)]">
                  Watch high cache-read threads for `/compact` opportunities
                </span>
              </div>

              {topConvs.length === 0 ? (
                <div className="text-xs text-[var(--text-muted)] py-8 text-center">
                  No conversations found in this range.
                </div>
              ) : (
                <div className="space-y-1.5 max-h-[260px] overflow-y-auto pr-1">
                  {topConvs.map((c) => {
                    const localProj = findLocalProject(c.projectPath, c.projectName);
                    return (
                      <div
                        key={c.conversationId}
                        className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)]/40 px-3 py-2 flex items-center justify-between gap-3"
                      >
                        <div className="min-w-0 space-y-0.5">
                          <div className="flex items-center gap-1.5 min-w-0">
                            <span className="text-xs font-medium truncate">{c.title}</span>
                            {c.isSubagent && <Badge tone="neutral">subagent</Badge>}
                          </div>
                          <div className="flex flex-wrap items-center gap-1.5 text-[11px] text-[var(--text-muted)] tabular-nums">
                            {localProj ? (
                              <button
                                onClick={() => onOpenDrawer(localProj, "overview")}
                                className="text-sky-400 hover:underline font-medium cursor-pointer"
                              >
                                {c.projectName}
                              </button>
                            ) : (
                              <span className="font-medium text-[var(--text-secondary)]">
                                {c.projectName}
                              </span>
                            )}
                            <span>·</span>
                            <span>{c.topModel}</span>
                            <span>·</span>
                            <span>{formatNumber(c.turns)} turns</span>
                            <span>·</span>
                            <span>{formatRelativeTime(c.lastActive)}</span>
                          </div>
                        </div>

                        <div className="text-right shrink-0 tabular-nums">
                          <div className="text-xs font-bold">{formatUSD(c.estCostUsd)}</div>
                          <div className="text-[10px] text-[var(--text-muted)]">
                            {formatTokens(c.inputTokens)} in · {formatTokens(c.outputTokens)} out ·{" "}
                            {formatTokens(c.cacheReadTokens)} cache
                          </div>
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}
            </div>
          </div>
        </>
      ) : null}
    </div>
  );
}
