import { useCallback, useEffect, useMemo, useState } from "react";
import {
  AlertTriangle,
  ArrowRight,
  BarChart3,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Clock,
  Cpu,
  Flame,
  FolderOpen,
  Gauge,
  HardDrive,
  Layers,
  Lightbulb,
  MessageSquare,
  RefreshCw,
  Sliders,
  Sparkles,
  TrendingUp,
  Wallet,
  Zap,
} from "lucide-react";
import {
  GetAIUsageReport,
  SyncAIQuotaLive,
  UpdateAIQuotaBudgets,
  UpdateAISubscription,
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

const EFFORT_BAR_COLORS: Record<string, string> = {
  xhigh: "bg-rose-500",
  high: "bg-violet-500",
  medium: "bg-sky-500",
  low: "bg-emerald-500",
  default: "bg-zinc-500",
};

const EFFORT_DOT_COLORS: Record<string, string> = {
  xhigh: "bg-rose-500",
  high: "bg-violet-500",
  medium: "bg-sky-500",
  low: "bg-emerald-500",
  default: "bg-zinc-500",
};

function orchestratorItemColor(family: string, effort: string): string {
  const f = (family || "").toLowerCase();
  const e = (effort || "default").toLowerCase();
  if (f.includes("helium")) {
    if (e === "xhigh") return "bg-cyan-500";
    if (e === "high") return "bg-sky-500";
    if (e === "medium") return "bg-sky-400";
    if (e === "low") return "bg-sky-300";
    return "bg-sky-500";
  }
  if (f.includes("hydrogen")) {
    if (e === "xhigh") return "bg-teal-500";
    if (e === "high") return "bg-emerald-500";
    if (e === "medium") return "bg-emerald-400";
    if (e === "low") return "bg-emerald-300";
    return "bg-emerald-500";
  }
  if (f.includes("neon")) {
    if (e === "xhigh") return "bg-rose-500";
    if (e === "high") return "bg-violet-500";
    if (e === "medium") return "bg-indigo-400";
    if (e === "low") return "bg-purple-300";
    return "bg-violet-500";
  }
  if (f.includes("carbon")) {
    if (e === "xhigh") return "bg-fuchsia-600";
    if (e === "high") return "bg-fuchsia-500";
    if (e === "medium") return "bg-pink-400";
    if (e === "low") return "bg-pink-300";
    return "bg-fuchsia-500";
  }
  if (f.includes("flash")) {
    return e === "high" || e === "xhigh" ? "bg-amber-500" : "bg-amber-400";
  }
  return EFFORT_BAR_COLORS[e] || "bg-zinc-500";
}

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
  const d = Math.floor(mins / (60 * 24));
  const h = Math.floor((mins % (60 * 24)) / 60);
  const m = mins % 60;
  if (d > 0) return `${d}d ${h}h`;
  if (h <= 0) return `${m}m`;
  if (m <= 0) return `${h}h`;
  return `${h}h ${m}m`;
}

function formatCurrency(val: number, currency: string): string {
  const safe = Number.isFinite(val) ? val : 0;
  if (currency === "PLN") return `${safe.toFixed(2).replace(".", ",")} zł`;
  if (currency === "EUR") return `€${safe.toFixed(2)}`;
  return `$${safe.toFixed(2)}`;
}

export function AIUsageView({
  projects,
  onOpenDrawer,
  onConfigUpdated,
  onNotify,
}: AIUsageViewProps) {
  const [days, setDays] = useState<7 | 30 | 90 | 0>(30);
  const [sourceFilter, setSourceFilter] = useState<"all" | "antigravity" | "local-ai">("all");
  const [report, setReport] = useState<types.AIUsageReport | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  // Calibration & Plan panel state
  const [showCalibrate, setShowCalibrate] = useState(false);
  const [presetInput, setPresetInput] = useState("pro");
  const [budget5hInput, setBudget5hInput] = useState("25");
  const [budgetWeeklyInput, setBudgetWeeklyInput] = useState("160");
  const [syncWindowType, setSyncWindowType] = useState<"5h" | "weekly">("5h");
  const [syncPctLeft, setSyncPctLeft] = useState("");
  const [syncResetH, setSyncResetH] = useState("");
  const [syncResetM, setSyncResetM] = useState("");

  // Subscription ROI inputs
  const [subLabel, setSubLabel] = useState("Google AI Pro (Student)");
  const [subPrice, setSubPrice] = useState("23.99");
  const [subCurrency, setSubCurrency] = useState("PLN");
  const [fxRate, setFxRate] = useState("4.00");
  const [savingCal, setSavingCal] = useState(false);

  // Expanded model family rows & Orchestrator breakdown
  const [expandedFamilies, setExpandedFamilies] = useState<Record<string, boolean>>({});
  const [orchExpanded, setOrchExpanded] = useState(false);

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
      setBudget5hInput(String(res.budget5hUsd || 25));
      setBudgetWeeklyInput(String(res.budgetWeeklyUsd || 160));
      if (res.roi) {
        setSubLabel(res.roi.planLabel || "Google AI Pro (Student)");
        setSubPrice(String(res.roi.monthlyPrice || 23.99));
        setSubCurrency(res.roi.currency || "PLN");
        setFxRate(String(res.roi.exchangeRateToUsd || 4.0));
      }
    } catch (err) {
      setError(String(err));
    } finally {
      setLoading(false);
    }
  }, [days, sourceFilter]);

  useEffect(() => {
    loadReport();
  }, [loadReport]);

  useEffect(() => {
    if (!report) return;
    const models = (Array.isArray(report.models) ? report.models : []).filter(
      (m) => m.source === "antigravity"
    );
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
        options.find((o) => topModel && o.label !== topModel.label && o.id === "gemini-4-neon-high") ||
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

  const simResult = useMemo(() => {
    if (!report) return null;
    const models = (Array.isArray(report.models) ? report.models : []).filter(
      (m) => m.source === "antigravity"
    );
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

    const budgetWeekly = Math.max(1, report.budgetWeeklyUsd || 160);
    const budget5h = Math.max(1, report.budget5hUsd || 25);

    const baseAvgWeeklyPct = (report.avgWeeklyUsd / budgetWeekly) * 100;
    const projAvgWeeklyUsd = Math.max(0, report.avgWeeklyUsd + deltaWeeklyUsd);
    const projAvgWeeklyPct = (projAvgWeeklyUsd / budgetWeekly) * 100;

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
        detail: "Would regularly push your weekly quota past 95%. Consider switching 25–50% or using Orchestrator.",
      };
    } else if (projPeak5hPct > 100) {
      verdict = {
        label: "Fits weekly, tight on 5h bursts",
        tone: "amber",
        detail: "Weekly average stays safe, but long coding sprints may fill the 5-hour cycle.",
      };
    } else {
      verdict = {
        label: "Fits comfortably within limits",
        tone: "emerald",
        detail: "Both your average weekly usage and peak 5-hour bursts stay within your quota.",
      };
    }

    return {
      src,
      dst,
      multiplier,
      deltaWeeklyUsd,
      baseAvgWeeklyPct,
      projAvgWeeklyPct,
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

  const handleSyncLive = async () => {
    const pctLeft = parseFloat(syncPctLeft);
    if (!Number.isFinite(pctLeft) || pctLeft < 0 || pctLeft > 100) {
      onNotify("Enter % left between 0 and 100 (e.g. 88 or 69)", "error");
      return;
    }
    const rh = parseInt(syncResetH || "0", 10) || 0;
    const rm = parseInt(syncResetM || "0", 10) || 0;
    setSavingCal(true);
    try {
      const cfg = await SyncAIQuotaLive(syncWindowType, pctLeft, rh, rm);
      onConfigUpdated(cfg);
      setSyncPctLeft("");
      setSyncResetH("");
      setSyncResetM("");
      await loadReport();
      onNotify(
        `Synced ${syncWindowType === "5h" ? "5-hour" : "weekly"} cycle from Antigravity (${pctLeft}% left)`,
        "success"
      );
    } catch (err) {
      onNotify(String(err), "error");
    } finally {
      setSavingCal(false);
    }
  };

  const handleSaveSubscription = async () => {
    const price = parseFloat(subPrice.replace(",", "."));
    const fx = parseFloat(fxRate.replace(",", "."));
    if (!Number.isFinite(price) || price <= 0 || !Number.isFinite(fx) || fx <= 0) {
      onNotify("Enter valid positive price and FX rate", "error");
      return;
    }
    setSavingCal(true);
    try {
      const cfg = await UpdateAISubscription(subLabel, price, subCurrency, fx);
      onConfigUpdated(cfg);
      await loadReport();
      onNotify("Saved subscription plan for ROI tracking", "success");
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
    const models = (Array.isArray(report.models) ? report.models : []).filter(
      (m) => m.source === "antigravity"
    );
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

  const familyList = Array.isArray(report?.modelFamilies) ? report!.modelFamilies : [];
  const maxFamilyUsd = useMemo(
    () => Math.max(0.01, ...familyList.map((f) => f.estCostUsd || 0)),
    [familyList]
  );

  const cur5h = report?.current5h;
  const curWeek = report?.currentWeek;
  const cur5hDrivers = Array.isArray(cur5h?.topDrivers) ? cur5h!.topDrivers : [];
  const recs = Array.isArray(report?.recommendations) ? report!.recommendations : [];
  const projList = Array.isArray(report?.projects) ? report!.projects : [];
  const modelList = (Array.isArray(report?.models) ? report!.models : []).filter(
    (m) => m.source === "antigravity"
  );
  const modelOptions = Array.isArray(report?.modelOptions) ? report!.modelOptions : [];
  const topConvs = Array.isArray(report?.topConversations) ? report!.topConversations : [];
  const orch = report?.orchestrator;
  const localAI = report?.localAi;
  const roi = report?.roi;

  const toggleFamilyExpand = (key: string) => {
    setExpandedFamilies((prev) => ({ ...prev, [key]: !prev[key] }));
  };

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
                Antigravity cloud logs (with Orchestrator & compaction detection) + Local AI (OpenCode / local Claude)
              </p>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <div className="flex items-center gap-0.5 rounded-lg bg-[var(--bg-elevated)] p-0.5 border border-[var(--border-subtle)]">
              {(
                [
                  { id: "all", label: "All Sources" },
                  { id: "antigravity", label: "Antigravity" },
                  { id: "local-ai", label: "Local AI" },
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
              Calibrate & Plan
            </Button>

            <Button size="sm" onClick={loadReport} disabled={loading}>
              <RefreshCw className={cn("h-3.5 w-3.5", loading && "animate-spin")} />
              Refresh
            </Button>
          </div>
        </div>

        {/* Collapsible Quota Calibration & Subscription Panel */}
        {showCalibrate && (
          <div className="rounded-lg border border-violet-500/30 bg-violet-500/5 p-3.5 space-y-3">
            <div className="grid grid-cols-1 lg:grid-cols-3 gap-3">
              {/* Presets & Manual USD */}
              <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3 space-y-2.5">
                <div className="text-[11px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                  Quota Budgets (API-Eq. USD)
                </div>
                <div className="flex flex-wrap gap-1.5">
                  <Button
                    size="sm"
                    variant={presetInput === "pro" ? "primary" : "outline"}
                    disabled={savingCal}
                    onClick={() => handleSaveBudgets("pro", 25, 160)}
                  >
                    AI Pro ($25 / $160)
                  </Button>
                  <Button
                    size="sm"
                    variant={presetInput === "ultra" ? "primary" : "outline"}
                    disabled={savingCal}
                    onClick={() => handleSaveBudgets("ultra", 125, 800)}
                  >
                    AI Ultra ($125 / $800)
                  </Button>
                </div>
                <div className="flex flex-wrap items-end gap-2">
                  <label className="space-y-1 text-[11px] text-[var(--text-secondary)]">
                    <span>5h Cap ($)</span>
                    <Input
                      type="number"
                      min="1"
                      value={budget5hInput}
                      onChange={(e) => {
                        setBudget5hInput(e.target.value);
                        setPresetInput("custom");
                      }}
                      className="w-24"
                    />
                  </label>
                  <label className="space-y-1 text-[11px] text-[var(--text-secondary)]">
                    <span>Weekly ($)</span>
                    <Input
                      type="number"
                      min="1"
                      value={budgetWeeklyInput}
                      onChange={(e) => {
                        setBudgetWeeklyInput(e.target.value);
                        setPresetInput("custom");
                      }}
                      className="w-24"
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
                        onNotify("Budgets must be positive", "error");
                        return;
                      }
                      handleSaveBudgets("custom", b5, bw);
                    }}
                  >
                    Save
                  </Button>
                </div>
              </div>

              {/* Sync from Antigravity Usage Popover */}
              <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3 space-y-2.5">
                <div className="text-[11px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                  Sync From Antigravity Popover
                </div>
                <div className="flex items-center gap-1 rounded-md bg-[var(--bg-elevated)] p-0.5 border border-[var(--border-subtle)] w-fit">
                  {(
                    [
                      { id: "5h", label: "5h limit" },
                      { id: "weekly", label: "Weekly limit" },
                    ] as const
                  ).map((t) => (
                    <button
                      key={t.id}
                      onClick={() => setSyncWindowType(t.id)}
                      className={cn(
                        "rounded px-2 py-1 text-[11px] font-medium cursor-pointer",
                        syncWindowType === t.id
                          ? "bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-xs"
                          : "text-[var(--text-secondary)]"
                      )}
                    >
                      {t.label}
                    </button>
                  ))}
                </div>
                <div className="flex flex-wrap items-end gap-2">
                  <label className="space-y-1 text-[11px] text-[var(--text-secondary)]">
                    <span>% left</span>
                    <Input
                      type="number"
                      min="0"
                      max="100"
                      placeholder={syncWindowType === "5h" ? "88" : "69"}
                      value={syncPctLeft}
                      onChange={(e) => setSyncPctLeft(e.target.value)}
                      className="w-20"
                    />
                  </label>
                  <label className="space-y-1 text-[11px] text-[var(--text-secondary)]">
                    <span>Resets (h)</span>
                    <Input
                      type="number"
                      min="0"
                      max="168"
                      placeholder={syncWindowType === "5h" ? "4" : "20"}
                      value={syncResetH}
                      onChange={(e) => setSyncResetH(e.target.value)}
                      className="w-16"
                    />
                  </label>
                  <label className="space-y-1 text-[11px] text-[var(--text-secondary)]">
                    <span>(m)</span>
                    <Input
                      type="number"
                      min="0"
                      max="59"
                      placeholder={syncWindowType === "5h" ? "52" : "26"}
                      value={syncResetM}
                      onChange={(e) => setSyncResetM(e.target.value)}
                      className="w-16"
                    />
                  </label>
                  <Button size="sm" variant="primary" disabled={savingCal} onClick={handleSyncLive}>
                    Sync
                  </Button>
                </div>
              </div>

              {/* Subscription Plan & ROI */}
              <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3 space-y-2.5">
                <div className="text-[11px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                  Subscription Plan (ROI)
                </div>
                <Input
                  value={subLabel}
                  onChange={(e) => setSubLabel(e.target.value)}
                  placeholder="Google AI Pro (Student)"
                  className="h-8 text-xs"
                />
                <div className="flex flex-wrap items-end gap-2">
                  <label className="space-y-1 text-[11px] text-[var(--text-secondary)]">
                    <span>Price / mo</span>
                    <Input
                      type="number"
                      step="0.01"
                      value={subPrice}
                      onChange={(e) => setSubPrice(e.target.value)}
                      className="w-24"
                    />
                  </label>
                  <label className="space-y-1 text-[11px] text-[var(--text-secondary)]">
                    <span>Curr.</span>
                    <select
                      value={subCurrency}
                      onChange={(e) => {
                        const c = e.target.value;
                        setSubCurrency(c);
                        if (c === "USD") setFxRate("1.0");
                        else if (c === "EUR") setFxRate("0.92");
                        else setFxRate("4.0");
                      }}
                      className="h-8 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-2 text-xs"
                    >
                      <option value="PLN">PLN</option>
                      <option value="USD">USD</option>
                      <option value="EUR">EUR</option>
                    </select>
                  </label>
                  <label className="space-y-1 text-[11px] text-[var(--text-secondary)]">
                    <span>per $1</span>
                    <Input
                      type="number"
                      step="0.01"
                      value={fxRate}
                      onChange={(e) => setFxRate(e.target.value)}
                      className="w-20"
                    />
                  </label>
                  <Button size="sm" variant="primary" disabled={savingCal} onClick={handleSaveSubscription}>
                    Save
                  </Button>
                </div>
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
          Scanning Antigravity transcripts & Local AI logs...
        </div>
      ) : report ? (
        <>
          {/* Subscription Value / ROI Highlight Strip */}
          {roi && (
            <div className="rounded-xl border border-emerald-500/30 bg-gradient-to-r from-emerald-500/10 via-sky-500/5 to-violet-500/10 p-4 flex flex-wrap items-center justify-between gap-4">
              <div className="flex items-center gap-3">
                <div className="h-10 w-10 rounded-xl bg-emerald-500/15 border border-emerald-500/30 flex items-center justify-center shrink-0">
                  <Wallet className="h-5 w-5 text-emerald-400" />
                </div>
                <div>
                  <div className="flex items-center gap-2 flex-wrap">
                    <span className="text-xs font-semibold">{roi.planLabel}</span>
                    <Badge tone="neutral">
                      {formatCurrency(roi.monthlyPrice, roi.currency)} / mo (~{formatUSD(roi.monthlyPriceUsd)})
                    </Badge>
                  </div>
                  <div className="text-[11px] text-[var(--text-secondary)] mt-0.5 tabular-nums">
                    Last 30d Antigravity API-eq. value:{" "}
                    <strong className="text-[var(--text-primary)]">{formatUSD(roi.antigravity30dUsd)}</strong>{" "}
                    (≈ {formatCurrency(roi.antigravity30dLocal, roi.currency)})
                    {roi.localAi30dUsd > 0 && (
                      <>
                        {" "}· Local AI saved:{" "}
                        <strong className="text-emerald-400">{formatUSD(roi.localAi30dUsd)}</strong>{" "}
                        (≈ {formatCurrency(roi.localAi30dLocal, roi.currency)})
                      </>
                    )}
                  </div>
                </div>
              </div>

              <div className="flex items-center gap-3">
                <div className="text-right tabular-nums">
                  <div className="text-[10px] uppercase tracking-wider text-[var(--text-muted)]">
                    30-Day Subscription ROI
                  </div>
                  <div className="text-2xl font-bold text-emerald-400 leading-tight">
                    {roi.valueMultiplier.toFixed(1)}× value
                  </div>
                  {roi.localAi30dUsd > 0 && (
                    <div className="text-[10px] text-[var(--text-secondary)]">
                      {roi.combinedMultiplier.toFixed(1)}× incl. Local AI
                    </div>
                  )}
                </div>
                <Button size="sm" variant="outline" onClick={() => setShowCalibrate(true)}>
                  Edit Plan
                </Button>
              </div>
            </div>
          )}

          {/* Summary KPI Row */}
          <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3.5">
              <div className="text-[11px] text-[var(--text-muted)]">
                API-Eq. Value ({days === 0 ? "All Time" : `Last ${days}d`})
              </div>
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
                  / {report.total5hWindows} 5h cycles
                </span>
              </div>
              <div className="text-[11px] text-[var(--text-secondary)] tabular-nums mt-0.5">
                {report.heavy5hWindows} near-cap (≥80%) · {report.cappedWeeks}/{report.totalWeeks} wks capped
              </div>
            </div>
          </div>

          {/* Live 5-Hour & Weekly Quota Gauges */}
          <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 flex flex-col gap-3">
              <div className="flex items-start justify-between gap-2">
                <div>
                  <div className="flex items-center gap-1.5 text-xs font-semibold">
                    <Zap className="h-3.5 w-3.5 text-amber-500" />
                    Active 5-Hour Cycle
                    {cur5h?.cycleSynced && <Badge tone="sky">Synced</Badge>}
                  </div>
                  <div className="text-[11px] text-[var(--text-muted)] mt-0.5">
                    {cur5h?.resetInMinutes && cur5h.resetInMinutes > 0
                      ? `Resets in ${formatMinutesShort(cur5h.resetInMinutes)}`
                      : "Fresh cycle — starts on next turn"}
                  </div>
                </div>
                {cur5h && (
                  <Badge tone={quotaTone(cur5h.budgetPercent)} className="text-xs font-semibold tabular-nums">
                    {Math.max(0, 100 - cur5h.budgetPercent).toFixed(0)}% left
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
                  </div>

                  <div className="flex-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)]/60 p-3 space-y-2">
                    <div className="flex items-center justify-between">
                      <span className="text-[11px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                        Top Drivers in Active Cycle
                      </span>
                      {cur5hDrivers.length === 0 && (report.windows5h?.length || 0) > 0 && (
                        <button
                          onClick={handleJumpToPeak5h}
                          className="text-[11px] text-sky-400 hover:underline cursor-pointer"
                        >
                          Inspect Peak 5h Cycle ↓
                        </button>
                      )}
                    </div>
                    {cur5hDrivers.length === 0 ? (
                      <div className="text-xs text-[var(--text-muted)] py-3 text-center">
                        No cloud turns in the active 5-hour cycle — 100% available.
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
                                ) : d.projectName === "General Chat" ? (
                                  <span
                                    title="General non-project conversation"
                                    className="inline-flex items-center gap-1 rounded bg-[var(--bg-elevated)] border border-[var(--border-subtle)] px-1.5 py-0.5 text-[10px] font-medium text-[var(--text-secondary)] shrink-0"
                                  >
                                    <MessageSquare className="h-2.5 w-2.5 shrink-0 opacity-75" />
                                    <span>General Chat</span>
                                  </span>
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

            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 flex flex-col gap-3">
              <div className="flex items-start justify-between gap-2">
                <div>
                  <div className="flex items-center gap-1.5 text-xs font-semibold">
                    <Flame className="h-3.5 w-3.5 text-violet-500" />
                    {curWeek?.label || "Weekly Limit"}
                    {curWeek?.cycleSynced && <Badge tone="sky">Synced</Badge>}
                  </div>
                  <div className="text-[11px] text-[var(--text-muted)] mt-0.5">
                    {curWeek?.resetInMinutes && curWeek.resetInMinutes > 0
                      ? `Resets in ${formatMinutesShort(curWeek.resetInMinutes)}`
                      : "Rolling 7-day estimate — sync exact reset time in Calibrate & Plan"}
                  </div>
                </div>
                {curWeek && (
                  <Badge tone={quotaTone(curWeek.budgetPercent)} className="text-xs font-semibold tabular-nums">
                    {Math.max(0, 100 - curWeek.budgetPercent).toFixed(0)}% left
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
                <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)]/60 p-2.5">
                  <div className="text-[11px] text-[var(--text-muted)]">5h Cycles Logged</div>
                  <div className="text-base font-bold tabular-nums mt-0.5">
                    {report.total5hWindows} sessions
                  </div>
                  <div className="text-[11px] text-[var(--text-secondary)] tabular-nums">
                    <span className="text-amber-500 font-medium">{report.heavy5hWindows}</span> ≥80% ·{" "}
                    <span className="text-rose-400 font-medium">{report.capped5hWindows}</span> ≥100%
                  </div>
                </div>

                <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)]/60 p-2.5">
                  <div className="text-[11px] text-[var(--text-muted)]">Active Weeks Tracked</div>
                  <div className="text-base font-bold tabular-nums mt-0.5">
                    {report.totalWeeks} week(s)
                  </div>
                  <div className="text-[11px] text-[var(--text-secondary)] tabular-nums">
                    <span className="text-amber-500 font-medium">{report.heavyWeeks}</span> ≥80% ·{" "}
                    <span className="text-rose-400 font-medium">{report.cappedWeeks}</span> ≥100%
                  </div>
                </div>

                <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)]/60 p-2.5">
                  <div className="text-[11px] text-[var(--text-muted)]">Peak 5-Hour Burst</div>
                  <div className="text-base font-bold tabular-nums mt-0.5">
                    {formatUSD(report.peak5hUsd)}
                  </div>
                  <div className="text-[11px] text-[var(--text-secondary)] tabular-nums">
                    {((report.peak5hUsd / Math.max(1, report.budget5hUsd)) * 100).toFixed(0)}% of 5h cap
                  </div>
                </div>

                <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)]/60 p-2.5">
                  <div className="text-[11px] text-[var(--text-muted)]">Avg / Peak Weekly</div>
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

          {/* Orchestrator + Local AI Cards */}
          <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
            {/* Orchestrator Breakdown */}
            <div className="rounded-xl border border-indigo-500/30 bg-indigo-500/5 p-4 space-y-3">
              <div className="flex items-start justify-between gap-2">
                <div>
                  <div className="flex items-center gap-1.5 text-xs font-semibold text-indigo-300">
                    <Sparkles className="h-3.5 w-3.5 text-indigo-400" />
                    Orchestrator (Plan + Execute)
                  </div>
                  <div className="text-[11px] text-[var(--text-muted)] mt-0.5">
                    {orch && orch.conversations > 0
                      ? `${orch.conversations} conversation(s) · ${orch.shareOfCloudPercent.toFixed(0)}% of cloud spend`
                      : "No Orchestrator conversations detected in this range"}
                  </div>
                </div>
                {orch && orch.estimatedSavedUsd > 0 && (
                  <Badge tone="emerald" className="tabular-nums">
                    ~{formatUSD(orch.estimatedSavedUsd)} saved
                  </Badge>
                )}
              </div>

              {orch && orch.conversations > 0 ? (
                <>
                  <div className="space-y-1.5">
                    <div className="flex items-center justify-between text-[11px] tabular-nums">
                      <span className="text-violet-300 font-medium">
                        Planner: {orch.plannerTurns} turns ({formatUSD(orch.plannerCostUsd)})
                      </span>
                      <span className="text-sky-300 font-medium">
                        Executor: {orch.executorTurns} turns ({formatUSD(orch.executorCostUsd)})
                      </span>
                    </div>
                    <div className="h-2.5 rounded-full bg-[var(--bg-elevated)] overflow-hidden flex">
                      <div
                        className="h-full bg-violet-500"
                        style={{
                          width: `${(orch.plannerTurns / Math.max(1, orch.plannerTurns + orch.executorTurns)) * 100}%`,
                        }}
                      />
                      <div
                        className="h-full bg-sky-500"
                        style={{
                          width: `${(orch.executorTurns / Math.max(1, orch.plannerTurns + orch.executorTurns)) * 100}%`,
                        }}
                      />
                    </div>
                  </div>

                  <div className="flex flex-wrap items-center justify-between gap-2 pt-0.5 text-[11px]">
                    <div className="text-[var(--text-secondary)] truncate min-w-0">
                      <span className="text-violet-300 font-medium">Plan:</span>{" "}
                      {Array.from(new Set((orch.plannerBreakdown || []).map((i) => i.family))).join(", ") || "—"}
                      <span className="mx-1.5 text-[var(--text-muted)]">·</span>
                      <span className="text-sky-300 font-medium">Exec:</span>{" "}
                      {Array.from(new Set((orch.executorBreakdown || []).map((i) => i.family))).join(", ") || "—"}
                    </div>
                    <button
                      type="button"
                      onClick={() => setOrchExpanded((v) => !v)}
                      className="inline-flex items-center gap-1 rounded border border-indigo-500/35 bg-indigo-500/10 px-2 py-0.5 text-[10px] font-medium text-indigo-300 hover:bg-indigo-500/20 cursor-pointer shrink-0"
                    >
                      {orchExpanded ? (
                        <ChevronDown className="h-3 w-3" />
                      ) : (
                        <ChevronRight className="h-3 w-3" />
                      )}
                      {orchExpanded ? "Hide Details" : "Details by Effort"}
                    </button>
                  </div>

                  {orchExpanded && (
                    <div className="pt-2 border-t border-indigo-500/20 space-y-3">
                      {(
                        [
                          { title: "Planner Models & Effort", items: orch.plannerBreakdown || [], cost: orch.plannerCostUsd, accent: "text-violet-300" },
                          { title: "Executor Models & Effort", items: orch.executorBreakdown || [], cost: orch.executorCostUsd, accent: "text-sky-300" },
                        ] as const
                      ).map((group) => (
                        <div key={group.title} className="space-y-1.5">
                          <div className="flex items-center justify-between text-[10px] uppercase tracking-wider font-semibold">
                            <span className={group.accent}>{group.title}</span>
                            <span className="text-[var(--text-muted)] tabular-nums">{formatUSD(group.cost)}</span>
                          </div>
                          {group.items.length === 0 ? (
                            <div className="text-[11px] text-[var(--text-muted)]">No turns recorded.</div>
                          ) : (
                            <>
                              <div className="h-2 rounded-full bg-[var(--bg-elevated)] overflow-hidden flex">
                                {group.items.map((it) => (
                                  <div
                                    key={`${it.family}|${it.effort}`}
                                    className={cn(
                                      "h-full border-r border-[var(--bg-canvas)]/50 last:border-r-0",
                                      orchestratorItemColor(it.family, it.effort)
                                    )}
                                    style={{ width: `${Math.max(2, it.shareOfRolePct)}%` }}
                                    title={`${it.label}: ${formatUSD(it.estCostUsd)} (${it.shareOfRolePct.toFixed(0)}% · ${it.turns} turns)`}
                                  />
                                ))}
                              </div>
                              <div className="space-y-1">
                                {group.items.map((it) => (
                                  <div
                                    key={`${it.family}|${it.effort}`}
                                    className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)]/80 px-2.5 py-1.5 flex items-center justify-between gap-2 text-[11px] tabular-nums"
                                  >
                                    <div className="flex items-center gap-1.5 min-w-0">
                                      <span className={cn("h-2 w-2 rounded-full shrink-0", orchestratorItemColor(it.family, it.effort))} />
                                      <span className="font-medium truncate">{it.family}</span>
                                      <Badge tone="neutral" className="text-[9px] px-1.5 py-0">
                                        {it.effortLabel}
                                      </Badge>
                                    </div>
                                    <div className="flex items-center gap-2.5 shrink-0 text-[var(--text-muted)]">
                                      <span>{formatNumber(it.turns)} t</span>
                                      <span className="hidden sm:inline">
                                        {formatTokens(it.inputTokens)}/{formatTokens(it.outputTokens)}
                                      </span>
                                      <span className="w-8 text-right">{it.shareOfRolePct.toFixed(0)}%</span>
                                      <span className="font-semibold text-[var(--text-primary)] w-12 text-right">
                                        {formatUSD(it.estCostUsd)}
                                      </span>
                                    </div>
                                  </div>
                                ))}
                              </div>
                            </>
                          )}
                        </div>
                      ))}
                    </div>
                  )}
                </>
              ) : (
                <div className="text-xs text-[var(--text-muted)] py-2">
                  Run a conversation in Antigravity Orchestrator mode to see planner vs executor split and savings.
                </div>
              )}
            </div>

            {/* Local AI (OpenCode / local Claude) */}
            <div className="rounded-xl border border-emerald-500/30 bg-emerald-500/5 p-4 space-y-3">
              <div className="flex items-start justify-between gap-2">
                <div>
                  <div className="flex items-center gap-1.5 text-xs font-semibold text-emerald-300">
                    <HardDrive className="h-3.5 w-3.5 text-emerald-400" />
                    Local AI (OpenCode / local Claude)
                  </div>
                  <div className="text-[11px] text-[var(--text-muted)] mt-0.5">
                    Does not consume Antigravity quota — tracks API-equivalent savings
                  </div>
                </div>
                {localAI && localAI.cloudEquivalentUsd > 0 && (
                  <Badge tone="emerald" className="tabular-nums">
                    Saved {formatUSD(localAI.cloudEquivalentUsd)}
                    {roi ? ` (${formatCurrency(localAI.cloudEquivalentLocal, roi.currency)})` : ""}
                  </Badge>
                )}
              </div>

              {localAI && localAI.turns > 0 ? (
                <div className="grid grid-cols-3 gap-2 text-xs tabular-nums">
                  <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)]/80 p-2">
                    <div className="text-[10px] text-[var(--text-muted)]">Sessions / Turns</div>
                    <div className="font-semibold mt-0.5">
                      {localAI.conversations} / {formatNumber(localAI.turns)}
                    </div>
                  </div>
                  <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)]/80 p-2">
                    <div className="text-[10px] text-[var(--text-muted)]">In / Out / Cache</div>
                    <div className="font-semibold mt-0.5">
                      {formatTokens(localAI.inputTokens)} / {formatTokens(localAI.outputTokens)} /{" "}
                      {formatTokens(localAI.cacheReadTokens)}
                    </div>
                  </div>
                  <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)]/80 p-2">
                    <div className="text-[10px] text-[var(--text-muted)]">Top Model</div>
                    <div className="font-semibold mt-0.5 truncate" title={localAI.topModel}>
                      {localAI.topModel || "—"}
                    </div>
                  </div>
                </div>
              ) : (
                <div className="text-xs text-[var(--text-muted)] py-2">
                  No local AI sessions recorded in this period. Automatically reads OpenCode (`opencode.db`) and local Claude Code JSONL logs.
                </div>
              )}
            </div>
          </div>

          {/* Grouped Model Families + Stacked Effort Chart */}
          <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-1.5 text-xs font-semibold">
                <Layers className="h-3.5 w-3.5 text-violet-400" />
                Model Families & Effort Breakdown ({familyList.length})
              </div>
              <div className="flex items-center gap-3 text-[10px] text-[var(--text-secondary)]">
                {(["xhigh", "high", "medium", "low", "default"] as const).map((eff) => (
                  <span key={eff} className="inline-flex items-center gap-1 capitalize">
                    <span className={cn("h-2 w-2 rounded-full", EFFORT_DOT_COLORS[eff])} />
                    {eff === "xhigh" ? "XHigh" : eff}
                  </span>
                ))}
              </div>
            </div>

            {familyList.length === 0 ? (
              <div className="text-xs text-[var(--text-muted)] py-8 text-center">
                No model usage recorded in this period.
              </div>
            ) : (
              <div className="space-y-2.5">
                {familyList.map((fam) => {
                  const fKey = `${fam.source}|${fam.family}`;
                  const isExpanded = Boolean(expandedFamilies[fKey]);
                  const barScalePct = Math.max(4, (fam.estCostUsd / maxFamilyUsd) * 100);
                  return (
                    <div
                      key={fKey}
                      className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)]/45 overflow-hidden"
                    >
                      <button
                        type="button"
                        onClick={() => toggleFamilyExpand(fKey)}
                        className="w-full p-3 text-left space-y-2 hover:bg-[var(--bg-elevated)]/40 cursor-pointer"
                      >
                        <div className="flex items-center justify-between gap-2 flex-wrap">
                          <div className="flex items-center gap-2 min-w-0">
                            {isExpanded ? (
                              <ChevronDown className="h-3.5 w-3.5 text-[var(--text-muted)] shrink-0" />
                            ) : (
                              <ChevronRight className="h-3.5 w-3.5 text-[var(--text-muted)] shrink-0" />
                            )}
                            <span className="text-xs font-semibold truncate">{fam.family}</span>
                            <Badge tone={fam.isLocal ? "emerald" : "violet"}>
                              {fam.isLocal ? "Local AI" : "Antigravity"}
                            </Badge>
                            <span className="text-[11px] text-[var(--text-muted)] tabular-nums">
                              {formatNumber(fam.turns)} turns · ~{formatTokens(fam.avgOutputPerTurn)} out/turn
                            </span>
                          </div>
                          <div className="flex items-center gap-2 tabular-nums text-xs shrink-0">
                            <span className="font-bold">
                              {fam.isLocal ? `Saved ${formatUSD(fam.estCostUsd)}` : formatUSD(fam.estCostUsd)}
                            </span>
                            <span className="text-[11px] text-[var(--text-muted)] w-10 text-right">
                              {fam.sharePercent.toFixed(1)}%
                            </span>
                          </div>
                        </div>

                        {/* Horizontal Stacked Bar scaled vs top family */}
                        <div className="h-3 w-full rounded-full bg-[var(--bg-elevated)] overflow-hidden">
                          <div
                            className="h-full flex rounded-full overflow-hidden"
                            style={{ width: `${barScalePct}%` }}
                          >
                            {(fam.efforts || []).map((eff) => (
                              <div
                                key={eff.effort}
                                className={cn("h-full transition-all", EFFORT_BAR_COLORS[eff.effort] || "bg-zinc-500")}
                                style={{ width: `${Math.max(2, eff.shareOfFamilyPercent)}%` }}
                                title={`${eff.effortLabel}: ${formatUSD(eff.estCostUsd)} (${eff.shareOfFamilyPercent.toFixed(0)}% of ${fam.family} · ${eff.turns} turns)`}
                              />
                            ))}
                          </div>
                        </div>

                        {/* Compact inline effort chips */}
                        <div className="flex flex-wrap items-center gap-1.5 text-[10px] tabular-nums">
                          {(fam.efforts || []).map((eff) => (
                            <span
                              key={eff.effort}
                              className="inline-flex items-center gap-1 rounded border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-1.5 py-0.5 text-[var(--text-secondary)]"
                            >
                              <span className={cn("h-1.5 w-1.5 rounded-full", EFFORT_DOT_COLORS[eff.effort] || "bg-zinc-500")} />
                              <span className="font-medium text-[var(--text-primary)]">{eff.effortLabel}:</span>
                              <span>{formatUSD(eff.estCostUsd)}</span>
                              <span className="opacity-70">({eff.turns})</span>
                            </span>
                          ))}
                        </div>
                      </button>

                      {isExpanded && (
                        <div className="border-t border-[var(--border-subtle)] bg-[var(--bg-surface)]/50 px-3 py-2 overflow-x-auto">
                          <table className="w-full text-[11px] tabular-nums">
                            <thead>
                              <tr className="text-[var(--text-muted)] text-left border-b border-[var(--border-subtle)]">
                                <th className="py-1 pr-3 font-medium">Effort</th>
                                <th className="py-1 pr-3 font-medium">Turns</th>
                                <th className="py-1 pr-3 font-medium">Fresh In</th>
                                <th className="py-1 pr-3 font-medium">Cache Read</th>
                                <th className="py-1 pr-3 font-medium">Output</th>
                                <th className="py-1 pr-3 font-medium">Avg Out/Turn</th>
                                <th className="py-1 pr-3 font-medium">Rate ($/1M in/cache/out)</th>
                                <th className="py-1 text-right font-medium">Est. Value</th>
                              </tr>
                            </thead>
                            <tbody className="divide-y divide-[var(--border-subtle)]/60">
                              {(fam.efforts || []).map((eff) => (
                                <tr key={eff.effort}>
                                  <td className="py-1.5 pr-3 font-medium flex items-center gap-1.5">
                                    <span className={cn("h-2 w-2 rounded-full", EFFORT_DOT_COLORS[eff.effort] || "bg-zinc-500")} />
                                    {eff.effortLabel}
                                  </td>
                                  <td className="py-1.5 pr-3">{formatNumber(eff.turns)}</td>
                                  <td className="py-1.5 pr-3">{formatTokens(eff.inputTokens)}</td>
                                  <td className="py-1.5 pr-3">{formatTokens(eff.cacheReadTokens)}</td>
                                  <td className="py-1.5 pr-3">{formatTokens(eff.outputTokens)}</td>
                                  <td className="py-1.5 pr-3">{formatTokens(eff.avgOutputPerTurn)}</td>
                                  <td className="py-1.5 pr-3 text-[var(--text-muted)]">
                                    ${eff.inputRatePerM} / ${eff.cacheRatePerM} / ${eff.outputRatePerM}
                                  </td>
                                  <td className="py-1.5 text-right font-semibold">{formatUSD(eff.estCostUsd)}</td>
                                </tr>
                              ))}
                            </tbody>
                          </table>
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            )}
          </div>

          {/* Advisor + What-If Simulator */}
          <div className="grid grid-cols-1 xl:grid-cols-12 gap-4">
            <div className="xl:col-span-7 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 space-y-3">
              <div className="flex items-center justify-between gap-2">
                <div className="flex items-center gap-1.5 text-xs font-semibold">
                  <Sparkles className="h-3.5 w-3.5 text-emerald-500" />
                  Smart Model & Effort Optimization Advisor
                </div>
                <span className="text-[11px] text-[var(--text-muted)]">
                  From your real Antigravity token mix
                </span>
              </div>

              {recs.length === 0 ? (
                <div className="text-xs text-[var(--text-muted)] py-6 text-center">
                  Not enough recent cloud token data yet to generate recommendations.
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
                          </div>
                          {rec.fromModel && rec.toModel && (
                            <Button size="sm" variant="outline" onClick={() => handleLoadRecommendationInSim(rec)}>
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

            <div className="xl:col-span-5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 flex flex-col gap-3">
              <div>
                <div className="flex items-center gap-1.5 text-xs font-semibold">
                  <Gauge className="h-3.5 w-3.5 text-sky-400" />
                  Interactive What-If Simulator
                </div>
                <p className="text-[11px] text-[var(--text-muted)] mt-0.5">
                  Simulate switching model/effort using your real token ratios
                </p>
              </div>

              {modelList.length === 0 || modelOptions.length === 0 ? (
                <div className="text-xs text-[var(--text-muted)] py-6 text-center">
                  No cloud model usage in this period.
                </div>
              ) : (
                <>
                  <div className="space-y-2.5">
                    <label className="block space-y-1">
                      <span className="text-[11px] font-medium text-[var(--text-secondary)]">
                        Replace usage from
                      </span>
                      <select
                        value={simSourceKey}
                        onChange={(e) => setSimSourceKey(e.target.value)}
                        className="w-full h-8 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-2.5 text-xs"
                      >
                        {modelList.map((m) => (
                          <option key={`${m.source}|${m.modelId}`} value={`${m.source}|${m.modelId}`}>
                            {m.label} ({m.sharePercent.toFixed(0)}% · {formatUSD(m.estCostUsd)})
                          </option>
                        ))}
                      </select>
                    </label>

                    <label className="block space-y-1">
                      <span className="text-[11px] font-medium text-[var(--text-secondary)]">
                        Switch to
                      </span>
                      <select
                        value={simTargetId}
                        onChange={(e) => setSimTargetId(e.target.value)}
                        className="w-full h-8 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-2.5 text-xs"
                      >
                        {modelOptions.map((o) => (
                          <option key={o.id} value={o.id}>
                            {o.label} (${o.inputRatePerM}/${o.outputRatePerM} per 1M)
                          </option>
                        ))}
                      </select>
                    </label>

                    <div className="flex items-center justify-between gap-2">
                      <span className="text-[11px] font-medium text-[var(--text-secondary)]">Portion</span>
                      <div className="flex items-center gap-0.5 rounded-md bg-[var(--bg-elevated)] p-0.5 border border-[var(--border-subtle)]">
                        {([0.25, 0.5, 1] as const).map((sh) => (
                          <button
                            key={sh}
                            onClick={() => setSimShare(sh)}
                            className={cn(
                              "rounded px-2.5 py-1 text-[11px] font-medium cursor-pointer tabular-nums",
                              simShare === sh
                                ? "bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-xs"
                                : "text-[var(--text-secondary)]"
                            )}
                          >
                            {Math.round(sh * 100)}%
                          </button>
                        ))}
                      </div>
                    </div>
                  </div>

                  {simResult && (
                    <div className="mt-auto rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)]/70 p-3 space-y-2">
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
                          {simResult.multiplier.toFixed(2)}×
                        </span>
                      </div>
                      <div className="grid grid-cols-3 gap-2 text-center text-xs tabular-nums">
                        <div className="rounded-md bg-[var(--bg-surface)] border border-[var(--border-subtle)] p-2">
                          <div className="text-[10px] text-[var(--text-muted)]">Weekly Δ</div>
                          <div className={cn("font-bold mt-0.5", simResult.deltaWeeklyUsd <= 0 ? "text-emerald-400" : "text-violet-400")}>
                            {simResult.deltaWeeklyUsd >= 0 ? "+" : ""}
                            {formatUSD(simResult.deltaWeeklyUsd)}
                          </div>
                        </div>
                        <div className="rounded-md bg-[var(--bg-surface)] border border-[var(--border-subtle)] p-2">
                          <div className="text-[10px] text-[var(--text-muted)]">Avg Weekly</div>
                          <div className="font-bold mt-0.5">
                            {simResult.baseAvgWeeklyPct.toFixed(0)}% → {simResult.projAvgWeeklyPct.toFixed(0)}%
                          </div>
                        </div>
                        <div className="rounded-md bg-[var(--bg-surface)] border border-[var(--border-subtle)] p-2">
                          <div className="text-[10px] text-[var(--text-muted)]">Peak 5h</div>
                          <div className="font-bold mt-0.5">
                            {simResult.basePeak5hPct.toFixed(0)}% → {simResult.projPeak5hPct.toFixed(0)}%
                          </div>
                        </div>
                      </div>
                      <p className="text-[11px] text-[var(--text-secondary)]">{simResult.verdict.detail}</p>
                    </div>
                  )}
                </>
              )}
            </div>
          </div>

          {/* 5-Hour & Weekly Inspector */}
          <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Clock className="h-4 w-4 text-sky-400" />
                <h3 className="text-xs font-semibold">5-Hour Cycles & Weekly Limits Inspector</h3>
              </div>
              <div className="flex items-center gap-2">
                <div className="flex items-center gap-0.5 rounded-lg bg-[var(--bg-elevated)] p-0.5 border border-[var(--border-subtle)]">
                  <button
                    onClick={() => {
                      setWindowTab("5h");
                      setSelectedWindowId(null);
                    }}
                    className={cn(
                      "rounded-md px-2.5 py-1 text-xs font-medium cursor-pointer",
                      windowTab === "5h"
                        ? "bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-xs"
                        : "text-[var(--text-secondary)]"
                    )}
                  >
                    5h Cycles ({report.windows5h?.length || 0})
                  </button>
                  <button
                    onClick={() => {
                      setWindowTab("weekly");
                      setSelectedWindowId(null);
                    }}
                    className={cn(
                      "rounded-md px-2.5 py-1 text-xs font-medium cursor-pointer",
                      windowTab === "weekly"
                        ? "bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-xs"
                        : "text-[var(--text-secondary)]"
                    )}
                  >
                    Weeks ({report.weeks?.length || 0})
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
                No {onlyHeavyWindows ? "heavy (≥80%) " : ""}{windowTab === "5h" ? "5-hour cycles" : "weeks"} found.
              </div>
            ) : (
              <div className="grid grid-cols-1 lg:grid-cols-12 gap-4">
                <div className="lg:col-span-5 max-h-[300px] overflow-y-auto pr-1 space-y-1.5">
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
                            {w.hitCap ? <Badge tone="rose">CAP</Badge> : w.hitWarning ? <Badge tone="amber">≥80%</Badge> : null}
                            <span className="text-xs font-semibold">{w.budgetPercent.toFixed(0)}%</span>
                          </div>
                        </div>
                        <div className="h-1.5 rounded-full bg-[var(--bg-elevated)] overflow-hidden">
                          <div
                            className={cn("h-full rounded-full", quotaBarClass(w.budgetPercent))}
                            style={{ width: `${Math.min(100, Math.max(2, w.budgetPercent))}%` }}
                          />
                        </div>
                        <div className="flex items-center justify-between text-[11px] text-[var(--text-muted)] tabular-nums">
                          <span>{formatUSD(w.estCostUsd)} · {formatNumber(w.turns)} turns</span>
                          <span>{formatTokens(w.inputTokens)} in · {formatTokens(w.outputTokens)} out</span>
                        </div>
                      </button>
                    );
                  })}
                </div>

                <div className="lg:col-span-7 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)]/50 p-3.5 space-y-3">
                  {selectedWindow && (
                    <>
                      <div className="pb-2 border-b border-[var(--border-subtle)]">
                        <div className="text-xs font-semibold flex items-center gap-2">
                          <span>{selectedWindow.label}</span>
                          <Badge tone={quotaTone(selectedWindow.budgetPercent)}>
                            {selectedWindow.budgetPercent.toFixed(0)}% of {windowTab === "5h" ? "5h cap" : "weekly cap"}
                          </Badge>
                        </div>
                        <div className="text-[11px] text-[var(--text-secondary)] tabular-nums mt-0.5">
                          {formatUSD(selectedWindow.estCostUsd)} · {formatNumber(selectedWindow.turns)} turns ·{" "}
                          {formatTokens(selectedWindow.inputTokens)} in · {formatTokens(selectedWindow.outputTokens)} out ·{" "}
                          {formatTokens(selectedWindow.cacheReadTokens)} cache
                        </div>
                      </div>
                      <div className="space-y-2 max-h-[210px] overflow-y-auto pr-1">
                        {(selectedWindow.topDrivers || []).map((drv, idx) => {
                          const localProj = findLocalProject(drv.projectPath, drv.projectName);
                          return (
                            <div
                              key={`${drv.conversationId}-${drv.model}-${idx}`}
                              className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-2.5 space-y-1"
                            >
                              <div className="flex items-center justify-between gap-2 text-xs">
                                <div className="min-w-0 flex items-center gap-1.5">
                                  <span className="text-[10px] font-mono text-[var(--text-muted)]">#{idx + 1}</span>
                                  {localProj ? (
                                    <button onClick={() => onOpenDrawer(localProj, "overview")} className="font-semibold text-sky-400 hover:underline cursor-pointer shrink-0">
                                      {drv.projectName}
                                    </button>
                                  ) : drv.projectName === "General Chat" ? (
                                    <span
                                      title="General non-project conversation"
                                      className="inline-flex items-center gap-1 rounded bg-[var(--bg-elevated)] border border-[var(--border-subtle)] px-1.5 py-0.5 text-[10px] font-medium text-[var(--text-secondary)] shrink-0"
                                    >
                                      <MessageSquare className="h-2.5 w-2.5 shrink-0 opacity-75" />
                                      <span>General Chat</span>
                                    </span>
                                  ) : (
                                    <span className="font-semibold shrink-0">{drv.projectName}</span>
                                  )}
                                  <span className="text-[var(--text-secondary)] truncate">— {drv.title}</span>
                                </div>
                                <div className="flex items-center gap-1.5 shrink-0 tabular-nums">
                                  <span className="font-bold">{formatUSD(drv.estCostUsd)}</span>
                                  <Badge tone="violet">{drv.sharePercent.toFixed(0)}%</Badge>
                                </div>
                              </div>
                              <div className="flex items-center justify-between text-[11px] text-[var(--text-muted)] tabular-nums">
                                <div className="flex items-center gap-1.5">
                                  <Badge tone="neutral">{drv.model}</Badge>
                                  <span>{formatNumber(drv.turns)} turns</span>
                                </div>
                                <span>{formatTokens(drv.inputTokens)} in · {formatTokens(drv.outputTokens)} out</span>
                              </div>
                            </div>
                          );
                        })}
                      </div>
                    </>
                  )}
                </div>
              </div>
            )}
          </div>

          {/* Projects + Daily Spend + Top Conversations */}
          <div className="grid grid-cols-1 xl:grid-cols-12 gap-4">
            <div className="xl:col-span-5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 flex flex-col gap-3">
              <div className="flex items-center justify-between gap-2 min-h-[20px]">
                <div className="flex items-center gap-1.5 text-xs font-semibold">
                  <BarChart3 className="h-3.5 w-3.5 text-emerald-500" />
                  Daily Value / Spend
                </div>
                <div className="text-[11px] text-[var(--text-secondary)] tabular-nums truncate">
                  {hoveredDaily
                    ? `${hoveredDaily.date}: ${formatUSD(hoveredDaily.estCostUsd)} · ${hoveredDaily.turns} turns`
                    : `${dailySlice.length} active day(s)`}
                </div>
              </div>

              {dailySlice.length === 0 ? (
                <div className="flex-1 flex items-center justify-center text-xs text-[var(--text-muted)] py-8">
                  No daily usage data.
                </div>
              ) : (
                <div
                  className="flex-1 flex flex-col justify-end min-h-[180px]"
                  onMouseLeave={() => setHoveredDaily(null)}
                >
                  <div className="flex-1 flex items-end gap-1 border-b border-[var(--border-subtle)] pb-1" style={{ minHeight: 140 }}>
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
                  <div className="flex items-center gap-1 pt-1">
                    {dailySlice.map((d, idx) => {
                      const step = Math.max(1, Math.ceil(dailySlice.length / 6));
                      const showLabel = idx === 0 || idx === dailySlice.length - 1 || idx % step === 0;
                      return (
                        <div key={d.date} className="flex-1 text-center text-[9px] text-[var(--text-muted)] tabular-nums truncate">
                          {showLabel ? d.date.slice(5) : ""}
                        </div>
                      );
                    })}
                  </div>
                </div>
              )}
            </div>

            <div className="xl:col-span-7 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 space-y-3">
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-1.5 text-xs font-semibold">
                  <FolderOpen className="h-3.5 w-3.5 text-sky-400" />
                  Token Usage by Project ({projList.length})
                </div>
              </div>
              <div className="space-y-2 max-h-[250px] overflow-y-auto pr-1">
                {projList.map((p) => {
                  const localProj = findLocalProject(p.projectPath, p.projectName);
                  return (
                    <div
                      key={`${p.projectPath || p.projectName}`}
                      className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)]/40 p-2.5 space-y-1.5"
                    >
                      <div className="flex items-center justify-between gap-2 text-xs">
                        <div className="flex items-center gap-2 min-w-0">
                          <span className="h-2.5 w-2.5 rounded-full shrink-0" style={{ backgroundColor: p.color || "#8b5cf6" }} />
                          {localProj ? (
                            <button onClick={() => onOpenDrawer(localProj, "overview")} className="font-semibold text-sky-400 hover:underline truncate cursor-pointer">
                              {p.projectName}
                            </button>
                          ) : p.projectName === "General Chat" ? (
                            <span
                              title="General non-project conversations (no workspace folder)"
                              className="inline-flex items-center gap-1 font-semibold text-[var(--text-secondary)] truncate"
                            >
                              <MessageSquare className="h-3 w-3 shrink-0 opacity-75" />
                              <span>General Chat</span>
                            </span>
                          ) : (
                            <span className="font-semibold truncate">{p.projectName}</span>
                          )}
                          <Badge tone="neutral">{p.topModel}</Badge>
                        </div>
                        <div className="flex items-center gap-2 shrink-0 tabular-nums">
                          <span className="font-bold">{formatUSD(p.estCostUsd)}</span>
                          <span className="text-[11px] text-[var(--text-muted)] w-9 text-right">{p.sharePercent.toFixed(0)}%</span>
                        </div>
                      </div>
                      <div className="h-1.5 rounded-full bg-[var(--bg-elevated)] overflow-hidden">
                        <div
                          className="h-full rounded-full"
                          style={{ width: `${Math.min(100, Math.max(2, p.sharePercent))}%`, backgroundColor: p.color || "#8b5cf6" }}
                        />
                      </div>
                      <div className="flex flex-wrap items-center justify-between gap-2 text-[10px] text-[var(--text-muted)] tabular-nums">
                        <span>{formatNumber(p.conversations)} chats · {formatNumber(p.turns)} turns · {formatRelativeTime(p.lastActive)}</span>
                        <span>{formatTokens(p.inputTokens)} in · {formatTokens(p.outputTokens)} out · {formatTokens(p.cacheReadTokens)} cache ({p.cacheHitPercent.toFixed(0)}%)</span>
                      </div>
                    </div>
                  );
                })}
              </div>
            </div>
          </div>

          {/* Top Heaviest Conversations */}
          <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 space-y-3">
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-1.5 text-xs font-semibold">
                <MessageSquare className="h-3.5 w-3.5 text-amber-500" />
                Heaviest Conversations (Top {topConvs.length})
              </div>
            </div>
            <div className="space-y-1.5 max-h-[280px] overflow-y-auto pr-1">
              {topConvs.map((c) => {
                const localProj = findLocalProject(c.projectPath, c.projectName);
                return (
                  <div
                    key={c.conversationId}
                    className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)]/40 px-3 py-2 flex items-center justify-between gap-3"
                  >
                    <div className="min-w-0 space-y-0.5">
                      <div className="flex items-center gap-1.5 min-w-0 flex-wrap">
                        <span className="text-xs font-medium truncate">{c.title}</span>
                        {c.isOrchestrator && <Badge tone="violet">Orchestrator</Badge>}
                        {c.source === "local-ai" && <Badge tone="emerald">Local AI</Badge>}
                        {c.isSubagent && <Badge tone="neutral">subagent</Badge>}
                      </div>
                      <div className="flex flex-wrap items-center gap-1.5 text-[11px] text-[var(--text-muted)] tabular-nums">
                        {localProj ? (
                          <button onClick={() => onOpenDrawer(localProj, "overview")} className="text-sky-400 hover:underline font-medium cursor-pointer">
                            {c.projectName}
                          </button>
                        ) : c.projectName === "General Chat" ? (
                          <span
                            title="General non-project conversation"
                            className="inline-flex items-center gap-1 rounded bg-[var(--bg-elevated)] border border-[var(--border-subtle)] px-1.5 py-0.5 text-[10px] font-medium text-[var(--text-secondary)]"
                          >
                            <MessageSquare className="h-2.5 w-2.5 shrink-0 opacity-75" />
                            <span>General Chat</span>
                          </span>
                        ) : (
                          <span className="font-medium text-[var(--text-secondary)]">{c.projectName}</span>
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
                        {formatTokens(c.inputTokens)} in · {formatTokens(c.outputTokens)} out · {formatTokens(c.cacheReadTokens)} cache
                      </div>
                    </div>
                  </div>
                );
              })}
            </div>
          </div>
        </>
      ) : null}
    </div>
  );
}
