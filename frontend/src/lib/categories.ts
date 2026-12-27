import { types } from "../../wailsjs/go/models";

export interface CategoryMetaDef {
  id: string;
  label: string;
  color: string;
  icon: string;
}

export const DEFAULT_CATEGORIES: CategoryMetaDef[] = [
  { id: "studies", label: "Studies", color: "sky", icon: "graduation-cap" },
  { id: "personal", label: "Personal", color: "emerald", icon: "rocket" },
  { id: "hackathon", label: "Hackathon / Gamejam", color: "violet", icon: "trophy" },
  { id: "team", label: "Team / Org", color: "amber", icon: "users" },
  { id: "learning", label: "Learning", color: "rose", icon: "book-open" },
  { id: "tools", label: "Tools / Config", color: "neutral", icon: "wrench" },
];

export interface OrgProfilePreset {
  id: string;
  label: string;
  description: string;
  universityLabel: string;
  universityTag: string;
  categories: CategoryMetaDef[];
}

export const ORG_PROFILES: OrgProfilePreset[] = [
  {
    id: "neutral",
    label: "Universal / Neutral",
    description: "Clean English defaults without university-specific course rules",
    universityLabel: "",
    universityTag: "",
    categories: DEFAULT_CATEGORIES,
  },
  {
    id: "agh-isi",
    label: "AGH ISI (PL)",
    description: "Polish labels, AGH prefix/topics, and built-in AGH ISI core course hints",
    universityLabel: "AGH",
    universityTag: "agh",
    categories: [
      { id: "studies", label: "Studia", color: "sky", icon: "graduation-cap" },
      { id: "personal", label: "Własne", color: "emerald", icon: "rocket" },
      { id: "hackathon", label: "Hackathon / Gamejam", color: "violet", icon: "trophy" },
      { id: "team", label: "Zespołowe / Org", color: "amber", icon: "users" },
      { id: "learning", label: "Nauka / Rekrutacja", color: "rose", icon: "book-open" },
      { id: "tools", label: "Narzędzia / Config", color: "neutral", icon: "wrench" },
    ],
  },
];

export const SEMESTERS = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10] as const;

export const CATEGORY_COLOR_CLASSES: Record<string, string> = {
  sky: "border-sky-500/30 bg-sky-500/12 text-sky-700 dark:text-sky-300",
  emerald: "border-emerald-500/30 bg-emerald-500/12 text-emerald-700 dark:text-emerald-300",
  violet: "border-violet-500/30 bg-violet-500/12 text-violet-700 dark:text-violet-300",
  amber: "border-amber-500/30 bg-amber-500/12 text-amber-700 dark:text-amber-300",
  rose: "border-rose-500/30 bg-rose-500/12 text-rose-700 dark:text-rose-300",
  neutral: "border-zinc-500/30 bg-zinc-500/12 text-zinc-700 dark:text-zinc-300",
};

export function getCategories(config?: types.AppConfig | null): CategoryMetaDef[] {
  if (config?.categories && config.categories.length > 0) {
    return config.categories;
  }
  return DEFAULT_CATEGORIES;
}

export function findCategory(
  id: string | undefined,
  config?: types.AppConfig | null
): CategoryMetaDef | undefined {
  if (!id) return undefined;
  return getCategories(config).find((c) => c.id === id);
}

export function formatCategoryLabel(
  categoryId: string | undefined,
  semester: number | undefined,
  config?: types.AppConfig | null
): string {
  const cat = findCategory(categoryId, config);
  if (!cat) return "Bez kategorii";
  if (categoryId === "studies" && semester && semester > 0) {
    return `${cat.label} · Sem ${semester}`;
  }
  return cat.label;
}

export function sanitizeTopicClient(raw: string): string {
  return raw
    .trim()
    .toLowerCase()
    .replace(/[_ /\\.]+/g, "-")
    .replace(/[^a-z0-9-]+/g, "")
    .replace(/-+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 50);
}

const STACK_TOPIC_MAP: Record<string, string> = {
  unity: "unity",
  nextjs: "nextjs",
  react: "react",
  typescript: "typescript",
  node: "nodejs",
  python: "python",
  go: "go",
  rust: "rust",
  flutter: "flutter",
  dotnet: "csharp",
  java: "java",
  cpp: "cpp",
  docker: "docker",
  latex: "latex",
  wails: "wails",
  c: "c",
  "c#": "csharp",
  "c++": "cpp",
  cuda: "cuda",
  javascript: "javascript",
  html: "html",
  css: "css",
  kotlin: "kotlin",
  gdscript: "godot",
  "jupyter notebook": "jupyter-notebook",
  shaderlab: "unity",
};

export function buildSuggestedDescriptionClient(
  category: string,
  semester: number,
  subject: string,
  uniLabel = ""
): string {
  if (category !== "studies") return "";
  const prefix = uniLabel.trim();
  const subj = subject.trim();
  const semWord = prefix.toLowerCase() === "agh" ? "Semestr" : "Semester";
  if (prefix && semester > 0 && subj) return `${prefix} ${semWord} ${semester} — ${subj}`;
  if (prefix && semester > 0) return `${prefix} ${semWord} ${semester}`;
  if (prefix && subj) return `${prefix} — ${subj}`;
  if (semester > 0 && subj) return `${semWord} ${semester} — ${subj}`;
  if (semester > 0) return `${semWord} ${semester}`;
  return subj || prefix;
}

export function buildSuggestedTopicsClient(
  category: string,
  semester: number,
  stacks: string[],
  primaryLang: string,
  uniTag = ""
): string[] {
  const out: string[] = [];
  const seen = new Set<string>();
  const add = (raw: string) => {
    const t = sanitizeTopicClient(raw);
    if (!t || seen.has(t) || out.length >= 20) return;
    seen.add(t);
    out.push(t);
  };
  const tag = sanitizeTopicClient(uniTag) || "studies";
  if (category === "studies") {
    add(tag);
    if (semester >= 1 && semester <= 10) add(`${tag}-sem-${semester}`);
  } else if (category === "hackathon") {
    const isGame =
      stacks.some((s) => s.toLowerCase() === "unity" || s.toLowerCase() === "godot") ||
      ["gdscript", "shaderlab"].includes(primaryLang.toLowerCase());
    add(isGame ? "game-jam" : "hackathon");
  } else if (category === "learning") {
    add("learning");
  }
  for (const s of stacks) {
    const low = s.toLowerCase().trim();
    add(STACK_TOPIC_MAP[low] || low);
  }
  if (primaryLang) {
    const low = primaryLang.toLowerCase().trim();
    add(STACK_TOPIC_MAP[low] || low);
  }
  return out;
}

export function normalizeRemoteKeyClient(remoteOrFullName: string): string {
  let s = (remoteOrFullName || "").trim();
  if (!s) return "";
  s = s.replace(/\/+$/, "").replace(/\.git$/i, "");
  s = s.replace(/^https?:\/\//i, "");
  if (s.toLowerCase().startsWith("git@github.com:")) {
    s = "github.com/" + s.slice("git@github.com:".length);
  } else if (s.toLowerCase().startsWith("ssh://git@github.com/")) {
    s = "github.com/" + s.slice("ssh://git@github.com/".length);
  }
  s = s.replace(/\.git$/i, "");
  if (!s.includes(".") && (s.match(/\//g) || []).length === 1) {
    s = "github.com/" + s;
  }
  return s.toLowerCase();
}
