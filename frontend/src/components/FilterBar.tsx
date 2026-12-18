import * as React from "react";
import { AlignJustify, Rows3, Search, X } from "lucide-react";
import { cn, FilterPreset } from "../lib/utils";
import { Button, Input, Kbd } from "./ui/primitives";

interface FilterBarProps {
  search: string;
  onSearchChange: (v: string) => void;
  searchInputRef: React.RefObject<HTMLInputElement | null>;
  activeFilter: FilterPreset;
  onFilterChange: (f: FilterPreset) => void;
  githubUsername: string;
  counts: Record<FilterPreset, number>;
  density: "comfortable" | "compact";
  onToggleDensity: () => void;
}

export function FilterBar({
  search,
  onSearchChange,
  searchInputRef,
  activeFilter,
  onFilterChange,
  githubUsername,
  counts,
  density,
  onToggleDensity,
}: FilterBarProps) {
  const pills: { id: FilterPreset; label: string }[] = [
    { id: "all", label: "All" },
    { id: "mine", label: `Mine (${githubUsername || "rubikon02"})` },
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
    <div className="flex flex-col md:flex-row md:items-center justify-between gap-2.5">
      <div className="relative w-full md:w-72 shrink-0">
        <Search className="h-3.5 w-3.5 text-[var(--text-muted)] absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none" />
        <Input
          ref={searchInputRef}
          value={search}
          onChange={(e) => onSearchChange(e.target.value)}
          placeholder="Filter by name, stack, branch, note..."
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

      <div className="flex items-center gap-1 overflow-x-auto pb-0.5 flex-1">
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
  );
}
