import * as Dialog from "@radix-ui/react-dialog";
import { Keyboard, X } from "lucide-react";
import { Button, Kbd } from "./ui/primitives";

interface ShortcutsModalProps {
  open: boolean;
  onOpenChange: (v: boolean) => void;
}

export function ShortcutsModal({ open, onOpenChange }: ShortcutsModalProps) {
  const groups = [
    {
      title: "Global & Navigation",
      items: [
        { keys: ["Ctrl", "K"], desc: "Open Command Palette" },
        { keys: ["Ctrl", "/"], desc: "Show / hide this cheatsheet (or ?)" },
        { keys: ["Ctrl", ","], desc: "Open Settings" },
        { keys: ["Ctrl", "R"], desc: "Rescan workspace disk & git" },
        { keys: ["Shift", "F"], desc: "Mass fetch all repositories" },
        { keys: ["/"], desc: "Focus search filter input" },
        { keys: ["1", "2", "3", "4", "5", "6"], desc: "Switch Projects / Disk / Optimizer / Activity / GitHub / AI Usage" },
        { keys: ["Esc"], desc: "Close drawer / modal / clear focus" },
      ],
    },
    {
      title: "Selected Project Row",
      items: [
        { keys: ["↓ / ↑", "or j / k"], desc: "Move row selection" },
        { keys: ["Enter"], desc: "Open project detail drawer" },
        { keys: ["o"], desc: "Open in recommended IDE" },
        { keys: ["e"], desc: "Open in Windows File Explorer" },
        { keys: ["t"], desc: "Open in Windows Terminal" },
        { keys: ["g"], desc: "Open remote on GitHub / Web" },
        { keys: ["f"], desc: "Fetch selected repository" },
        { keys: ["c"], desc: "Open Cleanup artifacts tab" },
        { keys: ["p"], desc: "Pin / unpin project" },
      ],
    },
  ];

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-black/55 backdrop-blur-[2px]" />
        <Dialog.Content className="fixed left-1/2 top-1/2 z-50 w-full max-w-2xl -translate-x-1/2 -translate-y-1/2 rounded-xl border border-[var(--border-strong)] bg-[var(--bg-surface)] p-5 shadow-2xl outline-none">
          <div className="flex items-center justify-between pb-3 border-b border-[var(--border-subtle)]">
            <div className="flex items-center gap-2">
              <Keyboard className="h-4 w-4 text-sky-500" />
              <Dialog.Title className="text-sm font-semibold">Keyboard Shortcuts</Dialog.Title>
            </div>
            <Button variant="ghost" size="icon" onClick={() => onOpenChange(false)}>
              <X className="h-4 w-4" />
            </Button>
          </div>

          <div className="grid grid-cols-1 md:grid-cols-2 gap-6 pt-4">
            {groups.map((g) => (
              <div key={g.title} className="space-y-2.5">
                <h3 className="text-[11px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                  {g.title}
                </h3>
                <div className="space-y-2">
                  {g.items.map((it) => (
                    <div
                      key={it.desc}
                      className="flex items-center justify-between gap-2 text-xs"
                    >
                      <span className="text-[var(--text-secondary)]">{it.desc}</span>
                      <div className="flex items-center gap-1 shrink-0">
                        {it.keys.map((k) => (
                          <Kbd key={k}>{k}</Kbd>
                        ))}
                      </div>
                    </div>
                  ))}
                </div>
              </div>
            ))}
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
