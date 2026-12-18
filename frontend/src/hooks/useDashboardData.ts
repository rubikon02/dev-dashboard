import { useCallback, useEffect, useRef, useState } from "react";
import { EventsOn } from "../../wailsjs/runtime/runtime";
import {
  CancelFetch,
  CleanPaths,
  DeleteProject,
  FetchAllRepos,
  FetchRepo,
  GetInitialState,
  InitGit,
  OpenFolder,
  OpenInTool,
  OpenURL,
  PublishToGitHub,
  PushRepo,
  QuickCommitAndPush,
  RefreshIDEs,
  RefreshProject,
  SaveProjectMeta,
  ScanAll,
  ToggleContainer,
  ToggleHidden,
  TogglePin,
  UpdateConfig,
} from "../../wailsjs/go/main/App";
import { types } from "../../wailsjs/go/models";
import { normalizePath } from "../lib/utils";

export interface ScanProgressState {
  active: boolean;
  phase: string;
  current: number;
  total: number;
  itemName: string;
  bytesSeen: number;
}

export interface FetchProgressState {
  active: boolean;
  current: number;
  total: number;
  repoName: string;
  errors: number;
}

export interface DeleteJobState {
  jobId: string;
  label: string;
  filesDeleted: number;
  bytesFreed: number;
  done: boolean;
  error?: string;
}

export interface ToastItem {
  id: string;
  tone: "info" | "success" | "error";
  text: string;
}

export function useDashboardData() {
  const [config, setConfig] = useState<types.AppConfig | null>(null);
  const [snapshot, setSnapshot] = useState<types.DashboardSnapshot | null>(null);
  const [detectedIDEs, setDetectedIDEs] = useState<types.DetectedIDE[]>([]);
  const [loadingInitial, setLoadingInitial] = useState(true);

  const [scanProgress, setScanProgress] = useState<ScanProgressState>({
    active: false,
    phase: "",
    current: 0,
    total: 0,
    itemName: "",
    bytesSeen: 0,
  });

  const [fetchProgress, setFetchProgress] = useState<FetchProgressState>({
    active: false,
    current: 0,
    total: 0,
    repoName: "",
    errors: 0,
  });

  const [deleteJobs, setDeleteJobs] = useState<Record<string, DeleteJobState>>({});
  const [toasts, setToasts] = useState<ToastItem[]>([]);
  const scanRunningRef = useRef(false);

  const pushToast = useCallback((text: string, tone: ToastItem["tone"] = "info") => {
    const id = Math.random().toString(36).slice(2, 9);
    setToasts((prev) => [...prev.slice(-3), { id, tone, text }]);
    setTimeout(() => {
      setToasts((prev) => prev.filter((t) => t.id !== id));
    }, 3600);
  }, []);

  const applyTheme = useCallback((theme?: string) => {
    const root = document.documentElement;
    if (theme === "light") {
      root.classList.remove("dark");
    } else {
      root.classList.add("dark");
    }
  }, []);

  const triggerScan = useCallback(async () => {
    if (scanRunningRef.current) return;
    scanRunningRef.current = true;
    setScanProgress({
      active: true,
      phase: "discovering",
      current: 0,
      total: 0,
      itemName: "",
      bytesSeen: 0,
    });
    try {
      const fresh = await ScanAll();
      setSnapshot(fresh);
    } catch (err) {
      pushToast(`Scan failed: ${String(err)}`, "error");
    } finally {
      scanRunningRef.current = false;
      setScanProgress((prev) => ({ ...prev, active: false }));
    }
  }, [pushToast]);

  useEffect(() => {
    let mounted = true;
    GetInitialState()
      .then((state) => {
        if (!mounted) return;
        setConfig(state.config);
        applyTheme(state.config?.theme);
        setDetectedIDEs(state.detectedIdes || []);
        const hasCache = Boolean(
          state.snapshot && state.snapshot.projects && state.snapshot.projects.length > 0
        );
        if (hasCache) {
          setSnapshot(state.snapshot);
        }
        setLoadingInitial(false);
        if ((state.config?.autoScanOnStartup ?? true) || !hasCache) {
          triggerScan();
        }
      })
      .catch((err) => {
        if (!mounted) return;
        setLoadingInitial(false);
        pushToast(`Failed to load initial state: ${String(err)}`, "error");
      });

    const offScanProg = EventsOn("scan:progress", (ev: any) => {
      setScanProgress({
        active: ev.phase !== "done",
        phase: ev.phase || "scanning",
        current: ev.current || 0,
        total: ev.total || 0,
        itemName: ev.itemName || "",
        bytesSeen: ev.bytesSeen || 0,
      });
    });

    const offScanComplete = EventsOn("scan:complete", (snap: types.DashboardSnapshot) => {
      setSnapshot(snap);
      setScanProgress((prev) => ({ ...prev, active: false }));
    });

    const offFetchProg = EventsOn("fetch:progress", (ev: any) => {
      if (ev.git && ev.repoPath) {
        const normTarget = normalizePath(ev.repoPath);
        setSnapshot((prev) => {
          if (!prev) return prev;
          return {
            ...prev,
            projects: prev.projects.map((p) =>
              normalizePath(p.path) === normTarget ? { ...p, git: ev.git } : p
            ),
          } as types.DashboardSnapshot;
        });
      }
      setFetchProgress((prev) => ({
        active: !ev.done,
        current: ev.current || 0,
        total: ev.total || prev.total,
        repoName: ev.repoName || "",
        errors: ev.done ? prev.errors : prev.errors + (ev.success === false ? 1 : 0),
      }));
      if (ev.done) {
        pushToast(`Fetched ${ev.current} repositories`, "success");
      }
    });

    const offDeleteProg = EventsOn("delete:progress", (ev: any) => {
      setDeleteJobs((prev) => ({
        ...prev,
        [ev.jobId]: {
          jobId: ev.jobId,
          label: ev.label,
          filesDeleted: ev.filesDeleted || 0,
          bytesFreed: ev.bytesFreed || 0,
          done: Boolean(ev.done),
          error: ev.error,
        },
      }));
      if (ev.done) {
        if (ev.error) {
          pushToast(`Cleanup issue (${ev.label}): ${ev.error}`, "error");
        } else {
          pushToast(`Cleaned ${ev.label}`, "success");
        }
        setTimeout(() => {
          setDeleteJobs((prev) => {
            const copy = { ...prev };
            delete copy[ev.jobId];
            return copy;
          });
        }, 2500);
      }
    });

    return () => {
      mounted = false;
      offScanProg();
      offScanComplete();
      offFetchProg();
      offDeleteProg();
    };
  }, [applyTheme, pushToast, triggerScan]);

  const startFetchAll = useCallback(async () => {
    setFetchProgress({ active: true, current: 0, total: 0, repoName: "Starting...", errors: 0 });
    try {
      const count = await FetchAllRepos();
      if (count === 0) {
        setFetchProgress({ active: false, current: 0, total: 0, repoName: "", errors: 0 });
        pushToast("No repositories with remotes to fetch", "info");
      } else {
        setFetchProgress((prev) => ({ ...prev, total: count }));
      }
    } catch (err) {
      setFetchProgress({ active: false, current: 0, total: 0, repoName: "", errors: 0 });
      pushToast(`Fetch failed: ${String(err)}`, "error");
    }
  }, [pushToast]);

  const cancelFetch = useCallback(async () => {
    await CancelFetch();
    setFetchProgress((prev) => ({ ...prev, active: false }));
    pushToast("Fetch cancelled", "info");
  }, [pushToast]);

  const fetchSingle = useCallback(
    async (projectPath: string) => {
      try {
        const git = await FetchRepo(projectPath);
        const norm = normalizePath(projectPath);
        setSnapshot((prev) =>
          prev
            ? ({
                ...prev,
                projects: prev.projects.map((p) =>
                  normalizePath(p.path) === norm ? { ...p, git } : p
                ),
              } as types.DashboardSnapshot)
            : prev
        );
        pushToast("Repository fetched", "success");
        return git;
      } catch (err) {
        pushToast(`Fetch failed: ${String(err)}`, "error");
        throw err;
      }
    },
    [pushToast]
  );

  const refreshOne = useCallback(async (projectPath: string) => {
    const updated = await RefreshProject(projectPath);
    const norm = normalizePath(projectPath);
    setSnapshot((prev) =>
      prev
        ? ({
            ...prev,
            projects: prev.projects.map((p) => (normalizePath(p.path) === norm ? updated : p)),
          } as types.DashboardSnapshot)
        : prev
    );
    return updated;
  }, []);

  const openTool = useCallback(
    async (projectPath: string, toolID: string) => {
      try {
        await OpenInTool(projectPath, toolID);
      } catch (err) {
        pushToast(`Open failed: ${String(err)}`, "error");
      }
    },
    [pushToast]
  );

  const openFolderPath = useCallback(
    async (folderPath: string) => {
      try {
        await OpenFolder(folderPath);
      } catch (err) {
        pushToast(`Open folder failed: ${String(err)}`, "error");
      }
    },
    [pushToast]
  );

  const openRemoteURL = useCallback(
    async (url: string) => {
      if (!url) return;
      try {
        await OpenURL(url);
      } catch (err) {
        pushToast(`Open URL failed: ${String(err)}`, "error");
      }
    },
    [pushToast]
  );

  const togglePin = useCallback(async (projectPath: string) => {
    const nextCfg = await TogglePin(projectPath);
    setConfig(nextCfg);
    const norm = normalizePath(projectPath);
    setSnapshot((prev) =>
      prev
        ? ({
            ...prev,
            projects: prev.projects.map((p) =>
              normalizePath(p.path) === norm ? { ...p, isPinned: !p.isPinned } : p
            ),
          } as types.DashboardSnapshot)
        : prev
    );
  }, []);

  const toggleHidden = useCallback(async (projectPath: string) => {
    const nextCfg = await ToggleHidden(projectPath);
    setConfig(nextCfg);
    const norm = normalizePath(projectPath);
    setSnapshot((prev) =>
      prev
        ? ({
            ...prev,
            projects: prev.projects.map((p) =>
              normalizePath(p.path) === norm ? { ...p, isHidden: !p.isHidden } : p
            ),
          } as types.DashboardSnapshot)
        : prev
    );
  }, []);

  const toggleContainer = useCallback(
    async (projectPath: string) => {
      const nextCfg = await ToggleContainer(projectPath);
      setConfig(nextCfg);
      pushToast("Container setting updated — rescanning...", "info");
      triggerScan();
    },
    [pushToast, triggerScan]
  );

  const saveMeta = useCallback(
    async (projectPath: string, note: string, tags: string[]) => {
      const nextCfg = await SaveProjectMeta(projectPath, note, tags);
      setConfig(nextCfg);
      const norm = normalizePath(projectPath);
      setSnapshot((prev) =>
        prev
          ? ({
              ...prev,
              projects: prev.projects.map((p) =>
                normalizePath(p.path) === norm ? { ...p, note, tags } : p
              ),
            } as types.DashboardSnapshot)
          : prev
      );
      pushToast("Saved project note & tags", "success");
    },
    [pushToast]
  );

  const saveConfig = useCallback(
    async (nextCfg: types.AppConfig, rescan = false) => {
      const saved = await UpdateConfig(nextCfg);
      setConfig(saved);
      applyTheme(saved.theme);
      const ides = await RefreshIDEs();
      setDetectedIDEs(ides);
      if (rescan) {
        triggerScan();
      }
      return saved;
    },
    [applyTheme, triggerScan]
  );

  const toggleTheme = useCallback(async () => {
    if (!config) return;
    const nextTheme = config.theme === "light" ? "dark" : "light";
    await saveConfig({ ...config, theme: nextTheme } as types.AppConfig, false);
  }, [config, saveConfig]);

  const cleanProjectPaths = useCallback(
    async (projectPath: string, paths: string[], useRecycleBin: boolean) => {
      const count = await CleanPaths(projectPath, paths, useRecycleBin);
      pushToast(`Started cleanup of ${count} item(s)`, "info");
      await refreshOne(projectPath);
      return count;
    },
    [pushToast, refreshOne]
  );

  const deleteWholeProject = useCallback(
    async (projectPath: string, useRecycleBin: boolean) => {
      await DeleteProject(projectPath, useRecycleBin);
      const norm = normalizePath(projectPath);
      setSnapshot((prev) => {
        if (!prev) return prev;
        const target = prev.projects.find((p) => normalizePath(p.path) === norm);
        return {
          ...prev,
          totalBytes: Math.max(0, prev.totalBytes - (target?.totalBytes || 0)),
          reclaimableBytes: Math.max(0, prev.reclaimableBytes - (target?.reclaimableBytes || 0)),
          projects: prev.projects.filter((p) => normalizePath(p.path) !== norm),
        } as types.DashboardSnapshot;
      });
      pushToast(`Deleted ${projectPath}`, "success");
    },
    [pushToast]
  );

  const quickCommitPush = useCallback(
    async (projectPath: string, message: string, stageAll: boolean) => {
      const git = await QuickCommitAndPush(projectPath, message, stageAll);
      const norm = normalizePath(projectPath);
      setSnapshot((prev) =>
        prev
          ? ({
              ...prev,
              projects: prev.projects.map((p) =>
                normalizePath(p.path) === norm ? { ...p, git } : p
              ),
            } as types.DashboardSnapshot)
          : prev
      );
      pushToast("Committed & pushed to remote", "success");
      return git;
    },
    [pushToast]
  );

  const pushOnly = useCallback(
    async (projectPath: string) => {
      const git = await PushRepo(projectPath);
      const norm = normalizePath(projectPath);
      setSnapshot((prev) =>
        prev
          ? ({
              ...prev,
              projects: prev.projects.map((p) =>
                normalizePath(p.path) === norm ? { ...p, git } : p
              ),
            } as types.DashboardSnapshot)
          : prev
      );
      pushToast("Pushed commits to remote", "success");
      return git;
    },
    [pushToast]
  );

  const initGitRepo = useCallback(
    async (projectPath: string) => {
      const git = await InitGit(projectPath);
      const norm = normalizePath(projectPath);
      setSnapshot((prev) =>
        prev
          ? ({
              ...prev,
              projects: prev.projects.map((p) =>
                normalizePath(p.path) === norm ? { ...p, git } : p
              ),
            } as types.DashboardSnapshot)
          : prev
      );
      pushToast("Initialized git repository", "success");
      return git;
    },
    [pushToast]
  );

  const publishRepoToGitHub = useCallback(
    async (projectPath: string, repoName: string, isPrivate: boolean) => {
      const git = await PublishToGitHub(projectPath, repoName, isPrivate);
      const norm = normalizePath(projectPath);
      setSnapshot((prev) =>
        prev
          ? ({
              ...prev,
              projects: prev.projects.map((p) =>
                normalizePath(p.path) === norm ? { ...p, git } : p
              ),
            } as types.DashboardSnapshot)
          : prev
      );
      pushToast(`Published ${repoName} to GitHub`, "success");
      return git;
    },
    [pushToast]
  );

  return {
    config,
    snapshot,
    detectedIDEs,
    loadingInitial,
    scanProgress,
    fetchProgress,
    deleteJobs,
    toasts,
    pushToast,
    triggerScan,
    startFetchAll,
    cancelFetch,
    fetchSingle,
    refreshOne,
    openTool,
    openFolderPath,
    openRemoteURL,
    togglePin,
    toggleHidden,
    toggleContainer,
    saveMeta,
    saveConfig,
    toggleTheme,
    cleanProjectPaths,
    deleteWholeProject,
    quickCommitPush,
    pushOnly,
    initGitRepo,
    publishRepoToGitHub,
  };
}
