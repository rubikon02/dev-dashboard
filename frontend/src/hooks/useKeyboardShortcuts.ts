import { useEffect } from "react";

export interface ShortcutHandlers {
  disabled: boolean; // true when a modal like CommandPalette or Settings is open
  drawerOpen: boolean;
  onOpenCommandPalette: () => void;
  onOpenShortcuts: () => void;
  onOpenSettings: () => void;
  onRescan: () => void;
  onFetchAll: () => void;
  onFocusSearch: () => void;
  onSwitchView: (idx: 1 | 2 | 3 | 4 | 5 | 6) => void;
  onEscape: () => void;
  onMoveSelection: (delta: number) => void;
  onOpenDrawer: () => void;
  onQuickAction: (action: "ide" | "explorer" | "terminal" | "github" | "fetch" | "cleanup" | "pin") => void;
}

function isEditableTarget(el: EventTarget | null): boolean {
  if (!(el instanceof HTMLElement)) return false;
  const tag = el.tagName.toLowerCase();
  if (tag === "input" || tag === "textarea" || tag === "select") return true;
  return el.isContentEditable;
}

export function useKeyboardShortcuts(h: ShortcutHandlers) {
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const key = e.key.toLowerCase();

      // Always-available global chords
      if ((e.ctrlKey || e.metaKey) && key === "k") {
        e.preventDefault();
        h.onOpenCommandPalette();
        return;
      }
      if ((e.ctrlKey || e.metaKey) && (key === "/" || e.key === "?")) {
        e.preventDefault();
        h.onOpenShortcuts();
        return;
      }
      if ((e.ctrlKey || e.metaKey) && key === ",") {
        e.preventDefault();
        h.onOpenSettings();
        return;
      }
      if ((e.ctrlKey || e.metaKey) && key === "r") {
        e.preventDefault();
        h.onRescan();
        return;
      }

      if (e.key === "Escape") {
        h.onEscape();
        return;
      }

      if (h.disabled) return;
      if (isEditableTarget(e.target)) return;

      // View switching 1 / 2 / 3 (only when no modifiers and drawer not capturing)
      if (!e.ctrlKey && !e.altKey && !e.metaKey) {
        if (e.key === "?") {
          e.preventDefault();
          h.onOpenShortcuts();
          return;
        }
        if (e.key === "/") {
          e.preventDefault();
          h.onFocusSearch();
          return;
        }
        if (e.key === "1") {
          e.preventDefault();
          h.onSwitchView(1);
          return;
        }
        if (e.key === "2") {
          e.preventDefault();
          h.onSwitchView(2);
          return;
        }
        if (e.key === "3") {
          e.preventDefault();
          h.onSwitchView(3);
          return;
        }
        if (e.key === "4") {
          e.preventDefault();
          h.onSwitchView(4);
          return;
        }
        if (e.key === "5") {
          e.preventDefault();
          h.onSwitchView(5);
          return;
        }
        if (e.key === "6") {
          e.preventDefault();
          h.onSwitchView(6);
          return;
        }
        if (e.shiftKey && key === "f") {
          e.preventDefault();
          h.onFetchAll();
          return;
        }
      }

      if (h.drawerOpen || e.ctrlKey || e.altKey || e.metaKey) return;

      switch (key) {
        case "arrowdown":
        case "j":
          e.preventDefault();
          h.onMoveSelection(1);
          break;
        case "arrowup":
        case "k":
          e.preventDefault();
          h.onMoveSelection(-1);
          break;
        case "enter":
          e.preventDefault();
          h.onOpenDrawer();
          break;
        case "o":
          e.preventDefault();
          h.onQuickAction("ide");
          break;
        case "e":
          e.preventDefault();
          h.onQuickAction("explorer");
          break;
        case "t":
          e.preventDefault();
          h.onQuickAction("terminal");
          break;
        case "g":
          e.preventDefault();
          h.onQuickAction("github");
          break;
        case "f":
          e.preventDefault();
          h.onQuickAction("fetch");
          break;
        case "c":
          e.preventDefault();
          h.onQuickAction("cleanup");
          break;
        case "p":
          e.preventDefault();
          h.onQuickAction("pin");
          break;
      }
    };

    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [h]);
}
