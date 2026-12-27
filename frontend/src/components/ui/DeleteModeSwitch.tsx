import { AlertTriangle, RotateCcw } from "lucide-react";
import { cn } from "../../lib/utils";

interface DeleteModeSwitchProps {
  useRecycleBin: boolean;
  onChange: (useRecycleBin: boolean) => void;
  disabled?: boolean;
  size?: "sm" | "md";
}

export function DeleteModeSwitch({
  useRecycleBin,
  onChange,
  disabled,
  size = "sm",
}: DeleteModeSwitchProps) {
  const padCls = size === "sm" ? "px-2.5 py-1 text-[11px]" : "px-3 py-1.5 text-xs";

  return (
    <div
      role="group"
      aria-label="Deletion mode"
      className={cn(
        "inline-flex items-center rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)] p-0.5 shrink-0",
        disabled && "opacity-50 pointer-events-none"
      )}
    >
      <button
        type="button"
        aria-pressed={useRecycleBin}
        onClick={() => onChange(true)}
        className={cn(
          "inline-flex items-center gap-1.5 rounded-md border transition-colors cursor-pointer whitespace-nowrap",
          padCls,
          useRecycleBin
            ? "bg-emerald-500/15 text-emerald-600 dark:text-emerald-400 border-emerald-500/40 font-semibold shadow-xs"
            : "border-transparent text-[var(--text-muted)] hover:text-[var(--text-primary)]"
        )}
      >
        <RotateCcw className="h-3 w-3 shrink-0" />
        <span>Recycle Bin</span>
      </button>

      <button
        type="button"
        aria-pressed={!useRecycleBin}
        onClick={() => onChange(false)}
        className={cn(
          "inline-flex items-center gap-1.5 rounded-md border transition-colors cursor-pointer whitespace-nowrap",
          padCls,
          !useRecycleBin
            ? "bg-rose-500/20 text-rose-600 dark:text-rose-400 border-rose-500/50 font-semibold shadow-xs"
            : "border-transparent text-[var(--text-muted)] hover:text-[var(--text-primary)]"
        )}
      >
        <AlertTriangle className="h-3 w-3 shrink-0" />
        <span>Permanent Delete</span>
      </button>
    </div>
  );
}
