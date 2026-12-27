import * as React from "react";
import { AlignJustify, Layers, Rows3, Search, Sparkles, X } from "lucide-react";
import { CategoryMetaDef, CATEGORY_COLOR_CLASSES } from "../lib/categories";
import { cn, FilterPreset, GroupByMode } from "../lib/utils";
import { Button, Input, Kbd } from "./ui/primitives";

interface FilterBarProps {
  search: string;
  onSearchChange: (v: string) => void;
  searchInputRef: React.RefObject<HTMLInputElement | null>;
  activeFilter: FilterPreset;
  onFilterChange: (f: FilterPreset) => void;
  githubUsername: string;
  counts: Record<FilterPreset, number>;
  categories: CategoryMetaDef[];
  activeCategory: string;
  onCategoryChange: (c: string) => void;
  categoryCounts: Record<string, number>;
  groupBy: GroupByMode;
  onGroupByChange: (g: GroupByMode) => void;
  onOpenAutoOrganize: () => void;
  density: "comfortable" | "compact";
  onToggleDensity: () => void;
  scanSummary?: string;
}

export function FilterBar({
  search,
  onSearchChange,
  searchInputRef,
  activeFilter,
  onFilterChange,
  githubUsername,
  counts,
  categories,
  activeCategory,
  onCategoryChange,
  categoryCounts,
  groupBy,
  onGroupByChange,
  onOpenAutoOrganize,
  density,
  onToggleDensity,
  scanSummary,
}: FilterBarProps) {
  const pills: { id: FilterPreset; label: string }[] = [
    { id: "all", label: "All" },
    { id: "mine", label: githubUsername ? `Mine (${githubUsername})` : "Mine" },
    { id: "external", label: "External" },
    { id: "backed_up", label: "Backed Up" },
    { id: "needs_push", label: "Needs Push" },
    { id: "local_only", label: "Local Only" },
    { id: "no_git", label: "No Git" },
    { id: "remote_updates", label: "Remote Updates" },
    { id: "heavy", label: "> 1 GB" },
    { id: "stale", label: "Stale >90d" },
    { id: "hidden", label: "Hidden / Tools" },
  ];

  return (
    <div className="space-y-2">
      <div className="flex flex-col md:flex-row md:items-center justify-between gap-2.5">
        <div className="relative w-full md:w-60 lg:w-72 shrink-0">
          <Search className="h-3.5 w-3.5 text-[var(--text-muted)] absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none" />
          <Input
            ref={searchInputRef}
            value={search}
            onChange={(e) => onSearchChange(e.target.value)}
            placeholder="Filter by name, subject, stack, sem..."
            className="pl-8 pr-12"
          />
          {search ? (
            <button
              onClick={() => onSearchChange("")}
              className="absolute right-2 top-1/2 -translate-y-1/2 text-[var(--text-muted)] hover:text-[var(--text-primary)] cursor-pointer"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          ) : (
            <span className="absolute right-2 top-1/2 -translate-y-1/2 pointer-events-none">
              <Kbd>/</Kbd>
            </span>
          )}
        </div>

        <div className="flex items-center gap-1 overflow-x-auto pb-0.5 min-w-0 flex-1">
          {pills.map((p) => {
            const active = activeFilter === p.id;
            const cnt = counts[p.id] ?? 0;
            return (
              <button
                key={p.id}
                onClick={() => onFilterChange(p.id)}
                className={cn(
                  "inline-flex items-center gap-1.5 rounded-md px-2.5 py-1 text-[11px] font-medium whitespace-nowrap transition-colors cursor-pointer border",
                  active
                    ? "bg-sky-600/15 text-sky-600 dark:text-sky-300 border-sky-500/40"
                    : "bg-[var(--bg-surface)] text-[var(--text-secondary)] border-[var(--border-subtle)] hover:text-[var(--text-primary)] hover:border-[var(--border-strong)]"
                )}
              >
                <span>{p.label}</span>
                <span className="tabular-nums opacity-70">{cnt}</span>
              </button>
            );
          })}
        </div>

        <Button
          variant="default"
          size="icon"
          onClick={onToggleDensity}
          title={density === "compact" ? "Switch to comfortable rows" : "Switch to compact rows"}
        >
          {density === "compact" ? (
            <Rows3 className="h-3.5 w-3.5" />
          ) : (
            <AlignJustify className="h-3.5 w-3.5" />
          )}
        </Button>
      </div>

      {/* Category & Organization bar */}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-1 overflow-x-auto pb-0.5">
          <button
            onClick={() => onCategoryChange("all")}
            className={cn(
              "inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[10px] font-medium whitespace-nowrap border cursor-pointer",
              activeCategory === "all"
                ? "border-[var(--border-strong)] bg-[var(--bg-elevated)] text-[var(--text-primary)]"
                : "border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-muted)] hover:text-[var(--text-primary)]"
            )}
          >
            All Categories
          </button>
          {categories.map((c) => {
            const active = activeCategory === c.id;
            const cnt = categoryCounts[c.id] ?? 0;
            const colorCls = CATEGORY_COLOR_CLASSES[c.color] || CATEGORY_COLOR_CLASSES.neutral;
            return (
              <button
                key={c.id}
                onClick={() => onCategoryChange(active ? "all" : c.id)}
                className={cn(
                  "inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[10px] font-medium whitespace-nowrap border cursor-pointer transition-colors",
                  active
                    ? colorCls
                    : "border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                )}
              >
                <span>{c.label}</span>
                <span className="tabular-nums opacity-70">{cnt}</span>
              </button>
            );
          })}
          <button
            onClick={() => onCategoryChange(activeCategory === "none" ? "all" : "none")}
            className={cn(
              "inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[10px] font-medium whitespace-nowrap border cursor-pointer",
              activeCategory === "none"
                ? "border-amber-500/40 bg-amber-500/15 text-amber-500"
                : "border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-muted)] hover:text-[var(--text-primary)]"
            )}
          >
            <span>Uncategorized</span>
            <span className="tabular-nums opacity-70">{categoryCounts["none"] ?? 0}</span>
          </button>
        </div>

        <div className="flex items-center gap-2 shrink-0">
          {scanSummary && (
            <span className="text-[11px] text-[var(--text-muted)] tabular-nums whitespace-nowrap hidden sm:inline">
              {scanSummary}
            </span>
          )}
          <div className="inline-flex items-center gap-1 text-[11px] text-[var(--text-muted)]">
            <Layers className="h-3 w-3" />
            <select
              value={groupBy}
              onChange={(e) => onGroupByChange(e.target.value as GroupByMode)}
              className="h-6 rounded border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-1.5 text-[11px] text-[var(--text-secondary)]"
            >
              <option value="none">No grouping</option>
              <option value="category">Group by Category</option>
              <option value="semester">Group by Semester</option>
            </select>
          </div>
          <Button size="sm" variant="outline" onClick={onOpenAutoOrganize} className="h-6 px-2 text-[11px]">
            <Sparkles className="h-3 w-3 text-sky-500" />
            Auto-Organize
          </Button>
        </div>
      </div>
    </div>
  );
}
