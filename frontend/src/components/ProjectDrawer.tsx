import { useEffect, useState } from "react";
import * as Dialog from "@radix-ui/react-dialog";
import * as Tabs from "@radix-ui/react-tabs";
import {
  AlertTriangle,
  Archive,
  CheckCircle2,
  Cpu,
  Download,
  ExternalLink,
  Eye,
  EyeOff,
  FileCode2,
  FileText,
  FolderGit2,
  FolderOpen,
  GitBranch,
  HeartPulse,
  Lock,
  Play,
  RefreshCw,
  Send,
  ShieldAlert,
  Sparkles,
  Square,
  Terminal,
  Trash2,
  UploadCloud,
  X,
} from "lucide-react";
import {
  DetectProjectScripts,
  ExportEnvBackup,
  GetProjectAIUsage,
  GetProjectArtifacts,
  GetProjectDiskTree,
  GetStashDiff,
  GetWorkingChanges,
  GetWorkingDiff,
  InspectEnvFiles,
  InspectProjectHealth,
  ListMergedBranches,
  ListStashes,
  PickDirectoryDialog,
} from "../../wailsjs/go/main/App";
import { types } from "../../wailsjs/go/models";
import {
  CATEGORY_COLOR_CLASSES,
  getCategories,
  normalizeRemoteKeyClient,
  SEMESTERS,
} from "../lib/categories";
import {
  cn,
  DrawerTab,
  formatBytes,
  formatNumber,
  formatRelativeTime,
  formatTokens,
  formatUSD,
  ideDisplayName,
} from "../lib/utils";
import { DiskTreemap } from "./DiskTreemap";
import { Badge, Button, Checkbox, Input } from "./ui/primitives";
import { DeleteModeSwitch } from "./ui/DeleteModeSwitch";
import { ToolIcon } from "./ui/ToolIcon";

interface ProjectDrawerProps {
  project: types.Project | null;
  allProjects: types.Project[];
  open: boolean;
  activeTab: DrawerTab;
  onTabChange: (t: DrawerTab) => void;
  onSelectRelatedProject: (p: types.Project) => void;
  onClose: () => void;
  detectedIDEs: types.DetectedIDE[];
  config: types.AppConfig | null;
  runningProc: types.RunningProcessInfo | null;
  onOpenTool: (projectPath: string, toolID: string) => void;
  onOpenFolder: (path: string) => void;
  onOpenURL: (url: string) => void;
  onFetchRepo: (projectPath: string) => Promise<types.GitInfo>;
  onPullSafe: (projectPath: string) => Promise<types.GitInfo>;
  onPushOnly: (projectPath: string) => Promise<types.GitInfo>;
  onQuickCommitPush: (projectPath: string, msg: string, stageAll: boolean) => Promise<types.GitInfo>;
  onInitGit: (projectPath: string) => Promise<types.GitInfo>;
  onPublishGitHub: (projectPath: string, name: string, isPrivate: boolean) => Promise<types.GitInfo>;
  onApplyStash: (projectPath: string, ref: string, pop: boolean) => Promise<types.GitInfo>;
  onDropStash: (projectPath: string, ref: string) => Promise<types.GitInfo>;
  onDeleteBranch: (projectPath: string, branch: string) => Promise<types.GitInfo>;
  onStartScript: (projectPath: string, scriptID: string) => Promise<types.RunningProcessInfo>;
  onStopScript: (projectPath: string) => Promise<void>;
  onCleanPaths: (projectPath: string, paths: string[], useRecycleBin: boolean) => Promise<number>;
  onDeleteProject: (projectPath: string, useRecycleBin: boolean) => Promise<void>;
  onSaveMeta: (projectPath: string, note: string, tags: string[]) => Promise<void>;
  onSaveOrganization: (projectPath: string, remoteKey: string, meta: types.ProjectMetadata) => Promise<void>;
  onOpenPublish: (project: types.Project) => void;
  onOpenReadme: (project: types.Project) => void;
  onToggleHidden: (projectPath: string) => Promise<void>;
  onToggleContainer: (projectPath: string) => Promise<void>;
  onOpenAIUsage: () => void;
}

export function ProjectDrawer({
  project,
  allProjects,
  open,
  activeTab,
  onTabChange,
  onSelectRelatedProject,
  onClose,
  detectedIDEs,
  config,
  runningProc,
  onOpenTool,
  onOpenFolder,
  onOpenURL,
  onFetchRepo,
  onPullSafe,
  onPushOnly,
  onQuickCommitPush,
  onInitGit,
  onPublishGitHub,
  onApplyStash,
  onDropStash,
  onDeleteBranch,
  onStartScript,
  onStopScript,
  onCleanPaths,
  onDeleteProject,
  onSaveMeta,
  onSaveOrganization,
  onOpenPublish,
  onOpenReadme,
  onToggleHidden,
  onToggleContainer,
  onOpenAIUsage,
}: ProjectDrawerProps) {
  const [diskTree, setDiskTree] = useState<types.DirNode | null>(null);
  const [loadingDisk, setLoadingDisk] = useState(false);

  const [artifactsData, setArtifactsData] = useState<types.ProjectArtifacts | null>(null);
  const [loadingArtifacts, setLoadingArtifacts] = useState(false);
  const [selectedCleanPaths, setSelectedCleanPaths] = useState<Record<string, boolean>>({});
  const [cleanRecycle, setCleanRecycle] = useState(false);

  const [health, setHealth] = useState<types.ProjectHealth | null>(null);
  const [aiUsage, setAiUsage] = useState<types.ProjectAIUsageSummary | null>(null);

  // Git tab states
  const [workingChanges, setWorkingChanges] = useState<types.WorkingChange[]>([]);
  const [selectedDiffFile, setSelectedDiffFile] = useState<string | null>(null);
  const [workingDiffText, setWorkingDiffText] = useState("");
  const [stashes, setStashes] = useState<types.StashEntry[]>([]);
  const [selectedStashRef, setSelectedStashRef] = useState<string | null>(null);
  const [stashDiffText, setStashDiffText] = useState("");
  const [mergedBranches, setMergedBranches] = useState<string[]>([]);
  const [commitMsg, setCommitMsg] = useState("chore: backup local changes");
  const [gitBusy, setGitBusy] = useState(false);
  const [gitError, setGitError] = useState("");
  const [publishName, setPublishName] = useState("");
  const [publishPrivate, setPublishPrivate] = useState(true);

  // Run tab states
  const [scripts, setScripts] = useState<types.RunnableScript[]>([]);
  const [runError, setRunError] = useState("");

  // Env tab states
  const [envFiles, setEnvFiles] = useState<types.EnvFileSummary[]>([]);
  const [loadingEnv, setLoadingEnv] = useState(false);
  const [revealedKeys, setRevealedKeys] = useState<Record<string, boolean>>({});
  const [envStatusMsg, setEnvStatusMsg] = useState("");

  // Overview meta
  const [noteInput, setNoteInput] = useState("");
  const [tagsInput, setTagsInput] = useState("");
  const [catInput, setCatInput] = useState("");
  const [semInput, setSemInput] = useState(0);
  const [subjInput, setSubjInput] = useState("");

  // Delete tab
  const [deleteRecycle, setDeleteRecycle] = useState(false);
  const [deleteConfirmText, setDeleteConfirmText] = useState("");
  const [deleting, setDeleting] = useState(false);

  useEffect(() => {
    if (!project || !open) return;
    setNoteInput(project.note || "");
    setTagsInput((project.tags || []).join(", "));
    setCatInput(project.category || "");
    setSemInput(project.semester || 0);
    setSubjInput(project.subject || "");
    setPublishName(project.name);
    setDeleteConfirmText("");
    setGitError("");
    setRunError("");
    setEnvStatusMsg("");
    setDiskTree(null);
    setArtifactsData(null);
    setHealth(null);
    setAiUsage(null);
    setWorkingChanges([]);
    setSelectedDiffFile(null);
    setWorkingDiffText("");
    setStashes([]);
    setSelectedStashRef(null);
    setStashDiffText("");
    setMergedBranches([]);
    setScripts([]);
    setEnvFiles([]);
    setRevealedKeys({});
  }, [project?.path, open]);

  const refreshGitTabData = (projPath: string) => {
    GetWorkingChanges(projPath)
      .then((res) => setWorkingChanges(Array.isArray(res) ? res : []))
      .catch(() => setWorkingChanges([]));
    ListStashes(projPath)
      .then((res) => setStashes(Array.isArray(res) ? res : []))
      .catch(() => setStashes([]));
    ListMergedBranches(projPath)
      .then((res) => setMergedBranches(Array.isArray(res) ? res : []))
      .catch(() => setMergedBranches([]));
  };

  useEffect(() => {
    if (!project || !open) return;
    let cancelled = false;
    if (activeTab === "overview") {
      InspectProjectHealth(project.path)
        .then((res) => {
          if (!cancelled) setHealth(res);
        })
        .catch(() => {});
      GetProjectAIUsage(project.path)
        .then((res) => {
          if (!cancelled) setAiUsage(res);
        })
        .catch(() => {});
    }
    if (activeTab === "disk" && (!diskTree || diskTree.path !== project.path)) {
      setLoadingDisk(true);
      GetProjectDiskTree(project.path, 5)
        .then((res) => {
          if (!cancelled) setDiskTree(res);
        })
        .catch(() => {
          if (!cancelled) setDiskTree(null);
        })
        .finally(() => {
          if (!cancelled) setLoadingDisk(false);
        });
    }
    if (activeTab === "cleanup" && (!artifactsData || artifactsData.projectPath !== project.path)) {
      setLoadingArtifacts(true);
      GetProjectArtifacts(project.path)
        .then((res) => {
          if (cancelled || !res) return;
          setArtifactsData(res);
          const initSel: Record<string, boolean> = {};
          for (const a of res.smartArtifacts || []) {
            if (a.safeDefault) initSel[a.path] = true;
          }
          setSelectedCleanPaths(initSel);
        })
        .catch(() => {
          if (!cancelled) setArtifactsData(null);
        })
        .finally(() => {
          if (!cancelled) setLoadingArtifacts(false);
        });
    }
    if (activeTab === "git" && project.git?.hasGit) {
      refreshGitTabData(project.path);
    }
    if (activeTab === "run") {
      DetectProjectScripts(project.path)
        .then((res) => {
          if (!cancelled) setScripts(Array.isArray(res) ? res : []);
        })
        .catch(() => {
          if (!cancelled) setScripts([]);
        });
    }
    if (activeTab === "env") {
      setLoadingEnv(true);
      InspectEnvFiles(project.path)
        .then((res) => {
          if (!cancelled) setEnvFiles(Array.isArray(res) ? res : []);
        })
        .catch(() => {
          if (!cancelled) setEnvFiles([]);
        })
        .finally(() => {
          if (!cancelled) setLoadingEnv(false);
        });
    }
    return () => {
      cancelled = true;
    };
  }, [activeTab, project?.path, open]);

  if (!project) return null;

  const g = project.git;
  const allArtifacts = [
    ...(artifactsData?.smartArtifacts || []),
    ...(artifactsData?.gitIgnored || []),
  ];
  const selectedCleanupList = allArtifacts.filter((a) => selectedCleanPaths[a.path]);
  const selectedCleanupBytes = selectedCleanupList.reduce((acc, a) => acc + a.bytes, 0);

  const isFullyBackedUp = g?.backupStatus === "backed_up";
  const canDelete =
    !project.isSelf &&
    (isFullyBackedUp || deleteConfirmText.trim().toLowerCase() === project.name.toLowerCase());

  const runGitAction = async (fn: () => Promise<unknown>) => {
    setGitBusy(true);
    setGitError("");
    try {
      await fn();
      if (project.git?.hasGit) {
        refreshGitTabData(project.path);
      }
    } catch (err) {
      setGitError(String(err));
    } finally {
      setGitBusy(false);
    }
  };

  const relatedProjects = (project.relatedProjectPaths || [])
    .map((rp) => allProjects.find((ap) => ap.path.toLowerCase() === rp.toLowerCase()))
    .filter((x): x is types.Project => Boolean(x));

  const handleToggleFileDiff = async (relPath: string) => {
    if (selectedDiffFile === relPath) {
      setSelectedDiffFile(null);
      setWorkingDiffText("");
      return;
    }
    setSelectedDiffFile(relPath);
    setWorkingDiffText("Loading diff...");
    try {
      const txt = await GetWorkingDiff(project.path, relPath);
      setWorkingDiffText(txt || "(No diff available)");
    } catch (err) {
      setWorkingDiffText(String(err));
    }
  };

  const handleToggleStashDiff = async (ref: string) => {
    if (selectedStashRef === ref) {
      setSelectedStashRef(null);
      setStashDiffText("");
      return;
    }
    setSelectedStashRef(ref);
    setStashDiffText("Loading stash diff...");
    try {
      const txt = await GetStashDiff(project.path, ref);
      setStashDiffText(txt || "(Empty stash)");
    } catch (err) {
      setStashDiffText(String(err));
    }
  };

  const handleExportEnv = async () => {
    try {
      const dest = await PickDirectoryDialog();
      if (!dest) return;
      const msg = await ExportEnvBackup(project.path, dest);
      setEnvStatusMsg(msg);
    } catch (err) {
      setEnvStatusMsg(`Export failed: ${String(err)}`);
    }
  };

  return (
    <Dialog.Root open={open} onOpenChange={(v) => !v && onClose()}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-40 bg-black/50 backdrop-blur-[1px]" />
        <Dialog.Content className="fixed top-0 right-0 bottom-0 z-50 w-full max-w-3xl border-l border-[var(--border-subtle)] bg-[var(--bg-canvas)] shadow-2xl flex flex-col outline-none">
          {/* Drawer Header */}
          <div className="px-5 py-3.5 border-b border-[var(--border-subtle)] bg-[var(--bg-surface)] flex items-start justify-between gap-3">
            <div className="min-w-0">
              <div className="flex items-center gap-2 flex-wrap">
                <Dialog.Title className="text-base font-semibold tracking-tight truncate">
                  {project.name}
                </Dialog.Title>
                {project.isSelf && <Badge tone="sky">This App (Protected)</Badge>}
                {project.unityVersion && <Badge tone="violet">Unity {project.unityVersion}</Badge>}
                {runningProc?.status === "running" && (
                  <Badge tone="emerald">
                    <Play className="h-2.5 w-2.5 fill-emerald-500" /> Running
                  </Badge>
                )}
              </div>
              <p className="text-[11px] text-[var(--text-muted)] font-mono truncate mt-0.5">
                {project.path}
              </p>
            </div>
            <Button variant="ghost" size="icon" onClick={onClose}>
              <X className="h-4 w-4" />
            </Button>
          </div>

          {/* Tabs */}
          <Tabs.Root
            value={activeTab}
            onValueChange={(v) => onTabChange(v as DrawerTab)}
            className="flex-1 flex flex-col min-h-0"
          >
            <Tabs.List className="px-5 border-b border-[var(--border-subtle)] bg-[var(--bg-surface)] flex items-center gap-1 overflow-x-auto">
              {[
                { id: "overview", label: "Overview" },
                { id: "disk", label: "Disk & Subfolders" },
                { id: "git", label: "Git & Activity" },
                { id: "run", label: "Run" },
                { id: "env", label: ".env" },
                { id: "cleanup", label: "Cleanup" },
                { id: "delete", label: "Safe Delete" },
              ].map((t) => (
                <Tabs.Trigger
                  key={t.id}
                  value={t.id}
                  className={cn(
                    "px-3 py-2.5 text-xs font-medium border-b-2 transition-colors cursor-pointer whitespace-nowrap",
                    activeTab === t.id
                      ? "border-sky-500 text-[var(--text-primary)]"
                      : "border-transparent text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                  )}
                >
                  {t.label}
                </Tabs.Trigger>
              ))}
            </Tabs.List>

            <div className="flex-1 overflow-y-auto p-5">
              {/* OVERVIEW */}
              <Tabs.Content value="overview" className="space-y-4 outline-none">
                <div className="grid grid-cols-3 gap-3">
                  <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3">
                    <div className="text-[11px] text-[var(--text-muted)]">Disk Size</div>
                    <div className="text-lg font-semibold tabular-nums mt-0.5">
                      {formatBytes(project.totalBytes)}
                    </div>
                    <div className="text-[11px] text-[var(--text-secondary)] tabular-nums">
                      {formatNumber(project.totalFiles)} files · {formatNumber(project.totalDirs)} dirs
                    </div>
                  </div>
                  <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3">
                    <div className="text-[11px] text-[var(--text-muted)]">Reclaimable</div>
                    <div className="text-lg font-semibold tabular-nums mt-0.5 text-amber-500">
                      {formatBytes(project.reclaimableBytes)}
                    </div>
                    <div className="text-[11px] text-[var(--text-secondary)]">
                      {project.artifacts?.length || 0} artifact folder(s)
                    </div>
                  </div>
                  <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3">
                    <div className="text-[11px] text-[var(--text-muted)]">Backup Status</div>
                    <div className="mt-1">
                      {g?.backupStatus === "backed_up" ? (
                        <Badge tone="emerald">Backed Up</Badge>
                      ) : g?.backupStatus === "needs_push" ? (
                        <Badge tone="rose">Needs Push</Badge>
                      ) : g?.backupStatus === "local_only" ? (
                        <Badge tone="amber">Local Git Only</Badge>
                      ) : (
                        <Badge tone="neutral">No Git</Badge>
                      )}
                    </div>
                    <div className="text-[11px] text-[var(--text-secondary)] mt-1 truncate">
                      {g?.currentBranch || "Not a git repo"}
                    </div>
                  </div>
                </div>

                {/* AI Usage Card */}
                {aiUsage && aiUsage.conversations > 0 && (
                  <div className="rounded-xl border border-violet-500/25 bg-violet-500/5 p-4 space-y-2.5">
                    <div className="flex items-center justify-between gap-2">
                      <h3 className="text-xs font-semibold uppercase tracking-wider text-violet-400 flex items-center gap-1.5">
                        <Cpu className="h-3.5 w-3.5" /> AI Token Usage
                      </h3>
                      <div className="flex items-center gap-2">
                        {aiUsage.topModel && <Badge tone="violet">{aiUsage.topModel}</Badge>}
                        <Button
                          size="sm"
                          variant="outline"
                          onClick={() => {
                            onClose();
                            onOpenAIUsage();
                          }}
                        >
                          Full AI Analytics
                        </Button>
                      </div>
                    </div>
                    <div className="grid grid-cols-4 gap-2 text-xs tabular-nums">
                      <div>
                        <div className="text-[10px] text-[var(--text-muted)]">Quota Weight</div>
                        <div className="font-semibold">{formatUSD(aiUsage.estCostUsd)}</div>
                      </div>
                      <div>
                        <div className="text-[10px] text-[var(--text-muted)]">Fresh In / Out</div>
                        <div className="font-semibold">
                          {formatTokens(aiUsage.inputTokens)} / {formatTokens(aiUsage.outputTokens)}
                        </div>
                      </div>
                      <div>
                        <div className="text-[10px] text-[var(--text-muted)]">Cache Read</div>
                        <div className="font-semibold">
                          {formatTokens(aiUsage.cacheReadTokens)} ({aiUsage.cacheHitPercent.toFixed(0)}%)
                        </div>
                      </div>
                      <div>
                        <div className="text-[10px] text-[var(--text-muted)]">Activity</div>
                        <div className="font-semibold">
                          {formatNumber(aiUsage.conversations)} chats · {formatNumber(aiUsage.turns)} turns
                        </div>
                      </div>
                    </div>
                  </div>
                )}

                {/* Environment Health (#12) */}
                {health && (health.frameworks?.length > 0 || health.pythonVenvStatus !== "none" || health.warnings?.length > 0) && (
                  <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 space-y-2.5">
                    <div className="flex items-center justify-between">
                      <h3 className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)] flex items-center gap-1.5">
                        <HeartPulse className="h-3.5 w-3.5 text-emerald-500" /> Environment Health
                      </h3>
                      {health.packageManager && (
                        <Badge tone="neutral">PM: {health.packageManager}</Badge>
                      )}
                    </div>
                    {health.frameworks?.length > 0 && (
                      <div className="flex flex-wrap gap-1.5">
                        {health.frameworks.map((fw) => (
                          <Badge key={fw} tone="sky">{fw}</Badge>
                        ))}
                      </div>
                    )}
                    {health.pythonVenvStatus !== "none" && (
                      <div className="flex items-center gap-2 text-xs">
                        <Badge tone={health.pythonVenvStatus === "ok" ? "emerald" : "rose"}>
                          venv: {health.pythonVenvStatus}
                        </Badge>
                        <span className="text-[var(--text-secondary)]">{health.pythonVenvDetail}</span>
                      </div>
                    )}
                    {health.warnings?.length > 0 && (
                      <div className="space-y-1">
                        {health.warnings.map((w) => (
                          <div key={w} className="flex items-center gap-1.5 text-xs text-amber-500">
                            <AlertTriangle className="h-3.5 w-3.5 shrink-0" />
                            <span>{w}</span>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                )}

                {/* Related Projects (#9) */}
                {relatedProjects.length > 0 && (
                  <div className="rounded-xl border border-amber-500/30 bg-amber-500/5 p-3.5 space-y-2">
                    <div className="text-xs font-semibold text-amber-500 flex items-center gap-1.5">
                      <AlertTriangle className="h-3.5 w-3.5" />
                      Related / Similar Name Projects Found
                    </div>
                    <div className="flex flex-wrap gap-2">
                      {relatedProjects.map((rp) => (
                        <Button
                          key={rp.path}
                          size="sm"
                          variant="outline"
                          onClick={() => onSelectRelatedProject(rp)}
                        >
                          <span>{rp.name}</span>
                          <span className="text-[var(--text-muted)] tabular-nums">
                            ({formatBytes(rp.totalBytes)})
                          </span>
                        </Button>
                      ))}
                    </div>
                  </div>
                )}

                {/* Open in IDE / Tools */}
                <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 space-y-3">
                  <h3 className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                    Open Project
                  </h3>
                  <div className="flex flex-wrap gap-2">
                    <Button variant="primary" onClick={() => onOpenTool(project.path, project.recommendedIde || "antigravity-ide")}>
                      <ToolIcon toolId={project.recommendedIde || "antigravity-ide"} className="h-4 w-4" />
                      Open Recommended ({ideDisplayName(project.recommendedIde || "antigravity-ide")})
                    </Button>
                    <Button onClick={() => onOpenTool(project.path, "explorer")}>
                      <ToolIcon toolId="explorer" className="h-4 w-4" /> Explorer
                    </Button>
                    <Button onClick={() => onOpenTool(project.path, "terminal")}>
                      <ToolIcon toolId="terminal" className="h-4 w-4" /> Terminal
                    </Button>
                    {project.unityVersion && (
                      <Button onClick={() => onOpenTool(project.path, "unity")}>
                        <ToolIcon toolId="unity" className="h-4 w-4" /> Unity {project.unityVersion}
                      </Button>
                    )}
                    {g?.webUrl && (
                      <Button onClick={() => onOpenURL(g.webUrl)}>
                        <ExternalLink className="h-3.5 w-3.5" /> Open {g.host || "Remote"}
                      </Button>
                    )}
                  </div>
                  <div className="flex flex-wrap gap-1.5 pt-1">
                    {detectedIDEs
                      .filter((i) => i.found && (i.kind === "editor" || i.kind === "jetbrains"))
                      .map((ide) => (
                        <Button
                          key={ide.id}
                          variant="outline"
                          size="sm"
                          onClick={() => onOpenTool(project.path, ide.id)}
                        >
                          <ToolIcon toolId={ide.id} className="h-3.5 w-3.5" />
                          {ide.name}
                        </Button>
                      ))}
                  </div>
                </div>

                {/* Organization, Notes & Tags */}
                <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 space-y-3">
                  <div className="flex items-center justify-between gap-2 flex-wrap">
                    <h3 className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                      Organization & Metadata
                    </h3>
                    <div className="flex items-center gap-1.5">
                      <Button size="sm" variant="outline" onClick={() => onOpenReadme(project)}>
                        <FileText className="h-3 w-3 text-sky-500" />
                        {project.hasReadme ? "Edit README" : "Generate README"}
                      </Button>
                    </div>
                  </div>

                  <div className="flex flex-wrap gap-1.5">
                    {getCategories(config).map((c) => {
                      const active = catInput === c.id;
                      return (
                        <button
                          key={c.id}
                          type="button"
                          onClick={() => setCatInput(active ? "" : c.id)}
                          className={cn(
                            "rounded-md border px-2 py-0.5 text-[11px] font-medium cursor-pointer transition-colors",
                            active
                              ? CATEGORY_COLOR_CLASSES[c.color] || CATEGORY_COLOR_CLASSES.neutral
                              : "border-[var(--border-subtle)] bg-[var(--bg-canvas)] text-[var(--text-secondary)]"
                          )}
                        >
                          {c.label}
                        </button>
                      );
                    })}
                  </div>

                  {catInput === "studies" && (
                    <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
                      <select
                        value={semInput}
                        onChange={(e) => setSemInput(Number(e.target.value))}
                        className="h-8 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-2 text-xs"
                      >
                        <option value={0}>— Semester —</option>
                        {SEMESTERS.map((s) => (
                          <option key={s} value={s}>
                            {config?.universityLabel ? `${config.universityLabel} ` : ""}Sem {s}
                          </option>
                        ))}
                      </select>
                      <div className="sm:col-span-2">
                        <Input
                          value={subjInput}
                          onChange={(e) => setSubjInput(e.target.value)}
                          placeholder="Full subject name (e.g. Multimedialne i responsywne strony WWW)"
                        />
                      </div>
                    </div>
                  )}

                  <div className="space-y-2">
                    <Input
                      value={noteInput}
                      onChange={(e) => setNoteInput(e.target.value)}
                      placeholder="Short note (e.g. 'lab project - neural net optimization')"
                    />
                    <div className="flex gap-2">
                      <Input
                        value={tagsInput}
                        onChange={(e) => setTagsInput(e.target.value)}
                        placeholder="Tags comma-separated (e.g. university, archive, game)"
                      />
                      <Button
                        variant="primary"
                        onClick={async () => {
                          await onSaveOrganization(
                            project.path,
                            normalizeRemoteKeyClient(project.git?.normalizedRemote || ""),
                            types.ProjectMetadata.createFrom({
                              category: catInput,
                              semester: catInput === "studies" ? semInput : 0,
                              subject: catInput === "studies" ? subjInput.trim() : "",
                              sidebarCleaned: Boolean(project.sidebarCleaned),
                            })
                          );
                          await onSaveMeta(
                            project.path,
                            noteInput,
                            tagsInput
                              .split(",")
                              .map((s) => s.trim())
                              .filter(Boolean)
                          );
                        }}
                      >
                        Save
                      </Button>
                    </div>
                  </div>
                </div>

                {/* Folder Options */}
                <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 flex flex-wrap items-center justify-between gap-3">
                  <div className="flex items-center gap-2">
                    <Button variant="outline" size="sm" onClick={() => onToggleHidden(project.path)}>
                      <EyeOff className="h-3.5 w-3.5" />
                      {project.isHidden ? "Unhide from main list" : "Mark as Tool / Hide"}
                    </Button>
                    {(project.suggestedContainer || project.isContainer) && (
                      <Button variant="outline" size="sm" onClick={() => onToggleContainer(project.path)}>
                        <FolderGit2 className="h-3.5 w-3.5" />
                        {project.isContainer ? "Treat as single folder" : "Expand subfolders as projects"}
                      </Button>
                    )}
                  </div>
                  <span className="text-[11px] text-[var(--text-muted)]">
                    Modified {formatRelativeTime(project.lastModified)}
                  </span>
                </div>
              </Tabs.Content>

              {/* DISK & SUBFOLDERS */}
              <Tabs.Content value="disk" className="outline-none">
                <DiskTreemap
                  root={diskTree}
                  loading={loadingDisk}
                  onOpenFolder={onOpenFolder}
                  onCleanArtifact={(node) => {
                    onCleanPaths(project.path, [node.path], false).then(() => {
                      GetProjectDiskTree(project.path, 5).then(setDiskTree);
                    });
                  }}
                />
              </Tabs.Content>

              {/* GIT & ACTIVITY (#6 & #7) */}
              <Tabs.Content value="git" className="space-y-4 outline-none">
                {gitError && (
                  <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-400">
                    {gitError}
                  </div>
                )}

                {!g?.hasGit ? (
                  <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-5 space-y-3">
                    <h3 className="text-sm font-semibold">Not a Git repository</h3>
                    <p className="text-xs text-[var(--text-secondary)]">
                      Initialize Git locally or publish directly to your GitHub account.
                    </p>
                    <div className="flex flex-wrap gap-2">
                      <Button
                        variant="primary"
                        onClick={() => onOpenPublish(project)}
                      >
                        <UploadCloud className="h-3.5 w-3.5" /> Publish to GitHub (Wizard)...
                      </Button>
                      <Button
                        variant="default"
                        disabled={gitBusy}
                        onClick={() => runGitAction(() => onInitGit(project.path))}
                      >
                        <GitBranch className="h-3.5 w-3.5" /> Initialize Git
                      </Button>
                    </div>
                  </div>
                ) : (
                  <>
                    <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 space-y-3">
                      <div className="flex items-center justify-between gap-2 flex-wrap">
                        <div>
                          <div className="text-xs font-semibold flex items-center gap-2">
                            <span>Branch: {g.currentBranch}</span>
                            {g.isDetachedHead && <Badge tone="amber">Detached HEAD</Badge>}
                            {g.stashCount > 0 && <Badge tone="amber">{g.stashCount} stash(es)</Badge>}
                            {g.behindCount > 0 && <Badge tone="violet">↓{g.behindCount} behind</Badge>}
                          </div>
                          <div className="text-[11px] text-[var(--text-muted)] mt-0.5 truncate max-w-lg">
                            {g.remoteUrl || "No remote configured"}
                          </div>
                        </div>
                        <div className="flex items-center gap-2 flex-wrap">
                          {g.hasRemote && g.behindCount > 0 && (
                            <Button
                              size="sm"
                              variant="primary"
                              disabled={gitBusy}
                              onClick={() => runGitAction(() => onPullSafe(project.path))}
                              title="Conflict-free fast-forward pull (git pull --ff-only)"
                            >
                              <Download className="h-3.5 w-3.5" /> Pull Safe
                            </Button>
                          )}
                          {g.hasRemote && (
                            <Button
                              size="sm"
                              disabled={gitBusy}
                              onClick={() => runGitAction(() => onFetchRepo(project.path))}
                            >
                              <RefreshCw className={cn("h-3.5 w-3.5", gitBusy && "animate-spin")} />
                              Fetch
                            </Button>
                          )}
                          {g.webUrl && (
                            <Button size="sm" onClick={() => onOpenURL(g.webUrl)}>
                              <ExternalLink className="h-3.5 w-3.5" /> Open Web
                            </Button>
                          )}
                        </div>
                      </div>

                      <div className="grid grid-cols-1 md:grid-cols-2 gap-3 pt-2 border-t border-[var(--border-subtle)] text-xs">
                        <div>
                          <div className="text-[10px] uppercase text-[var(--text-muted)]">
                            Local HEAD ({formatRelativeTime(g.localLastDate)})
                          </div>
                          <div className="font-medium mt-0.5 truncate">{g.localLastMsg || "—"}</div>
                          <div className="text-[11px] text-[var(--text-secondary)]">
                            {g.localLastAuthor}
                          </div>
                        </div>
                        <div>
                          <div className="text-[10px] uppercase text-[var(--text-muted)]">
                            Latest on Remote ({formatRelativeTime(g.remoteLatestDate)})
                          </div>
                          <div className="font-medium mt-0.5 truncate">
                            {g.remoteLatestMsg || "No remote refs"}
                          </div>
                          <div className="text-[11px] text-[var(--text-secondary)]">
                            {g.remoteLatestBranch} · {g.remoteLatestAuthor}
                          </div>
                        </div>
                      </div>
                    </div>

                    {!g.hasRemote && (
                      <div className="rounded-xl border border-amber-500/30 bg-amber-500/10 p-4 space-y-2.5">
                        <div className="text-xs font-semibold text-amber-400">
                          Local-only repository — publish to GitHub to back up
                        </div>
                        <div className="flex flex-wrap items-center gap-2">
                          <Input
                            value={publishName}
                            onChange={(e) => setPublishName(e.target.value)}
                            className="w-56"
                            placeholder="Repository name"
                          />
                          <label className="flex items-center gap-1.5 text-xs cursor-pointer">
                            <Checkbox checked={publishPrivate} onCheckedChange={setPublishPrivate} />
                            <Lock className="h-3 w-3" /> Private
                          </label>
                          <Button
                            variant="primary"
                            size="sm"
                            disabled={gitBusy}
                            onClick={() => onOpenPublish(project)}
                          >
                            <UploadCloud className="h-3.5 w-3.5" /> Publish Wizard...
                          </Button>
                          <Button
                            variant="outline"
                            size="sm"
                            disabled={gitBusy}
                            onClick={() =>
                              runGitAction(() =>
                                onPublishGitHub(project.path, publishName, publishPrivate)
                              )
                            }
                          >
                            Quick Publish
                          </Button>
                        </div>
                      </div>
                    )}

                    {/* Quick Push / Commit + Inline Diff (#7) */}
                    {g.hasRemote && (workingChanges.length > 0 || g.totalUnpushedCommits > 0) && (
                      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 space-y-3">
                        <div className="flex items-center justify-between">
                          <h4 className="text-xs font-semibold">
                            Quick Backup ({workingChanges.length} change(s),{" "}
                            {g.totalUnpushedCommits} unpushed commit(s))
                          </h4>
                          {workingChanges.length === 0 && g.totalUnpushedCommits > 0 && (
                            <Button
                              variant="primary"
                              size="sm"
                              disabled={gitBusy}
                              onClick={() => runGitAction(() => onPushOnly(project.path))}
                            >
                              <Send className="h-3.5 w-3.5" /> Push Commits
                            </Button>
                          )}
                        </div>

                        {workingChanges.length > 0 && (
                          <>
                            <div className="text-[10px] text-[var(--text-muted)]">
                              Click any file below to inspect its inline diff
                            </div>
                            <div className="max-h-40 overflow-y-auto rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)] divide-y divide-[var(--border-subtle)] font-mono text-[11px]">
                              {workingChanges.slice(0, 60).map((wc) => (
                                <button
                                  key={wc.path}
                                  onClick={() => handleToggleFileDiff(wc.path)}
                                  className={cn(
                                    "w-full text-left px-2.5 py-1.5 flex items-center gap-2 hover:bg-[var(--bg-elevated)] cursor-pointer",
                                    selectedDiffFile === wc.path && "bg-sky-500/15"
                                  )}
                                >
                                  <span className="w-6 text-amber-500 font-semibold shrink-0">
                                    {wc.code}
                                  </span>
                                  <span className="truncate">{wc.path}</span>
                                </button>
                              ))}
                              {workingChanges.length > 60 && (
                                <div className="px-2.5 py-1 text-[var(--text-muted)]">
                                  +{workingChanges.length - 60} more files
                                </div>
                              )}
                            </div>

                            {selectedDiffFile && (
                              <div className="rounded-lg border border-[var(--border-strong)] bg-zinc-950 text-zinc-200 p-3 font-mono text-[11px] max-h-56 overflow-auto whitespace-pre-wrap">
                                {workingDiffText}
                              </div>
                            )}

                            <div className="flex gap-2">
                              <Input
                                value={commitMsg}
                                onChange={(e) => setCommitMsg(e.target.value)}
                                placeholder="Commit message"
                              />
                              <Button
                                variant="primary"
                                disabled={gitBusy}
                                onClick={() =>
                                  runGitAction(() =>
                                    onQuickCommitPush(project.path, commitMsg, true)
                                  )
                                }
                              >
                                <Send className="h-3.5 w-3.5" /> Commit & Push
                              </Button>
                            </div>
                          </>
                        )}
                      </div>
                    )}

                    {/* Stashes Manager (#6) */}
                    {stashes.length > 0 && (
                      <div className="rounded-xl border border-amber-500/30 bg-[var(--bg-surface)] overflow-hidden">
                        <div className="px-3.5 py-2 border-b border-[var(--border-subtle)] text-xs font-semibold flex items-center gap-2">
                          <Archive className="h-3.5 w-3.5 text-amber-500" />
                          <span>Stashes ({stashes.length})</span>
                        </div>
                        <div className="divide-y divide-[var(--border-subtle)]">
                          {stashes.map((st) => (
                            <div key={st.ref} className="p-3 space-y-2 text-xs">
                              <div className="flex items-center justify-between gap-2 flex-wrap">
                                <div className="min-w-0">
                                  <div className="flex items-center gap-1.5">
                                    <Badge tone="amber">{st.ref}</Badge>
                                    {st.branch && <Badge tone="neutral">{st.branch}</Badge>}
                                    <span className="font-medium truncate">{st.message}</span>
                                  </div>
                                  <div className="text-[10px] text-[var(--text-muted)] mt-0.5">
                                    {formatRelativeTime(st.date)}
                                  </div>
                                </div>
                                <div className="flex items-center gap-1 shrink-0">
                                  <Button
                                    size="sm"
                                    variant="outline"
                                    onClick={() => handleToggleStashDiff(st.ref)}
                                  >
                                    {selectedStashRef === st.ref ? "Hide Diff" : "View Diff"}
                                  </Button>
                                  <Button
                                    size="sm"
                                    disabled={gitBusy}
                                    onClick={() =>
                                      runGitAction(() => onApplyStash(project.path, st.ref, false))
                                    }
                                  >
                                    Apply
                                  </Button>
                                  <Button
                                    size="sm"
                                    variant="primary"
                                    disabled={gitBusy}
                                    onClick={() =>
                                      runGitAction(() => onApplyStash(project.path, st.ref, true))
                                    }
                                  >
                                    Pop
                                  </Button>
                                  <Button
                                    size="sm"
                                    variant="danger"
                                    disabled={gitBusy}
                                    onClick={() =>
                                      runGitAction(() => onDropStash(project.path, st.ref))
                                    }
                                  >
                                    Drop
                                  </Button>
                                </div>
                              </div>
                              {selectedStashRef === st.ref && (
                                <pre className="rounded-lg bg-zinc-950 text-zinc-200 p-2.5 font-mono text-[10px] max-h-48 overflow-auto whitespace-pre-wrap">
                                  {stashDiffText}
                                </pre>
                              )}
                            </div>
                          ))}
                        </div>
                      </div>
                    )}

                    {/* Merged Local Branches Cleanup (#6) */}
                    {mergedBranches.length > 0 && (
                      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3.5 space-y-2 text-xs">
                        <div className="font-semibold">
                          Merged Local Branches Safe to Delete ({mergedBranches.length})
                        </div>
                        <div className="flex flex-wrap gap-1.5">
                          {mergedBranches.map((br) => (
                            <div
                              key={br}
                              className="inline-flex items-center gap-1.5 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-2 py-1"
                            >
                              <span className="font-mono">{br}</span>
                              <button
                                disabled={gitBusy}
                                onClick={() =>
                                  runGitAction(() => onDeleteBranch(project.path, br))
                                }
                                className="text-rose-500 hover:text-rose-400 cursor-pointer"
                                title={`Delete merged branch ${br}`}
                              >
                                <X className="h-3 w-3" />
                              </button>
                            </div>
                          ))}
                        </div>
                      </div>
                    )}

                    {/* Branches */}
                    <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] overflow-hidden">
                      <div className="px-3.5 py-2 border-b border-[var(--border-subtle)] text-xs font-semibold">
                        Branches ({g.branches?.length || 0})
                      </div>
                      <div className="divide-y divide-[var(--border-subtle)] max-h-60 overflow-y-auto">
                        {(g.branches || []).map((b) => (
                          <div
                            key={`${b.isRemote ? "r" : "l"}:${b.name}`}
                            className="px-3.5 py-2 flex items-center justify-between gap-2 text-xs"
                          >
                            <div className="min-w-0">
                              <div className="flex items-center gap-1.5">
                                <span className={cn("font-medium truncate", b.isCurrent && "text-sky-500")}>
                                  {b.name}
                                </span>
                                {b.isCurrent && <Badge tone="sky">HEAD</Badge>}
                                {b.isRemote && <Badge tone="neutral">remote</Badge>}
                                {b.ahead > 0 && <Badge tone="amber">↑{b.ahead}</Badge>}
                                {b.behind > 0 && <Badge tone="violet">↓{b.behind}</Badge>}
                              </div>
                              <div className="text-[11px] text-[var(--text-muted)] truncate">
                                {b.lastCommitMsg} · {b.lastAuthor}
                              </div>
                            </div>
                            <span className="text-[11px] text-[var(--text-secondary)] shrink-0">
                              {formatRelativeTime(b.lastCommitDate)}
                            </span>
                          </div>
                        ))}
                      </div>
                    </div>
                  </>
                )}
              </Tabs.Content>

              {/* RUN TAB (#10) */}
              <Tabs.Content value="run" className="space-y-4 outline-none">
                {runError && (
                  <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-400">
                    {runError}
                  </div>
                )}

                {runningProc && (
                  <div className="rounded-xl border border-[var(--border-strong)] bg-[var(--bg-surface)] p-4 space-y-3">
                    <div className="flex items-center justify-between flex-wrap gap-2">
                      <div className="flex items-center gap-2 text-xs">
                        <Badge
                          tone={
                            runningProc.status === "running"
                              ? "emerald"
                              : runningProc.status === "error"
                              ? "rose"
                              : "neutral"
                          }
                        >
                          {runningProc.status}
                        </Badge>
                        <span className="font-semibold">{runningProc.scriptName}</span>
                        <span className="text-[11px] text-[var(--text-muted)] font-mono">
                          PID {runningProc.pid}
                        </span>
                      </div>

                      <div className="flex items-center gap-2">
                        {runningProc.detectedUrl && (
                          <Button
                            size="sm"
                            variant="primary"
                            onClick={() => onOpenURL(runningProc.detectedUrl!)}
                          >
                            <ExternalLink className="h-3.5 w-3.5" />
                            Open {runningProc.detectedUrl}
                          </Button>
                        )}
                        {runningProc.status === "running" && (
                          <Button
                            size="sm"
                            variant="danger"
                            onClick={() => onStopScript(project.path)}
                          >
                            <Square className="h-3.5 w-3.5" /> Stop
                          </Button>
                        )}
                      </div>
                    </div>

                    <pre className="rounded-lg bg-zinc-950 text-zinc-200 p-3 font-mono text-[11px] max-h-64 overflow-auto whitespace-pre-wrap">
                      {(runningProc.recentLines || []).join("\n") || "Waiting for output..."}
                    </pre>
                  </div>
                )}

                <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] overflow-hidden">
                  <div className="px-4 py-2.5 border-b border-[var(--border-subtle)] text-xs font-semibold">
                    Detected Scripts ({scripts.length})
                  </div>
                  {scripts.length === 0 ? (
                    <div className="p-6 text-center text-xs text-[var(--text-muted)]">
                      No runnable scripts found (package.json, docker-compose.yml, wails.json, go.mod).
                    </div>
                  ) : (
                    <div className="divide-y divide-[var(--border-subtle)]">
                      {scripts.map((sc) => (
                        <div
                          key={sc.id}
                          className="px-4 py-2.5 flex items-center justify-between gap-3 text-xs"
                        >
                          <div className="min-w-0">
                            <div className="flex items-center gap-2">
                              <span className="font-semibold">{sc.name}</span>
                              <Badge tone="neutral">{sc.source}</Badge>
                            </div>
                            <div className="text-[11px] text-[var(--text-muted)] font-mono truncate">
                              {sc.command}
                            </div>
                          </div>
                          <Button
                            size="sm"
                            variant="primary"
                            onClick={() => {
                              setRunError("");
                              onStartScript(project.path, sc.id).catch((err) =>
                                setRunError(String(err))
                              );
                            }}
                          >
                            <Play className="h-3 w-3" /> Run
                          </Button>
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              </Tabs.Content>

              {/* ENV TAB (#11) */}
              <Tabs.Content value="env" className="space-y-4 outline-none">
                <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 flex flex-wrap items-center justify-between gap-3">
                  <div className="text-xs">
                    <div className="font-semibold flex items-center gap-1.5">
                      <FileCode2 className="h-4 w-4 text-sky-500" />
                      Environment Files (.env*)
                    </div>
                    <div className="text-[11px] text-[var(--text-muted)]">
                      Values stay masked until revealed · Export a backup before deleting projects
                    </div>
                  </div>
                  <Button size="sm" variant="primary" disabled={envFiles.length === 0} onClick={handleExportEnv}>
                    <Download className="h-3.5 w-3.5" /> Export .env Backup
                  </Button>
                </div>

                {envStatusMsg && (
                  <div className="rounded-lg border border-sky-500/35 bg-sky-500/10 p-3 text-xs text-sky-400">
                    {envStatusMsg}
                  </div>
                )}

                {loadingEnv ? (
                  <div className="p-8 text-center text-xs text-[var(--text-muted)]">
                    Scanning .env* files...
                  </div>
                ) : envFiles.length === 0 ? (
                  <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-8 text-center text-xs text-[var(--text-muted)]">
                    No .env files found in this project.
                  </div>
                ) : (
                  envFiles.map((ef) => (
                    <div
                      key={ef.fullPath}
                      className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] overflow-hidden text-xs"
                    >
                      <div className="px-4 py-2.5 border-b border-[var(--border-subtle)] flex items-center justify-between flex-wrap gap-2">
                        <span className="font-mono font-semibold">{ef.relPath}</span>
                        <div className="flex items-center gap-1.5">
                          <Badge tone="neutral">{ef.vars?.length || 0} keys</Badge>
                          {ef.missingFromExample?.length > 0 && (
                            <Badge tone="rose">
                              Missing vs example: {ef.missingFromExample.join(", ")}
                            </Badge>
                          )}
                          {ef.extraNotInExample?.length > 0 && (
                            <Badge tone="amber">
                              Extra: {ef.extraNotInExample.join(", ")}
                            </Badge>
                          )}
                        </div>
                      </div>
                      <div className="divide-y divide-[var(--border-subtle)] max-h-60 overflow-y-auto">
                        {(ef.vars || []).map((v) => {
                          const rKey = `${ef.fullPath}:${v.key}:${v.line}`;
                          const shown = Boolean(revealedKeys[rKey]);
                          return (
                            <div
                              key={rKey}
                              className="px-4 py-1.5 flex items-center justify-between gap-3 font-mono text-[11px]"
                            >
                              <span className="font-semibold text-sky-500 shrink-0">{v.key}</span>
                              <div className="flex items-center gap-2 min-w-0">
                                <span className="truncate text-[var(--text-secondary)]">
                                  {shown ? v.value : "••••••••••••"}
                                </span>
                                <button
                                  onClick={() =>
                                    setRevealedKeys((prev) => ({ ...prev, [rKey]: !prev[rKey] }))
                                  }
                                  className="text-[var(--text-muted)] hover:text-[var(--text-primary)] cursor-pointer shrink-0"
                                  title={shown ? "Hide" : "Reveal"}
                                >
                                  {shown ? <EyeOff className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
                                </button>
                              </div>
                            </div>
                          );
                        })}
                      </div>
                    </div>
                  ))
                )}
              </Tabs.Content>

              {/* CLEANUP */}
              <Tabs.Content value="cleanup" className="space-y-4 outline-none">
                {loadingArtifacts ? (
                  <div className="p-8 text-center text-xs text-[var(--text-muted)]">
                    Analyzing regenerable artifacts & git-ignored files...
                  </div>
                ) : (
                  <>
                    <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 flex flex-wrap items-center justify-between gap-3">
                      <div>
                        <div className="text-xs font-semibold">
                          Selected to clean: {formatBytes(selectedCleanupBytes)} (
                          {selectedCleanupList.length} item(s))
                        </div>
                        <div className="text-[11px] text-[var(--text-muted)]">
                          Uses atomic rename + parallel Win32 background deletion (no UI freeze)
                        </div>
                      </div>
                      <div className="flex flex-wrap items-center gap-2.5">
                        <DeleteModeSwitch useRecycleBin={cleanRecycle} onChange={setCleanRecycle} />
                        <Button
                          variant={cleanRecycle ? "default" : "danger"}
                          className={cn(
                            cleanRecycle && "border-emerald-500/40 bg-emerald-500/15 text-emerald-600 dark:text-emerald-300 hover:bg-emerald-500/25"
                          )}
                          disabled={selectedCleanupList.length === 0}
                          onClick={() =>
                            onCleanPaths(
                              project.path,
                              selectedCleanupList.map((a) => a.path),
                              cleanRecycle
                            ).then(() => GetProjectArtifacts(project.path).then(setArtifactsData))
                          }
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                          {cleanRecycle ? "Move Selected to Bin" : "Delete Selected Permanently"}
                        </Button>
                      </div>
                    </div>

                    <ArtifactListSection
                      title="Smart Artifacts (Safe to regenerate)"
                      items={artifactsData?.smartArtifacts || []}
                      selected={selectedCleanPaths}
                      onToggle={(p, v) => setSelectedCleanPaths((prev) => ({ ...prev, [p]: v }))}
                    />

                    {project.git?.hasGit && (
                      <ArtifactListSection
                        title="Git Ignored Files & Folders (.env* protected)"
                        items={artifactsData?.gitIgnored || []}
                        selected={selectedCleanPaths}
                        onToggle={(p, v) => setSelectedCleanPaths((prev) => ({ ...prev, [p]: v }))}
                      />
                    )}
                  </>
                )}
              </Tabs.Content>

              {/* SAFE DELETE */}
              <Tabs.Content value="delete" className="space-y-4 outline-none">
                {project.isSelf ? (
                  <div className="rounded-xl border border-sky-500/40 bg-sky-500/10 p-5 flex items-start gap-3">
                    <Lock className="h-5 w-5 text-sky-400 shrink-0 mt-0.5" />
                    <div className="text-xs space-y-1">
                      <div className="font-semibold text-sm">Self-Protection Active</div>
                      <p className="text-[var(--text-secondary)]">
                        This is Dev Dashboard's own repository ({project.path}). Deleting it from inside the app is permanently disabled.
                      </p>
                    </div>
                  </div>
                ) : (
                  <div className="space-y-4">
                    <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 space-y-2.5">
                      <h3 className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                        Backup Safety Checklist
                      </h3>
                      <CheckItem ok={g?.hasGit} label="Git repository initialized" />
                      <CheckItem ok={g?.hasRemote} label={`Remote origin configured (${g?.remoteUrl || "none"})`} />
                      <CheckItem
                        ok={g?.hasGit && g.modifiedCount === 0 && g.stagedCount === 0 && g.untrackedCount === 0}
                        label="Working tree clean (0 modified / untracked)"
                      />
                      <CheckItem ok={g?.hasGit && g.stashCount === 0} label={`0 stashes (${g?.stashCount || 0} found)`} />
                      <CheckItem
                        ok={g?.hasGit && g.totalUnpushedCommits === 0 && (!g.isDetachedHead || g.detachedOnRemote)}
                        label={`All commits pushed across all branches (${g?.totalUnpushedCommits || 0} unpushed)`}
                      />
                    </div>

                    {g?.sensitiveIgnored && g.sensitiveIgnored.length > 0 && (
                      <div className="rounded-xl border border-amber-500/40 bg-amber-500/10 p-4 space-y-1.5">
                        <div className="flex items-center gap-2 text-xs font-semibold text-amber-400">
                          <AlertTriangle className="h-4 w-4" />
                          <span>Local-only sensitive/ignored files detected (NOT on origin!)</span>
                        </div>
                        <ul className="text-xs font-mono text-[var(--text-secondary)] list-disc pl-5">
                          {g.sensitiveIgnored.map((f) => (
                            <li key={f}>{f}</li>
                          ))}
                        </ul>
                      </div>
                    )}

                    <div className="rounded-xl border border-rose-500/35 bg-rose-500/5 p-4 space-y-3">
                      <div className="flex flex-wrap items-center justify-between gap-3">
                        <div className="text-xs">
                          <div className={cn("font-semibold", deleteRecycle ? "text-emerald-500" : "text-rose-500")}>
                            Delete local copy ({formatBytes(project.totalBytes)})
                          </div>
                          <div className="text-[var(--text-muted)]">
                            {isFullyBackedUp
                              ? "Repository is backed up on origin (saved to GitHub view for 1-click clone back)."
                              : "WARNING: Unpushed or unversioned work will be lost!"}
                          </div>
                        </div>
                        <DeleteModeSwitch useRecycleBin={deleteRecycle} onChange={setDeleteRecycle} />
                      </div>

                      {!isFullyBackedUp && (
                        <Input
                          value={deleteConfirmText}
                          onChange={(e) => setDeleteConfirmText(e.target.value)}
                          placeholder={`Type "${project.name}" to confirm deleting unbacked project`}
                        />
                      )}

                      <div className="flex justify-end gap-2">
                        {!isFullyBackedUp && g?.hasRemote && (
                          <Button variant="outline" onClick={() => onTabChange("git")}>
                            Go to Git & Quick Push
                          </Button>
                        )}
                        <Button
                          variant="danger"
                          disabled={!canDelete || deleting}
                          onClick={async () => {
                            setDeleting(true);
                            try {
                              await onDeleteProject(project.path, deleteRecycle);
                              onClose();
                            } finally {
                              setDeleting(false);
                            }
                          }}
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                          {deleting ? "Deleting..." : "Delete Local Project"}
                        </Button>
                      </div>
                    </div>
                  </div>
                )}
              </Tabs.Content>
            </div>
          </Tabs.Root>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}

function CheckItem({ ok, label }: { ok?: boolean; label: string }) {
  return (
    <div className="flex items-center gap-2 text-xs">
      {ok ? (
        <CheckCircle2 className="h-4 w-4 text-emerald-500 shrink-0" />
      ) : (
        <ShieldAlert className="h-4 w-4 text-rose-500 shrink-0" />
      )}
      <span className={ok ? "text-[var(--text-primary)]" : "text-rose-400"}>{label}</span>
    </div>
  );
}

function ArtifactListSection({
  title,
  items,
  selected,
  onToggle,
}: {
  title: string;
  items: types.ArtifactEntry[];
  selected: Record<string, boolean>;
  onToggle: (path: string, checked: boolean) => void;
}) {
  return (
    <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] overflow-hidden">
      <div className="px-3.5 py-2 border-b border-[var(--border-subtle)] text-xs font-semibold flex items-center justify-between">
        <span>{title}</span>
        <span className="text-[var(--text-muted)] tabular-nums">{items.length} item(s)</span>
      </div>
      {items.length === 0 ? (
        <div className="p-3.5 text-xs text-[var(--text-muted)]">None detected.</div>
      ) : (
        <div className="divide-y divide-[var(--border-subtle)] max-h-60 overflow-y-auto">
          {items.map((item) => (
            <label
              key={item.path}
              className="flex items-center justify-between gap-3 px-3.5 py-2 text-xs hover:bg-[var(--bg-elevated)]/60 cursor-pointer"
            >
              <div className="flex items-center gap-2.5 min-w-0">
                <Checkbox
                  checked={Boolean(selected[item.path])}
                  onCheckedChange={(v) => onToggle(item.path, v)}
                />
                <div className="min-w-0">
                  <div className="flex items-center gap-1.5">
                    <span className="font-medium truncate">{item.relPath || item.name}</span>
                    {item.isSensitive && <Badge tone="rose">Sensitive</Badge>}
                    {!item.isSensitive && <Badge tone="neutral">{item.kind}</Badge>}
                  </div>
                  {item.note && (
                    <div className="text-[10px] text-[var(--text-muted)] truncate">{item.note}</div>
                  )}
                </div>
              </div>
              <div className="text-right shrink-0 tabular-nums">
                <div className="font-semibold">{formatBytes(item.bytes)}</div>
                <div className="text-[10px] text-[var(--text-muted)]">
                  {formatNumber(item.files)} files
                </div>
              </div>
            </label>
          ))}
        </div>
      )}
    </div>
  );
}
