import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}

export function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  const idx = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1);
  const val = bytes / Math.pow(1024, idx);
  if (idx === 0) return `${bytes} B`;
  if (val >= 100) return `${val.toFixed(0)} ${units[idx]}`;
  if (val >= 10) return `${val.toFixed(1)} ${units[idx]}`;
  return `${val.toFixed(2)} ${units[idx]}`;
}

export function formatNumber(n: number): string {
  return new Intl.NumberFormat("en-US").format(n || 0);
}

export function formatTokens(n: number): string {
  if (!n || n <= 0) return "0";
  if (n >= 1_000_000_000) return `${(n / 1_000_000_000).toFixed(2)}B`;
  if (n >= 10_000_000) return `${(n / 1_000_000).toFixed(1)}M`;
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(2)}M`;
  if (n >= 10_000) return `${(n / 1_000).toFixed(1)}k`;
  if (n >= 1_000) return `${(n / 1_000).toFixed(2)}k`;
  return formatNumber(Math.round(n));
}

export function formatUSD(v: number): string {
  const num = Number.isFinite(v) ? v : 0;
  if (Math.abs(num) >= 100) return `$${num.toFixed(1)}`;
  return `$${num.toFixed(2)}`;
}

export function parseDate(v: unknown): Date | null {
  if (!v) return null;
  if (v instanceof Date) return isNaN(v.getTime()) ? null : v;
  const d = new Date(String(v));
  if (isNaN(d.getTime()) || d.getFullYear() < 1990) return null;
  return d;
}

export function daysSince(v: unknown): number | null {
  const d = parseDate(v);
  if (!d) return null;
  return Math.max(0, Math.floor((Date.now() - d.getTime()) / (1000 * 60 * 60 * 24)));
}

export function formatRelativeTime(v: unknown): string {
  const d = parseDate(v);
  if (!d) return "—";
  const diffSec = Math.floor((Date.now() - d.getTime()) / 1000);
  if (diffSec < 60) return "just now";
  const diffMin = Math.floor(diffSec / 60);
  if (diffMin < 60) return `${diffMin}m ago`;
  const diffH = Math.floor(diffMin / 60);
  if (diffH < 24) return `${diffH}h ago`;
  const diffD = Math.floor(diffH / 24);
  if (diffD < 30) return `${diffD}d ago`;
  const diffM = Math.floor(diffD / 30);
  if (diffM < 12) return `${diffM}mo ago`;
  const diffY = Math.floor(diffD / 365);
  return `${diffY}y ago`;
}

export function normalizePath(p: string): string {
  return (p || "").trim().replace(/\/+$/, "").replace(/\\+$/, "").toLowerCase();
}

export const STACK_LABELS: Record<string, string> = {
  unity: "Unity",
  nextjs: "Next.js",
  react: "React",
  typescript: "TS",
  node: "Node",
  python: "Python",
  go: "Go",
  rust: "Rust",
  flutter: "Flutter",
  dotnet: ".NET",
  java: "Java",
  cpp: "C++",
  docker: "Docker",
  latex: "LaTeX",
  wails: "Wails",
};

export const IDE_LABELS: Record<string, string> = {
  "antigravity-ide": "Antigravity IDE",
  antigravity: "Antigravity",
  vscode: "VS Code",
  cursor: "Cursor",
  unity: "Unity",
  rider: "Rider",
  webstorm: "WebStorm",
  pycharm: "PyCharm",
  idea: "IntelliJ IDEA",
  clion: "CLion",
  datagrip: "DataGrip",
  studio: "Android Studio",
  explorer: "Explorer",
  terminal: "Terminal",
  "jetbrains-auto": "JetBrains",
};

export function ideDisplayName(id: string): string {
  if (id.startsWith("unity:")) return `Unity ${id.slice(6)}`;
  return IDE_LABELS[id] ?? id;
}

export type FilterPreset =
  | "all"
  | "mine"
  | "external"
  | "backed_up"
  | "needs_push"
  | "local_only"
  | "no_git"
  | "remote_updates"
  | "heavy"
  | "stale"
  | "hidden";

export type GroupByMode = "none" | "category" | "semester";
export type AppView = "projects" | "disk" | "optimizer" | "activity" | "github" | "ai";
export type DrawerTab = "overview" | "disk" | "git" | "run" | "env" | "cleanup" | "delete";
