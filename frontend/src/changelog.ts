export interface ChangelogEntry {
  version: string;
  date: string;
  title: string;
  highlights: string[];
}

export const APP_VERSION = "0.1.0";
export const SEEN_VERSION_STORAGE_KEY = "dd_seen_version";

export const CHANGELOG: ChangelogEntry[] = [
  {
    version: "0.1.0",
    date: "2026-12-27",
    title: "Pierwsze wydanie publiczne (v0.1.0) — Cross-platform, Updater & Polish UI",
    highlights: [
      "Szybki skaner dysku (Win32 FindFirstFileExW na Windows, os.ReadDir na macOS/Linux) z interaktywną treemapą WizTree-style, wyrównanym drzewem folderów i zawsze widocznymi akcjami oraz przyciskiem Project Details.",
      "Ścisły audyt backupów Git (remotes, staged/modified/untracked, stashes, unpushed na wszystkich branchach, detached HEAD), mapa aktywności (heatmapa) oraz równoległy Mass Fetch.",
      "GitHub Organizer & README Generator: automatyczne wykrywanie konta z `gh auth status`, profile organizacji (`Universal / Neutral` i `AGH ISI (PL)`), wizard publikacji repo, edytor opisów/tagów oraz generowanie README (szablon lub CLI AI: Gemini, Claude, Codex).",
      "Space Optimizer: sortowanie po rozmiarze, wieku (dni), liczbie plików i nazwie oraz czytelny 2-stanowy przełącznik `Recycle Bin` vs `Permanent Delete`.",
      "Inteligentny inspektor serwerów i portów: rozróżnia strony WWW (z odczytem `<title>`), API/TCP i porty systemowe oraz mapuje procesy nadrzędne na konkretne projekty.",
      "AI Usage & Quota Advisor: analiza tokenów Antigravity i opcjonalnego Local AI (OpenCode / local Claude), cykle 5h i tygodniowe z kalibracją, wykresy Orchestrator (planner/executor) z podziałem na efforty, ROI subskrypcji oraz automatyczne mapowanie rozmów rozpoczętych poza folderem.",
      "Gotowość na macOS i Linuxa: wydzielone warstwy platformowe (`sysproc`, `scanner`, `deleter`, `launcher`, `runner`) oraz szerokie wykrywanie ścieżek AI/CLI (Homebrew, `~/.local/bin`, `~/.bun/bin`, XDG, `~/Library/Application Support`).",
      "Nowy Changelog w nagłówku (z kropką nieprzeczytanych zmian / dostępnej aktualizacji) oraz sprawdzanie wydań na GitHubie z przyciskiem aktualizacji.",
    ],
  },
];
