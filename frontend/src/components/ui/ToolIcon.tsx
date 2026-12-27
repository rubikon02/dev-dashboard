import { Code2, FolderOpen, Terminal } from "lucide-react";
import { cn } from "../../lib/utils";

interface ToolIconProps {
  toolId: string;
  className?: string;
}

function JetBrainsBadge({
  label,
  from,
  to,
  className,
}: {
  label: string;
  from: string;
  to: string;
  className?: string;
}) {
  return (
    <svg viewBox="0 0 24 24" className={cn("h-4 w-4 shrink-0", className)} aria-hidden="true">
      <defs>
        <linearGradient id={`jb-${label}`} x1="0%" y1="0%" x2="100%" y2="100%">
          <stop offset="0%" stopColor={from} />
          <stop offset="100%" stopColor={to} />
        </linearGradient>
      </defs>
      <rect x="1.5" y="1.5" width="21" height="21" rx="5" fill={`url(#jb-${label})`} />
      <rect x="4.5" y="4.5" width="15" height="15" rx="2.5" fill="#111114" />
      <text
        x="12"
        y="14.5"
        textAnchor="middle"
        fill="#ffffff"
        fontSize="8.2"
        fontWeight="700"
        fontFamily="system-ui, -apple-system, sans-serif"
      >
        {label}
      </text>
      <rect x="6.5" y="16.5" width="6" height="1.4" rx="0.7" fill="#ffffff" />
    </svg>
  );
}

export function ToolIcon({ toolId, className }: ToolIconProps) {
  const id = (toolId || "").toLowerCase();

  if (id === "explorer") {
    return <FolderOpen className={cn("h-4 w-4 shrink-0 text-amber-500", className)} />;
  }
  if (id === "terminal") {
    return <Terminal className={cn("h-4 w-4 shrink-0 text-emerald-500", className)} />;
  }

  if (id === "antigravity-ide" || id === "antigravity") {
    return (
      <svg viewBox="0 0 24 24" className={cn("h-4 w-4 shrink-0", className)} aria-hidden="true">
        <defs>
          <linearGradient id="ag-arch" x1="0%" y1="100%" x2="100%" y2="0%">
            <stop offset="0%" stopColor="#38bdf8" />
            <stop offset="48%" stopColor="#6366f1" />
            <stop offset="100%" stopColor="#f59e0b" />
          </linearGradient>
        </defs>
        <path
          d="M4.2 19.5C6.8 11.2 9.3 4.8 12 4.8c2.7 0 5.2 6.4 7.8 14.7"
          fill="none"
          stroke="url(#ag-arch)"
          strokeWidth="3.4"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
        <circle cx="12" cy="14.6" r="1.8" fill="#38bdf8" />
      </svg>
    );
  }

  if (id === "vscode") {
    return (
      <svg viewBox="0 0 24 24" className={cn("h-4 w-4 shrink-0", className)} aria-hidden="true">
        <path d="M17.2 2.4L9.1 9.8 4.4 6.2 2.6 7.4l4.2 4.6-4.2 4.6 1.8 1.2 4.7-3.6 8.1 7.4 4.2-2V4.4l-4.2-2z" fill="#007acc" />
        <path d="M17.2 2.4v19.2l4.2-2V4.4l-4.2-2z" fill="#22a6f2" />
        <path d="M17.2 7.3L11.6 12l5.6 4.7V7.3z" fill="#0a2540" opacity="0.28" />
      </svg>
    );
  }

  if (id === "cursor") {
    return (
      <svg viewBox="0 0 24 24" className={cn("h-4 w-4 shrink-0", className)} aria-hidden="true">
        <polygon points="12,2 21,7 21,17 12,22 3,17 3,7" fill="#27272a" stroke="#a1a1aa" strokeWidth="1.2" />
        <polygon points="12,2 21,7 12,12 3,7" fill="#e4e4e7" />
        <polygon points="12,12 21,7 21,17 12,22" fill="#71717a" />
      </svg>
    );
  }

  if (id === "unity" || id.startsWith("unity:")) {
    return (
      <svg viewBox="0 0 24 24" className={cn("h-4 w-4 shrink-0", className)} aria-hidden="true">
        <path
          d="M12 2.5l8 4.6v9.8l-8 4.6-8-4.6V7.1l8-4.6zm0 2.7L6.5 8.4 12 11.6l5.5-3.2L12 5.2zm-6.3 5v5.5l5 2.9v-5.5l-5-2.9zm12.6 0l-5 2.9v5.5l5-2.9v-5.5z"
          fill="#a78bfa"
        />
      </svg>
    );
  }

  if (id === "rider") return <JetBrainsBadge label="RD" from="#dd1265" to="#7c3aed" className={className} />;
  if (id === "webstorm") return <JetBrainsBadge label="WS" from="#06b6d4" to="#2563eb" className={className} />;
  if (id === "pycharm") return <JetBrainsBadge label="PC" from="#21d789" to="#facc15" className={className} />;
  if (id === "idea") return <JetBrainsBadge label="IJ" from="#fe315d" to="#087cfa" className={className} />;
  if (id === "clion") return <JetBrainsBadge label="CL" from="#21d789" to="#7c3aed" className={className} />;
  if (id === "datagrip") return <JetBrainsBadge label="DG" from="#22c55e" to="#06b6d4" className={className} />;
  if (id === "jetbrains-auto") return <JetBrainsBadge label="JB" from="#f97316" to="#ec4899" className={className} />;

  if (id === "studio") {
    return (
      <svg viewBox="0 0 24 24" className={cn("h-4 w-4 shrink-0", className)} aria-hidden="true">
        <rect x="2" y="2" width="20" height="20" rx="5" fill="#16a34a" />
        <path d="M12 5.5l5.2 12.2-2.2.8-1.4-3.3H10.4L9 18.5l-2.2-.8L12 5.5zm0 4.2l-1 2.7h2l-1-2.7z" fill="#ffffff" />
        <circle cx="12" cy="6.2" r="1.5" fill="#38bdf8" />
      </svg>
    );
  }

  return <Code2 className={cn("h-4 w-4 shrink-0 text-sky-500", className)} />;
}
