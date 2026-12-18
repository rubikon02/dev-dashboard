import { useCallback, useMemo, useRef, useState } from "react";
import { ActivityView } from "./components/ActivityView";
import { BackgroundTasksBar } from "./components/BackgroundTasksBar";
import { CommandPalette } from "./components/CommandPalette";
import { DiskOverviewView } from "./components/DiskOverviewView";
import { FilterBar } from "./components/FilterBar";
import { HeaderBar } from "./components/HeaderBar";
import { KpiStrip } from "./components/KpiStrip";
import { ProjectDrawer } from "./components/ProjectDrawer";
import { ProjectTable } from "./components/ProjectTable";
import { SettingsModal } from "./components/SettingsModal";
import { ShortcutsModal } from "./components/ShortcutsModal";
import { SpaceOptimizerView } from "./components/SpaceOptimizerView";
import { TooltipProvider } from "./components/ui/primitives";
import { useDashboardData } from "./hooks/useDashboardData";
import { useKeyboardShortcuts } from "./hooks/useKeyboardShortcuts";
import { AppView, daysSince, DrawerTab, FilterPreset, formatBytes } from "./lib/utils";
import { types } from "../wailsjs/go/models";

function matchesPreset(p: types.Project, preset: FilterPreset): boolean {
  if (preset === "hidden") return Boolean(p.isHidden || p.suggestedTool);
  if (p.isHidden) return false;
  switch (preset) {
    case "all":
      return true;
    case "mine":
      return Boolean(p.git?.isOwnedByUser);
    case "external":
      return Boolean(p.git?.hasRemote && !p.git?.isOwnedByUser);
    case "backed_up":
      return p.git?.backupStatus === "backed_up";
    case "needs_push":
      return p.git?.backupStatus === "needs_push";
    case "local_only":
      return p.git?.backupStatus === "local_only";
    case "no_git":
      return !p.git?.hasGit;
    case "remote_updates":
      return (
        p.git?.activityState === "remote_newer" ||
        p.git?.activityState === "behind" ||
        p.git?.activityState === "diverged"
      );
    case "heavy":
      return (p.totalBytes || 0) >= 1024 * 1024 * 1024;
    case "stale": {
      const d = daysSince(p.lastModified);
      return d !== null && d >= 90 && (p.totalBytes || 0) >= 500 * 1024 * 1024;
    }
    default:
      return true;
  }
}

export function App() {
  const data = useDashboardData();

  const [activeView, setActiveView] = useState<AppView>("projects");
  const [search, setSearch] = useState("");
  const [activeFilter, setActiveFilter] = useState<FilterPreset>("all");
  const [selectedPath, setSelectedPath] = useState<string | null>(null);

  const [drawerProjectPath, setDrawerProjectPath] = useState<string | null>(null);
  const [drawerTab, setDrawerTab] = useState<DrawerTab>("overview");
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [shortcutsOpen, setShortcutsOpen] = useState(false);
  const [settingsOpen, setSettingsOpen] = useState(false);

  const searchInputRef = useRef<HTMLInputElement>(null);
  const projects = data.snapshot?.projects || [];

  const filterCounts = useMemo(() => {
    const presets: FilterPreset[] = [
      "all",
      "mine",
      "external",
      "backed_up",
      "needs_push",
      "local_only",
      "no_git",
      "remote_updates",
      "heavy",
      "stale",
      "hidden",
    ];
    const out = {} as Record<FilterPreset, number>;
    for (const pr of presets) {
      out[pr] = projects.filter((p) => matchesPreset(p, pr)).length;
    }
    return out;
  }, [projects]);

  const filteredProjects = useMemo(() => {
    const q = search.trim().toLowerCase();
    return projects.filter((p) => {
      if (!matchesPreset(p, activeFilter)) return false;
      if (!q) return true;
      const hay = [
        p.name,
        p.path,
        p.note,
        p.unityVersion,
        ...(p.stacks || []),
        ...(p.tags || []),
        p.git?.currentBranch,
        p.git?.owner,
      ]
        .filter(Boolean)
        .join(" ")
        .toLowerCase();
      return hay.includes(q);
    });
  }, [projects, activeFilter, search]);

  const selectedProject = useMemo(() => {
    if (!selectedPath) return filteredProjects[0] || null;
    return filteredProjects.find((p) => p.path === selectedPath) || filteredProjects[0] || null;
  }, [filteredProjects, selectedPath]);

  const drawerProject = useMemo(() => {
    if (!drawerProjectPath) return null;
    return projects.find((p) => p.path === drawerProjectPath) || null;
  }, [projects, drawerProjectPath]);

  const openDrawer = useCallback((project: types.Project, tab: DrawerTab = "overview") => {
    setSelectedPath(project.path);
    setDrawerProjectPath(project.path);
    setDrawerTab(tab);
  }, []);

  const looseFiles = useMemo(
    () => data.snapshot?.looseFiles || [],
    [data.snapshot?.looseFiles]
  );

  const handleFetchRepo = useCallback(
    (p: string) => {
      data.fetchSingle(p);
    },
    [data.fetchSingle]
  );

  useKeyboardShortcuts({
    disabled: paletteOpen || shortcutsOpen || settingsOpen,
    drawerOpen: Boolean(drawerProject),
    onOpenCommandPalette: () => setPaletteOpen((v) => !v),
    onOpenShortcuts: () => setShortcutsOpen((v) => !v),
    onOpenSettings: () => setSettingsOpen((v) => !v),
    onRescan: data.triggerScan,
    onFetchAll: data.startFetchAll,
    onFocusSearch: () => {
      setActiveView("projects");
      setTimeout(() => searchInputRef.current?.focus(), 0);
    },
    onSwitchView: (idx) => {
      if (idx === 1) setActiveView("projects");
      if (idx === 2) setActiveView("disk");
      if (idx === 3) setActiveView("optimizer");
      if (idx === 4) setActiveView("activity");
    },
    onEscape: () => {
      if (paletteOpen) setPaletteOpen(false);
      else if (shortcutsOpen) setShortcutsOpen(false);
      else if (settingsOpen) setSettingsOpen(false);
      else if (drawerProject) setDrawerProjectPath(null);
      else if (search) setSearch("");
    },
    onMoveSelection: (delta) => {
      if (activeView !== "projects" || filteredProjects.length === 0) return;
      const curIdx = selectedProject
        ? filteredProjects.findIndex((p) => p.path === selectedProject.path)
        : -1;
      const nextIdx = Math.max(0, Math.min(filteredProjects.length - 1, curIdx + delta));
      setSelectedPath(filteredProjects[nextIdx].path);
    },
    onOpenDrawer: () => {
      if (activeView === "projects" && selectedProject) {
        openDrawer(selectedProject, "overview");
      }
    },
    onQuickAction: (action) => {
      if (activeView !== "projects" || !selectedProject) return;
      switch (action) {
        case "ide":
          data.openTool(
            selectedProject.path,
            selectedProject.recommendedIde || "antigravity-ide"
          );
          break;
        case "explorer":
          data.openTool(selectedProject.path, "explorer");
          break;
        case "terminal":
          data.openTool(selectedProject.path, "terminal");
          break;
        case "github":
          if (selectedProject.git?.webUrl) data.openRemoteURL(selectedProject.git.webUrl);
          break;
        case "fetch":
          if (selectedProject.git?.hasRemote) data.fetchSingle(selectedProject.path);
          break;
        case "cleanup":
          openDrawer(selectedProject, "cleanup");
          break;
        case "pin":
          data.togglePin(selectedProject.path);
          break;
      }
    },
  });

  return (
    <TooltipProvider>
      <div className="h-screen w-screen flex flex-col bg-[var(--bg-canvas)] text-[var(--text-primary)] overflow-hidden">
        <HeaderBar
          activeView={activeView}
          onChangeView={setActiveView}
          onOpenCommandPalette={() => setPaletteOpen(true)}
          onFetchAll={data.startFetchAll}
          onCancelFetch={data.cancelFetch}
          fetchActive={data.fetchProgress.active}
          onRescan={data.triggerScan}
          scanActive={data.scanProgress.active}
          onOpenShortcuts={() => setShortcutsOpen(true)}
          onOpenSettings={() => setSettingsOpen(true)}
          theme={data.config?.theme || "dark"}
          onToggleTheme={data.toggleTheme}
        />

        <main className="flex-1 min-h-0 p-4 flex flex-col gap-3 max-w-[1600px] w-full mx-auto">
          <KpiStrip
            snapshot={data.snapshot}
            activeFilter={activeFilter}
            onSelectFilter={(f) => {
              setActiveFilter(f);
              setActiveView("projects");
            }}
            onOpenView={setActiveView}
          />

          {activeView === "projects" && (
            <>
              <div className="flex items-center justify-between gap-2 flex-wrap">
                <div className="flex-1 min-w-0">
                  <FilterBar
                    search={search}
                    onSearchChange={setSearch}
                    searchInputRef={searchInputRef}
                    activeFilter={activeFilter}
                    onFilterChange={setActiveFilter}
                    githubUsername={data.config?.githubUsername || "rubikon02"}
                    counts={filterCounts}
                  />
                </div>
                {data.snapshot && (
                  <span className="text-[11px] text-[var(--text-muted)] tabular-nums shrink-0">
                    {data.snapshot.fromCache
                      ? "Cached · refreshing..."
                      : `Scanned ${formatBytes(data.snapshot.totalBytes)} in ${(
                          (data.snapshot.scanDurationMs || 0) / 1000
                        ).toFixed(2)}s`}
                  </span>
                )}
              </div>

              <ProjectTable
                projects={filteredProjects}
                looseFiles={looseFiles}
                detectedIDEs={data.detectedIDEs}
                selectedPath={selectedProject?.path || null}
                onSelectPath={setSelectedPath}
                onOpenDrawer={openDrawer}
                onOpenTool={data.openTool}
                onOpenFolder={data.openFolderPath}
                onOpenURL={data.openRemoteURL}
                onFetchRepo={handleFetchRepo}
                onTogglePin={data.togglePin}
              />
            </>
          )}

          {activeView === "disk" && (
            <DiskOverviewView
              snapshot={data.snapshot}
              onOpenDrawer={openDrawer}
              onOpenFolder={data.openFolderPath}
              onCleanPaths={data.cleanProjectPaths}
            />
          )}

          {activeView === "optimizer" && (
            <SpaceOptimizerView
              projects={projects}
              onCleanPaths={data.cleanProjectPaths}
              onOpenFolder={data.openFolderPath}
              onRescan={data.triggerScan}
            />
          )}

          {activeView === "activity" && (
            <ActivityView projects={projects} onOpenDrawer={openDrawer} />
          )}
        </main>

        <BackgroundTasksBar
          scan={data.scanProgress}
          fetch={data.fetchProgress}
          deleteJobs={data.deleteJobs}
          toasts={data.toasts}
          onCancelFetch={data.cancelFetch}
        />

        <ProjectDrawer
          project={drawerProject}
          open={Boolean(drawerProject)}
          activeTab={drawerTab}
          onTabChange={setDrawerTab}
          onClose={() => setDrawerProjectPath(null)}
          detectedIDEs={data.detectedIDEs}
          onOpenTool={data.openTool}
          onOpenFolder={data.openFolderPath}
          onOpenURL={data.openRemoteURL}
          onFetchRepo={data.fetchSingle}
          onPushOnly={data.pushOnly}
          onQuickCommitPush={data.quickCommitPush}
          onInitGit={data.initGitRepo}
          onPublishGitHub={data.publishRepoToGitHub}
          onCleanPaths={data.cleanProjectPaths}
          onDeleteProject={data.deleteWholeProject}
          onSaveMeta={data.saveMeta}
          onToggleHidden={data.toggleHidden}
          onToggleContainer={data.toggleContainer}
        />

        <CommandPalette
          open={paletteOpen}
          onOpenChange={setPaletteOpen}
          projects={projects}
          onSwitchView={setActiveView}
          onFetchAll={data.startFetchAll}
          onRescan={data.triggerScan}
          onToggleTheme={data.toggleTheme}
          onOpenShortcuts={() => setShortcutsOpen(true)}
          onOpenSettings={() => setSettingsOpen(true)}
          onOpenTool={data.openTool}
          onOpenURL={data.openRemoteURL}
          onOpenDrawer={openDrawer}
          onFetchRepo={(p) => {
            data.fetchSingle(p);
          }}
        />

        <ShortcutsModal open={shortcutsOpen} onOpenChange={setShortcutsOpen} />

        <SettingsModal
          open={settingsOpen}
          onOpenChange={setSettingsOpen}
          config={data.config}
          detectedIDEs={data.detectedIDEs}
          onSaveConfig={data.saveConfig}
        />
      </div>
    </TooltipProvider>
  );
}

export default App;
