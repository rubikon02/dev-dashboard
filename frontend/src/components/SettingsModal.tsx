import { useEffect, useState } from "react";
import * as Dialog from "@radix-ui/react-dialog";
import { FolderPlus, Settings, Trash2, X } from "lucide-react";
import { PickDirectoryDialog } from "../../wailsjs/go/main/App";
import { types } from "../../wailsjs/go/models";
import { Badge, Button, Input, Switch } from "./ui/primitives";

interface SettingsModalProps {
  open: boolean;
  onOpenChange: (v: boolean) => void;
  config: types.AppConfig | null;
  detectedIDEs: types.DetectedIDE[];
  onSaveConfig: (cfg: types.AppConfig, rescan: boolean) => Promise<types.AppConfig>;
}

export function SettingsModal({
  open,
  onOpenChange,
  config,
  detectedIDEs,
  onSaveConfig,
}: SettingsModalProps) {
  const [rootDirs, setRootDirs] = useState<string[]>([]);
  const [githubUser, setGithubUser] = useState("");
  const [containerDirs, setContainerDirs] = useState<string[]>([]);
  const [customIDEs, setCustomIDEs] = useState<Record<string, string>>({});
  const [autoScanOnStartup, setAutoScanOnStartup] = useState(true);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (!open || !config) return;
    setRootDirs(config.rootDirs || []);
    setGithubUser(config.githubUsername || "rubikon02");
    setContainerDirs(config.containerDirs || []);
    setCustomIDEs({ ...(config.customIdePaths || {}) });
    setAutoScanOnStartup(config.autoScanOnStartup ?? true);
  }, [open, config]);

  if (!config) return null;

  const handleAddRoot = async () => {
    try {
      const picked = await PickDirectoryDialog();
      if (picked && !rootDirs.some((r) => r.toLowerCase() === picked.toLowerCase())) {
        setRootDirs((prev) => [...prev, picked]);
      }
    } catch {
      // cancelled
    }
  };

  const handleSave = async () => {
    setSaving(true);
    try {
      const nextRoots = rootDirs.length > 0 ? rootDirs : ["C:\\dev"];
      const nextUser = githubUser.trim() || "rubikon02";
      const rootsChanged =
        JSON.stringify(nextRoots) !== JSON.stringify(config.rootDirs || []) ||
        JSON.stringify(containerDirs) !== JSON.stringify(config.containerDirs || []) ||
        nextUser !== (config.githubUsername || "rubikon02");

      const next = types.AppConfig.createFrom({
        ...config,
        rootDirs: nextRoots,
        githubUsername: nextUser,
        containerDirs,
        customIdePaths: customIDEs,
        autoScanOnStartup,
      });
      await onSaveConfig(next, rootsChanged);
      onOpenChange(false);
    } finally {
      setSaving(false);
    }
  };

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-black/55 backdrop-blur-[2px]" />
        <Dialog.Content className="fixed left-1/2 top-1/2 z-50 w-full max-w-2xl max-h-[85vh] -translate-x-1/2 -translate-y-1/2 rounded-xl border border-[var(--border-strong)] bg-[var(--bg-surface)] shadow-2xl flex flex-col outline-none">
          <div className="px-5 py-3.5 border-b border-[var(--border-subtle)] flex items-center justify-between">
            <div className="flex items-center gap-2">
              <Settings className="h-4 w-4 text-sky-500" />
              <Dialog.Title className="text-sm font-semibold">Workspace Settings</Dialog.Title>
            </div>
            <Button variant="ghost" size="icon" onClick={() => onOpenChange(false)}>
              <X className="h-4 w-4" />
            </Button>
          </div>

          <div className="flex-1 overflow-y-auto p-5 space-y-5 text-xs">
            {/* Root Directories */}
            <div className="space-y-2">
              <div className="flex items-center justify-between">
                <label className="font-semibold">Workspace Root Folders</label>
                <Button size="sm" onClick={handleAddRoot}>
                  <FolderPlus className="h-3.5 w-3.5" /> Add Folder
                </Button>
              </div>
              <div className="space-y-1.5">
                {rootDirs.map((dir) => (
                  <div
                    key={dir}
                    className="flex items-center justify-between rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-3 py-1.5 font-mono"
                  >
                    <span>{dir}</span>
                    {rootDirs.length > 1 && (
                      <Button
                        variant="ghost"
                        size="icon"
                        onClick={() => setRootDirs((prev) => prev.filter((r) => r !== dir))}
                      >
                        <Trash2 className="h-3.5 w-3.5 text-rose-500" />
                      </Button>
                    )}
                  </div>
                ))}
              </div>
            </div>

            {/* GitHub Username */}
            <div className="space-y-1.5">
              <label className="font-semibold">GitHub Username (for ownership badge)</label>
              <Input
                value={githubUser}
                onChange={(e) => setGithubUser(e.target.value)}
                placeholder="rubikon02"
              />
            </div>

            {/* Auto-scan on startup */}
            <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-3.5 py-3 flex items-center justify-between gap-4">
              <div>
                <div className="font-semibold">Auto-scan workspace on startup</div>
                <div className="text-[11px] text-[var(--text-muted)] mt-0.5">
                  When disabled, opens instantly from local cache with zero startup CPU. Press Ctrl+R anytime to refresh.
                </div>
              </div>
              <Switch checked={autoScanOnStartup} onCheckedChange={setAutoScanOnStartup} />
            </div>

            {/* Container Folders */}
            {containerDirs.length > 0 && (
              <div className="space-y-1.5">
                <label className="font-semibold">Expanded Container Folders</label>
                <div className="space-y-1">
                  {containerDirs.map((c) => (
                    <div
                      key={c}
                      className="flex items-center justify-between rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-3 py-1.5 font-mono"
                    >
                      <span>{c}</span>
                      <Button
                        variant="ghost"
                        size="icon"
                        onClick={() =>
                          setContainerDirs((prev) => prev.filter((x) => x !== c))
                        }
                      >
                        <Trash2 className="h-3.5 w-3.5 text-rose-500" />
                      </Button>
                    </div>
                  ))}
                </div>
              </div>
            )}

            {/* Detected IDEs */}
            <div className="space-y-2">
              <label className="font-semibold">Detected IDEs & Unity Editors</label>
              <div className="rounded-lg border border-[var(--border-subtle)] divide-y divide-[var(--border-subtle)] bg-[var(--bg-canvas)]">
                {detectedIDEs.map((ide) => (
                  <div key={ide.id} className="px-3 py-2 space-y-1">
                    <div className="flex items-center justify-between">
                      <span className="font-medium">{ide.name}</span>
                      {ide.found ? (
                        <Badge tone="emerald">Detected</Badge>
                      ) : (
                        <Badge tone="neutral">Not Found</Badge>
                      )}
                    </div>
                    {ide.path && (
                      <div className="font-mono text-[10px] text-[var(--text-muted)] truncate">
                        {ide.path}
                      </div>
                    )}
                    {!ide.found && ide.kind !== "unity" && (
                      <Input
                        value={customIDEs[ide.id] || ""}
                        onChange={(e) =>
                          setCustomIDEs((prev) => ({ ...prev, [ide.id]: e.target.value }))
                        }
                        placeholder={`Optional custom path to ${ide.name} executable...`}
                        className="h-7 text-[11px]"
                      />
                    )}
                  </div>
                ))}
              </div>
            </div>
          </div>

          <div className="px-5 py-3 border-t border-[var(--border-subtle)] flex justify-end gap-2">
            <Button variant="ghost" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button variant="primary" disabled={saving} onClick={handleSave}>
              {saving ? "Saving..." : "Save & Rescan"}
            </Button>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
