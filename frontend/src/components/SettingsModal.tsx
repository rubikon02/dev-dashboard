import { useEffect, useState } from "react";
import * as Dialog from "@radix-ui/react-dialog";
import {
  CheckCircle2,
  Cpu,
  FolderPlus,
  Plus,
  RefreshCw,
  Settings,
  Trash2,
  X,
} from "lucide-react";
import { GetDefaultReadmePrompt, PickDirectoryDialog } from "../../wailsjs/go/main/App";
import { types } from "../../wailsjs/go/models";
import { CATEGORY_COLOR_CLASSES, DEFAULT_CATEGORIES, ORG_PROFILES } from "../lib/categories";
import { cn } from "../lib/utils";
import { Badge, Button, Input, Switch } from "./ui/primitives";

interface SettingsModalProps {
  open: boolean;
  onOpenChange: (v: boolean) => void;
  config: types.AppConfig | null;
  detectedIDEs: types.DetectedIDE[];
  envStatus: types.EnvironmentStatus | null;
  onRefreshEnvStatus: () => Promise<types.EnvironmentStatus | null>;
  onSaveConfig: (cfg: types.AppConfig, rescan: boolean) => Promise<types.AppConfig>;
}

const COLOR_OPTIONS = ["sky", "emerald", "violet", "amber", "rose", "neutral"] as const;

export function SettingsModal({
  open,
  onOpenChange,
  config,
  detectedIDEs,
  envStatus,
  onRefreshEnvStatus,
  onSaveConfig,
}: SettingsModalProps) {
  const [rootDirs, setRootDirs] = useState<string[]>([]);
  const [githubUser, setGithubUser] = useState("");
  const [containerDirs, setContainerDirs] = useState<string[]>([]);
  const [customIDEs, setCustomIDEs] = useState<Record<string, string>>({});
  const [autoScanOnStartup, setAutoScanOnStartup] = useState(true);

  const [uniLabel, setUniLabel] = useState("");
  const [uniTag, setUniTag] = useState("");
  const [preferredAI, setPreferredAI] = useState("auto");
  const [customAICmd, setCustomAICmd] = useState("");
  const [promptTemplate, setPromptTemplate] = useState("");
  const [categories, setCategories] = useState<types.CategoryDef[]>([]);
  const [newCatLabel, setNewCatLabel] = useState("");
  const [newCatColor, setNewCatColor] = useState<string>("sky");

  const [refreshingTools, setRefreshingTools] = useState(false);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (!open || !config) return;
    setRootDirs(config.rootDirs || []);
    setGithubUser(config.githubUsername || "");
    setContainerDirs(config.containerDirs || []);
    setCustomIDEs({ ...(config.customIdePaths || {}) });
    setAutoScanOnStartup(config.autoScanOnStartup ?? true);
    setUniLabel(config.universityLabel || "");
    setUniTag(config.universityTag || "");
    setPreferredAI(config.preferredAiCli || "auto");
    setCustomAICmd(config.customAiCliCommand || "");
    setPromptTemplate(config.readmePromptTemplate || "");
    setCategories(
      config.categories && config.categories.length > 0
        ? config.categories.map((c) => types.CategoryDef.createFrom(c))
        : DEFAULT_CATEGORIES.map((c) => types.CategoryDef.createFrom(c))
    );
    setNewCatLabel("");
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

  const handleRefreshTools = async () => {
    setRefreshingTools(true);
    try {
      await onRefreshEnvStatus();
    } finally {
      setRefreshingTools(false);
    }
  };

  const handleAddCategory = () => {
    const label = newCatLabel.trim();
    if (!label) return;
    const id = label
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, "-")
      .replace(/^-+|-+$/g, "");
    if (!id || categories.some((c) => c.id === id)) return;
    setCategories((prev) => [
      ...prev,
      types.CategoryDef.createFrom({ id, label, color: newCatColor, icon: "tag" }),
    ]);
    setNewCatLabel("");
  };

  const handleResetPrompt = async () => {
    try {
      const def = await GetDefaultReadmePrompt();
      setPromptTemplate(def || "");
    } catch {
      setPromptTemplate("");
    }
  };

  const handleSave = async () => {
    setSaving(true);
    try {
      const nextRoots = rootDirs.length > 0 ? rootDirs : config.rootDirs || [];
      const nextUser = githubUser.trim();
      const rootsChanged =
        JSON.stringify(nextRoots) !== JSON.stringify(config.rootDirs || []) ||
        JSON.stringify(containerDirs) !== JSON.stringify(config.containerDirs || []) ||
        nextUser !== (config.githubUsername || "");

      const next = types.AppConfig.createFrom({
        ...config,
        rootDirs: nextRoots,
        githubUsername: nextUser,
        containerDirs,
        customIdePaths: customIDEs,
        autoScanOnStartup,
        universityLabel: uniLabel.trim(),
        universityTag: uniTag.trim().toLowerCase(),
        preferredAiCli: preferredAI,
        customAiCliCommand: customAICmd.trim(),
        readmePromptTemplate: promptTemplate.trim(),
        categories,
      });
      await onSaveConfig(next, rootsChanged);
      onRefreshEnvStatus();
      onOpenChange(false);
    } finally {
      setSaving(false);
    }
  };

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-black/55 backdrop-blur-[2px]" />
        <Dialog.Content className="fixed left-1/2 top-1/2 z-50 w-full max-w-2xl max-h-[88vh] -translate-x-1/2 -translate-y-1/2 rounded-xl border border-[var(--border-strong)] bg-[var(--bg-surface)] shadow-2xl flex flex-col outline-none">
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
            {/* Tools & Integrations Status */}
            <div className="space-y-2">
              <div className="flex items-center justify-between">
                <label className="font-semibold flex items-center gap-1.5">
                  <Cpu className="h-3.5 w-3.5 text-sky-500" />
                  Tools & Integrations Status
                </label>
                <Button size="sm" onClick={handleRefreshTools} disabled={refreshingTools}>
                  <RefreshCw className={cn("h-3 w-3", refreshingTools && "animate-spin")} />
                  Check
                </Button>
              </div>
              <div className="rounded-lg border border-[var(--border-subtle)] divide-y divide-[var(--border-subtle)] bg-[var(--bg-canvas)]">
                {(envStatus?.tools || []).map((t) => (
                  <div key={t.id} className="px-3 py-2 space-y-1">
                    <div className="flex items-center justify-between gap-2 flex-wrap">
                      <div className="flex items-center gap-2">
                        <span className="font-medium">{t.name}</span>
                        {t.account && (
                          <span className="text-[10px] text-[var(--text-muted)]">{t.account}</span>
                        )}
                      </div>
                      {t.ready ? (
                        <Badge tone="emerald">
                          <CheckCircle2 className="h-2.5 w-2.5" /> Ready
                        </Badge>
                      ) : t.installed ? (
                        <Badge tone="amber">Needs Auth</Badge>
                      ) : (
                        <Badge tone="neutral">Not Installed</Badge>
                      )}
                    </div>
                    {t.version && (
                      <div className="text-[10px] text-[var(--text-muted)]">{t.version}</div>
                    )}
                    {t.scopes && t.scopes.length > 0 && (
                      <div className="flex flex-wrap gap-1">
                        {t.scopes.map((sc) => (
                          <span
                            key={sc}
                            className="rounded border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-1.5 py-0.2 font-mono text-[9px] text-[var(--text-secondary)]"
                          >
                            {sc}
                          </span>
                        ))}
                      </div>
                    )}
                    {t.detail && (
                      <div className="text-[10px] text-amber-500">{t.detail}</div>
                    )}
                  </div>
                ))}
                {!envStatus && (
                  <div className="px-3 py-3 text-[var(--text-muted)]">Checking local CLI tools...</div>
                )}
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5 pt-1">
                <div className="space-y-1">
                  <label className="text-[11px] font-medium">Preferred AI CLI (for README generator)</label>
                  <select
                    value={preferredAI}
                    onChange={(e) => setPreferredAI(e.target.value)}
                    className="h-8 w-full rounded-md border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-2 text-xs"
                  >
                    <option value="auto">Auto-detect ({envStatus?.activeAiCli || "none"})</option>
                    <option value="gemini">Gemini CLI</option>
                    <option value="claude">Claude Code</option>
                    <option value="codex">Codex CLI</option>
                    <option value="custom">Custom command</option>
                  </select>
                </div>
                {preferredAI === "custom" && (
                  <div className="space-y-1">
                    <label className="text-[11px] font-medium">Custom AI CLI Command</label>
                    <Input
                      value={customAICmd}
                      onChange={(e) => setCustomAICmd(e.target.value)}
                      placeholder="e.g. ollama run llama3.2 (reads stdin)"
                    />
                  </div>
                )}
              </div>
            </div>

            {/* Project Organization & README */}
            <div className="space-y-2.5 pt-2 border-t border-[var(--border-subtle)]">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <label className="font-semibold">Project Organization & README Defaults</label>
                <div className="flex items-center gap-1.5">
                  <span className="text-[10px] text-[var(--text-muted)]">Load profile:</span>
                  {ORG_PROFILES.map((pr) => (
                    <Button
                      key={pr.id}
                      size="sm"
                      variant={
                        uniTag.toLowerCase() === pr.universityTag &&
                        uniLabel === pr.universityLabel
                          ? "primary"
                          : "outline"
                      }
                      className="h-6 px-2 text-[10px]"
                      title={pr.description}
                      onClick={() => {
                        setUniLabel(pr.universityLabel);
                        setUniTag(pr.universityTag);
                        setCategories(pr.categories.map((c) => types.CategoryDef.createFrom(c)));
                      }}
                    >
                      {pr.label}
                    </Button>
                  ))}
                </div>
              </div>
              <div className="grid grid-cols-2 gap-2.5">
                <div className="space-y-1">
                  <label className="text-[11px] text-[var(--text-muted)]">University / Studies Label</label>
                  <Input value={uniLabel} onChange={(e) => setUniLabel(e.target.value)} placeholder="e.g. AGH, MIT, UW (optional)" />
                </div>
                <div className="space-y-1">
                  <label className="text-[11px] text-[var(--text-muted)]">Topic Prefix</label>
                  <Input value={uniTag} onChange={(e) => setUniTag(e.target.value)} placeholder="e.g. agh, studies (optional)" />
                </div>
              </div>

              <div className="space-y-1.5">
                <label className="text-[11px] text-[var(--text-muted)]">Categories</label>
                <div className="flex flex-wrap gap-1.5">
                  {categories.map((c) => {
                    const isDefault = DEFAULT_CATEGORIES.some((d) => d.id === c.id);
                    return (
                      <span
                        key={c.id}
                        className={cn(
                          "inline-flex items-center gap-1 rounded-md border px-2 py-0.5 text-[11px] font-medium",
                          CATEGORY_COLOR_CLASSES[c.color] || CATEGORY_COLOR_CLASSES.neutral
                        )}
                      >
                        {c.label}
                        {!isDefault && (
                          <button
                            type="button"
                            onClick={() => setCategories((prev) => prev.filter((x) => x.id !== c.id))}
                            className="cursor-pointer hover:text-rose-400"
                          >
                            <X className="h-3 w-3" />
                          </button>
                        )}
                      </span>
                    );
                  })}
                </div>
                <div className="flex items-center gap-2">
                  <Input
                    value={newCatLabel}
                    onChange={(e) => setNewCatLabel(e.target.value)}
                    placeholder="Add custom category (e.g. Praca)"
                    className="h-8"
                  />
                  <select
                    value={newCatColor}
                    onChange={(e) => setNewCatColor(e.target.value)}
                    className="h-8 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-2 text-xs"
                  >
                    {COLOR_OPTIONS.map((co) => (
                      <option key={co} value={co}>
                        {co}
                      </option>
                    ))}
                  </select>
                  <Button size="sm" onClick={handleAddCategory}>
                    <Plus className="h-3.5 w-3.5" /> Add
                  </Button>
                </div>
              </div>

              <div className="space-y-1">
                <div className="flex items-center justify-between">
                  <label className="text-[11px] text-[var(--text-muted)]">
                    Default AI README Prompt (empty = built-in adaptive prompt)
                  </label>
                  <button
                    type="button"
                    onClick={handleResetPrompt}
                    className="text-[10px] text-sky-500 hover:underline cursor-pointer"
                  >
                    Load built-in prompt
                  </button>
                </div>
                <textarea
                  value={promptTemplate}
                  onChange={(e) => setPromptTemplate(e.target.value)}
                  rows={4}
                  placeholder="Uses built-in prompt that adapts between university labs, apps/games quickstart, and hackathon repos..."
                  className="w-full rounded-md border border-[var(--border-subtle)] bg-[var(--bg-canvas)] p-2 font-mono text-[11px] outline-none focus:border-sky-500"
                />
              </div>
            </div>

            {/* Root Directories */}
            <div className="space-y-2 pt-2 border-t border-[var(--border-subtle)]">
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
                placeholder={envStatus?.githubUser || "Auto-detect from gh auth status"}
              />
              <p className="text-[10px] text-[var(--text-muted)]">
                Leave empty to auto-detect from your logged-in GitHub CLI account.
              </p>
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
