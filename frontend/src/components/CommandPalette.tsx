import { useEffect, useState } from "react";
import * as Dialog from "@radix-ui/react-dialog";
import { Command } from "cmdk";
import {
  Activity,
  ArrowLeft,
  Cloud,
  Cpu,
  DownloadCloud,
  ExternalLink,
  FolderOpen,
  HardDrive,
  Keyboard,
  Moon,
  RefreshCw,
  Search,
  Settings,
  Sparkles,
  Terminal,
} from "lucide-react";
import { types } from "../../wailsjs/go/models";
import { AppView, DrawerTab, formatBytes, ideDisplayName } from "../lib/utils";
import { Badge, Kbd } from "./ui/primitives";

interface CommandPaletteProps {
  open: boolean;
  onOpenChange: (v: boolean) => void;
  projects: types.Project[];
  onSwitchView: (v: AppView) => void;
  onFetchAll: () => void;
  onRescan: () => void;
  onToggleTheme: () => void;
  onOpenShortcuts: () => void;
  onOpenSettings: () => void;
  onOpenTool: (projectPath: string, toolID: string) => void;
  onOpenURL: (url: string) => void;
  onOpenDrawer: (p: types.Project, tab?: DrawerTab) => void;
  onFetchRepo: (projectPath: string) => void;
}

export function CommandPalette({
  open,
  onOpenChange,
  projects,
  onSwitchView,
  onFetchAll,
  onRescan,
  onToggleTheme,
  onOpenShortcuts,
  onOpenSettings,
  onOpenTool,
  onOpenURL,
  onOpenDrawer,
  onFetchRepo,
}: CommandPaletteProps) {
  const [search, setSearch] = useState("");
  const [activeProject, setActiveProject] = useState<types.Project | null>(null);

  useEffect(() => {
    if (!open) {
      setSearch("");
      setActiveProject(null);
    }
  }, [open]);

  const closeAndRun = (fn: () => void) => {
    onOpenChange(false);
    fn();
  };

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-black/55 backdrop-blur-[2px]" />
        <Dialog.Content className="fixed left-1/2 top-[15%] z-50 w-full max-w-xl -translate-x-1/2 rounded-xl border border-[var(--border-strong)] bg-[var(--bg-surface)] shadow-2xl overflow-hidden outline-none">
          <Dialog.Title className="sr-only">Command Palette</Dialog.Title>
          <Command
            className="flex flex-col"
            onKeyDown={(e) => {
              if (e.key === "Backspace" && !search && activeProject) {
                e.preventDefault();
                setActiveProject(null);
              }
            }}
          >
            <div className="flex items-center gap-2 border-b border-[var(--border-subtle)] px-3.5 py-2.5">
              {activeProject ? (
                <button
                  onClick={() => setActiveProject(null)}
                  className="inline-flex items-center gap-1 rounded bg-[var(--bg-elevated)] px-2 py-0.5 text-xs font-medium text-[var(--text-primary)] cursor-pointer"
                >
                  <ArrowLeft className="h-3 w-3" />
                  {activeProject.name}
                </button>
              ) : (
                <Search className="h-4 w-4 text-[var(--text-muted)] shrink-0" />
              )}
              <Command.Input
                value={search}
                onValueChange={setSearch}
                placeholder={
                  activeProject
                    ? `Action for ${activeProject.name}...`
                    : "Jump to project or run command..."
                }
                className="flex-1 bg-transparent text-sm text-[var(--text-primary)] placeholder:text-[var(--text-muted)] outline-none"
              />
              <Kbd>Esc</Kbd>
            </div>

            <Command.List className="max-h-80 overflow-y-auto p-1.5 text-xs">
              <Command.Empty className="py-8 text-center text-[var(--text-muted)]">
                No matching commands or projects.
              </Command.Empty>

              {activeProject ? (
                <Command.Group heading={`Actions — ${activeProject.name}`}>
                  <CommandItem
                    onSelect={() =>
                      closeAndRun(() =>
                        onOpenTool(
                          activeProject.path,
                          activeProject.recommendedIde || "antigravity-ide"
                        )
                      )
                    }
                    icon={<Sparkles className="h-3.5 w-3.5 text-sky-500" />}
                    label={`Open in ${ideDisplayName(activeProject.recommendedIde || "antigravity-ide")}`}
                    shortcut="O"
                  />
                  <CommandItem
                    onSelect={() => closeAndRun(() => onOpenTool(activeProject.path, "antigravity-ide"))}
                    icon={<Sparkles className="h-3.5 w-3.5" />}
                    label="Open in Antigravity IDE"
                  />
                  <CommandItem
                    onSelect={() => closeAndRun(() => onOpenTool(activeProject.path, "vscode"))}
                    icon={<Sparkles className="h-3.5 w-3.5" />}
                    label="Open in VS Code"
                  />
                  {activeProject.unityVersion && (
                    <CommandItem
                      onSelect={() => closeAndRun(() => onOpenTool(activeProject.path, "unity"))}
                      icon={<Sparkles className="h-3.5 w-3.5 text-violet-500" />}
                      label={`Open in Unity ${activeProject.unityVersion}`}
                    />
                  )}
                  <CommandItem
                    onSelect={() => closeAndRun(() => onOpenTool(activeProject.path, "jetbrains-auto"))}
                    icon={<Sparkles className="h-3.5 w-3.5" />}
                    label="Open in JetBrains IDE (auto)"
                  />
                  <CommandItem
                    onSelect={() => closeAndRun(() => onOpenTool(activeProject.path, "explorer"))}
                    icon={<FolderOpen className="h-3.5 w-3.5 text-sky-500" />}
                    label="Open in File Explorer"
                    shortcut="E"
                  />
                  <CommandItem
                    onSelect={() => closeAndRun(() => onOpenTool(activeProject.path, "terminal"))}
                    icon={<Terminal className="h-3.5 w-3.5 text-emerald-500" />}
                    label="Open in Terminal"
                    shortcut="T"
                  />
                  {activeProject.git?.webUrl && (
                    <CommandItem
                      onSelect={() => closeAndRun(() => onOpenURL(activeProject.git.webUrl))}
                      icon={<ExternalLink className="h-3.5 w-3.5" />}
                      label="Open on GitHub / Web"
                      shortcut="G"
                    />
                  )}
                  {activeProject.git?.hasRemote && (
                    <CommandItem
                      onSelect={() => closeAndRun(() => onFetchRepo(activeProject.path))}
                      icon={<RefreshCw className="h-3.5 w-3.5" />}
                      label="Fetch Remote"
                      shortcut="F"
                    />
                  )}
                  <CommandItem
                    onSelect={() => closeAndRun(() => onOpenDrawer(activeProject, "disk"))}
                    icon={<HardDrive className="h-3.5 w-3.5" />}
                    label="Inspect Disk & Subfolders"
                  />
                  <CommandItem
                    onSelect={() => closeAndRun(() => onOpenDrawer(activeProject, "cleanup"))}
                    icon={<Sparkles className="h-3.5 w-3.5 text-amber-500" />}
                    label="Clean Artifacts"
                    shortcut="C"
                  />
                </Command.Group>
              ) : (
                <>
                  <Command.Group heading="Global Commands" className="mb-1">
                    <CommandItem
                      onSelect={() => closeAndRun(onFetchAll)}
                      icon={<DownloadCloud className="h-3.5 w-3.5 text-sky-500" />}
                      label="Fetch All Repositories"
                      shortcut="⇧F"
                    />
                    <CommandItem
                      onSelect={() => closeAndRun(onRescan)}
                      icon={<RefreshCw className="h-3.5 w-3.5" />}
                      label="Rescan Workspace Disk & Git"
                      shortcut="Ctrl+R"
                    />
                    <CommandItem
                      onSelect={() => closeAndRun(() => onSwitchView("projects"))}
                      icon={<FolderOpen className="h-3.5 w-3.5" />}
                      label="View: Projects"
                      shortcut="1"
                    />
                    <CommandItem
                      onSelect={() => closeAndRun(() => onSwitchView("disk"))}
                      icon={<HardDrive className="h-3.5 w-3.5" />}
                      label="View: Global Disk Explorer"
                      shortcut="2"
                    />
                    <CommandItem
                      onSelect={() => closeAndRun(() => onSwitchView("optimizer"))}
                      icon={<Sparkles className="h-3.5 w-3.5 text-amber-500" />}
                      label="View: Space Optimizer"
                      shortcut="3"
                    />
                    <CommandItem
                      onSelect={() => closeAndRun(() => onSwitchView("activity"))}
                      icon={<Activity className="h-3.5 w-3.5 text-emerald-500" />}
                      label="View: Activity Heatmap"
                      shortcut="4"
                    />
                    <CommandItem
                      onSelect={() => closeAndRun(() => onSwitchView("github"))}
                      icon={<Cloud className="h-3.5 w-3.5 text-sky-500" />}
                      label="View: GitHub Cloud & Clone"
                      shortcut="5"
                    />
                    <CommandItem
                      onSelect={() => closeAndRun(() => onSwitchView("ai"))}
                      icon={<Cpu className="h-3.5 w-3.5 text-violet-500" />}
                      label="View: AI Usage & Quotas"
                      shortcut="6"
                    />
                    <CommandItem
                      onSelect={() => closeAndRun(onToggleTheme)}
                      icon={<Moon className="h-3.5 w-3.5" />}
                      label="Toggle Dark / Light Theme"
                    />
                    <CommandItem
                      onSelect={() => closeAndRun(onOpenShortcuts)}
                      icon={<Keyboard className="h-3.5 w-3.5" />}
                      label="Keyboard Shortcuts Cheatsheet"
                      shortcut="Ctrl+/"
                    />
                    <CommandItem
                      onSelect={() => closeAndRun(onOpenSettings)}
                      icon={<Settings className="h-3.5 w-3.5" />}
                      label="Open Settings"
                      shortcut="Ctrl+,"
                    />
                  </Command.Group>

                  <Command.Group heading="Projects">
                    {projects.map((p) => (
                      <Command.Item
                        key={p.path}
                        value={`${p.name} ${p.note} ${p.stacks?.join(" ")} ${p.git?.currentBranch || ""}`}
                        onSelect={() => {
                          setSearch("");
                          setActiveProject(p);
                        }}
                        className="flex items-center justify-between gap-2 rounded-md px-2.5 py-2 cursor-pointer aria-selected:bg-[var(--bg-elevated)]"
                      >
                        <div className="flex items-center gap-2 min-w-0">
                          <span className="font-medium truncate">{p.name}</span>
                          {p.unityVersion && <Badge tone="violet">Unity {p.unityVersion}</Badge>}
                          {p.note && (
                            <span className="text-[11px] text-[var(--text-muted)] truncate">
                              {p.note}
                            </span>
                          )}
                        </div>
                        <span className="text-[11px] text-[var(--text-secondary)] tabular-nums shrink-0">
                          {formatBytes(p.totalBytes)}
                        </span>
                      </Command.Item>
                    ))}
                  </Command.Group>
                </>
              )}
            </Command.List>
          </Command>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}

function CommandItem({
  icon,
  label,
  shortcut,
  onSelect,
}: {
  icon: React.ReactNode;
  label: string;
  shortcut?: string;
  onSelect: () => void;
}) {
  return (
    <Command.Item
      onSelect={onSelect}
      className="flex items-center justify-between gap-2 rounded-md px-2.5 py-2 cursor-pointer aria-selected:bg-[var(--bg-elevated)]"
    >
      <span className="flex items-center gap-2">
        {icon}
        <span>{label}</span>
      </span>
      {shortcut && <Kbd>{shortcut}</Kbd>}
    </Command.Item>
  );
}
