package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"dev-dashboard/internal/config"
	"dev-dashboard/internal/gitops"
	"dev-dashboard/internal/launcher"
	"dev-dashboard/internal/scanner"
	"dev-dashboard/internal/types"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// App is the main Wails application facade bound to the React frontend.
type App struct {
	ctx          context.Context
	store        *config.Store
	selfPath     string
	deleter      *scanner.Deleter
	mu           sync.RWMutex
	cfg          types.AppConfig
	snapshot     types.DashboardSnapshot
	detectedIDEs []types.DetectedIDE
	fetchCancel  context.CancelFunc
	scanCancel   context.CancelFunc
}

// NewApp initializes config store, self-protection path, and deleter.
func NewApp() *App {
	store, err := config.NewStore()
	if err != nil {
		store = config.NewStoreAt(filepath.Join(".", ".devdash-data"))
	}
	cfg, _ := store.LoadConfig()
	selfPath := scanner.DetectSelfProjectPath()

	a := &App{
		store:    store,
		selfPath: selfPath,
		cfg:      cfg,
	}
	a.deleter = scanner.NewDeleter(cfg.RootDirs, selfPath, func(ev types.DeleteProgressEvent) {
		if a.ctx != nil {
			wailsruntime.EventsEmit(a.ctx, "delete:progress", ev)
		}
	})
	if cached, ok := store.LoadCache(); ok {
		a.snapshot = cached
	}
	a.detectedIDEs = launcher.DetectIDEs(cfg.CustomIDEPaths)
	return a
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	go a.deleter.SweepLeftoverTrash(ctx)
}

func (a *App) shutdown(ctx context.Context) {
	a.mu.Lock()
	if a.fetchCancel != nil {
		a.fetchCancel()
	}
	if a.scanCancel != nil {
		a.scanCancel()
	}
	a.mu.Unlock()
}

// GetInitialState returns persisted config, cached snapshot (for instant startup), and detected IDEs.
func (a *App) GetInitialState() types.InitialState {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return types.InitialState{
		Config:       a.cfg,
		Snapshot:     a.snapshot,
		DetectedIDEs: a.detectedIDEs,
		SelfPath:     a.selfPath,
	}
}

// RefreshIDEs re-detects installed editors, JetBrains IDEs, and Unity versions.
func (a *App) RefreshIDEs() []types.DetectedIDE {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.detectedIDEs = launcher.DetectIDEs(a.cfg.CustomIDEPaths)
	return append([]types.DetectedIDE(nil), a.detectedIDEs...)
}

// ScanAll scans all configured workspace roots concurrently (disk + git) and updates the cache.
func (a *App) ScanAll() (types.DashboardSnapshot, error) {
	a.mu.Lock()
	if a.scanCancel != nil {
		a.scanCancel()
	}
	baseCtx := a.ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	ctx, cancel := context.WithCancel(baseCtx)
	a.scanCancel = cancel
	cfg := a.cfg
	selfPath := a.selfPath
	a.mu.Unlock()
	defer cancel()

	start := time.Now()
	a.emit("scan:progress", types.ScanProgressEvent{Phase: "discovering"})

	discovered, looseFiles, err := scanner.DiscoverProjects(cfg, selfPath)
	if err != nil {
		return types.DashboardSnapshot{}, err
	}

	total := len(discovered)
	paths := make([]string, total)
	for i, d := range discovered {
		paths[i] = d.Path
	}

	// Run git inspection in parallel with Win32 disk walking
	var gitMap map[string]types.GitInfo
	var gitWg sync.WaitGroup
	gitWg.Add(1)
	go func() {
		defer gitWg.Done()
		gitMap = gitops.InspectAll(ctx, paths, cfg.GitHubUsername, 8)
	}()

	walkResults := make([]*scanner.WalkResult, total)
	var doneCount atomic.Int32
	var bytesSeen atomic.Int64
	var lastEmitMs atomic.Int64
	sem := make(chan struct{}, 4)
	var walkWg sync.WaitGroup

	for i, d := range discovered {
		idx := i
		item := d
		walkWg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() {
				<-sem
				walkWg.Done()
			}()
			res, err := scanner.ScanProjectFast(ctx, item.Path, 2, false, 4)
			if err == nil {
				walkResults[idx] = res
				bytesSeen.Add(res.Bytes)
			} else {
				walkResults[idx] = &scanner.WalkResult{}
			}
			cur := int(doneCount.Add(1))
			nowMs := time.Now().UnixMilli()
			prevMs := lastEmitMs.Load()
			if cur == total || (nowMs-prevMs >= 200 && lastEmitMs.CompareAndSwap(prevMs, nowMs)) {
				a.emit("scan:progress", types.ScanProgressEvent{
					Phase:     "scanning",
					Current:   cur,
					Total:     total,
					ItemName:  item.Name,
					BytesSeen: bytesSeen.Load(),
				})
			}
		}()
	}
	walkWg.Wait()
	gitWg.Wait()

	if ctx.Err() != nil {
		return types.DashboardSnapshot{}, ctx.Err()
	}

	pinnedSet := toNormalizedSet(cfg.PinnedDirs)
	hiddenSet := toNormalizedSet(cfg.HiddenDirs)
	containerSet := toNormalizedSet(cfg.ContainerDirs)

	projects := make([]types.Project, 0, total)
	var totalBytes, totalFiles, totalDirs, reclaimableBytes int64
	remoteGroups := map[string][]string{}

	for i, d := range discovered {
		wr := walkResults[i]
		if wr == nil {
			wr = &scanner.WalkResult{}
		}
		norm := config.NormalizePath(d.Path)
		gitInfo := gitMap[d.Path]

		var projReclaim int64
		for _, art := range wr.Artifacts {
			if art.SafeDefault {
				projReclaim += art.Bytes
			}
		}

		p := types.Project{
			ID:                 norm,
			Name:               d.Name,
			Path:               d.Path,
			RootDir:            d.RootDir,
			ParentGroup:        d.ParentGroup,
			IsSelf:             d.IsSelf,
			SuggestedContainer: d.SuggestedContainer,
			IsContainer:        containerSet[norm],
			SuggestedTool:      d.SuggestedTool,
			IsHidden:           hiddenSet[norm],
			IsPinned:           pinnedSet[norm],
			Note:               cfg.Notes[norm],
			Tags:               cfg.Tags[norm],
			Stacks:             d.Stacks,
			UnityVersion:       d.UnityVersion,
			UnityProjectPath:   d.UnityProjectPath,
			TotalBytes:         wr.Bytes,
			TotalFiles:         wr.Files,
			TotalDirs:          wr.Dirs,
			LastModified:       wr.LastModified,
			Artifacts:          wr.Artifacts,
			ReclaimableBytes:   projReclaim,
			Git:                gitInfo,
			RecommendedIDE:     d.RecommendedIDE,
		}
		if p.Tags == nil {
			p.Tags = []string{}
		}
		if p.Stacks == nil {
			p.Stacks = []string{}
		}
		if p.Artifacts == nil {
			p.Artifacts = []types.ArtifactEntry{}
		}

		if gitInfo.NormalizedRemote != "" {
			remoteGroups[gitInfo.NormalizedRemote] = append(remoteGroups[gitInfo.NormalizedRemote], d.Path)
		}

		totalBytes += wr.Bytes
		totalFiles += wr.Files
		totalDirs += wr.Dirs
		reclaimableBytes += projReclaim
		projects = append(projects, p)
	}

	for _, lf := range looseFiles {
		totalBytes += lf.Bytes
		totalFiles++
	}

	// Mark duplicate remotes (e.g. metro-simulator & metro-simulator.old)
	for i := range projects {
		nr := projects[i].Git.NormalizedRemote
		if nr == "" {
			continue
		}
		group := remoteGroups[nr]
		if len(group) > 1 {
			var others []string
			for _, gp := range group {
				if !strings.EqualFold(gp, projects[i].Path) {
					others = append(others, gp)
				}
			}
			projects[i].DuplicateRemotePaths = others
		}
	}

	sort.Slice(projects, func(i, j int) bool {
		if projects[i].IsPinned != projects[j].IsPinned {
			return projects[i].IsPinned
		}
		return projects[i].TotalBytes > projects[j].TotalBytes
	})

	if looseFiles == nil {
		looseFiles = []types.LooseFile{}
	}
	snap := types.DashboardSnapshot{
		Projects:         projects,
		LooseFiles:       looseFiles,
		TotalBytes:       totalBytes,
		TotalFiles:       totalFiles,
		TotalDirs:        totalDirs,
		ReclaimableBytes: reclaimableBytes,
		ScanDurationMs:   time.Since(start).Milliseconds(),
		ScannedAt:        time.Now(),
		FromCache:        false,
	}

	a.mu.Lock()
	a.snapshot = snap
	a.mu.Unlock()
	_ = a.store.SaveCache(snap)

	a.emit("scan:progress", types.ScanProgressEvent{Phase: "done", Current: total, Total: total, BytesSeen: totalBytes})
	a.emit("scan:complete", snap)
	return snap, nil
}

// RefreshProject rescans disk size, artifacts, and git status for a single project.
func (a *App) RefreshProject(projectPath string) (types.Project, error) {
	clean := filepath.Clean(projectPath)
	a.mu.RLock()
	cfg := a.cfg
	a.mu.RUnlock()

	ctx := a.baseContext()
	wr, err := scanner.ScanProjectFast(ctx, clean, 2, false, 12)
	if err != nil {
		return types.Project{}, err
	}
	gitInfo := gitops.InspectRepo(ctx, clean, cfg.GitHubUsername)

	var projReclaim int64
	for _, art := range wr.Artifacts {
		if art.SafeDefault {
			projReclaim += art.Bytes
		}
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.snapshot.Projects {
		if strings.EqualFold(a.snapshot.Projects[i].Path, clean) {
			oldBytes := a.snapshot.Projects[i].TotalBytes
			oldReclaim := a.snapshot.Projects[i].ReclaimableBytes
			a.snapshot.Projects[i].TotalBytes = wr.Bytes
			a.snapshot.Projects[i].TotalFiles = wr.Files
			a.snapshot.Projects[i].TotalDirs = wr.Dirs
			a.snapshot.Projects[i].LastModified = wr.LastModified
			a.snapshot.Projects[i].Artifacts = wr.Artifacts
			a.snapshot.Projects[i].ReclaimableBytes = projReclaim
			a.snapshot.Projects[i].Git = gitInfo
			a.snapshot.TotalBytes += wr.Bytes - oldBytes
			a.snapshot.ReclaimableBytes += projReclaim - oldReclaim
			_ = a.store.SaveCache(a.snapshot)
			return a.snapshot.Projects[i], nil
		}
	}
	return types.Project{}, fmt.Errorf("project not found in snapshot: %s", clean)
}

// GetProjectDiskTree returns an interactive subfolder tree up to maxDepth for WizTree-style inspection.
func (a *App) GetProjectDiskTree(dirPath string, maxDepth int) (*types.DirNode, error) {
	if maxDepth <= 0 {
		maxDepth = 5
	}
	wr, err := scanner.ScanProjectFast(a.baseContext(), filepath.Clean(dirPath), maxDepth, true, 16)
	if err != nil {
		return nil, err
	}
	return wr.Root, nil
}

// GetProjectArtifacts returns Smart Artifacts and Git Ignored/Untracked items for a project.
func (a *App) GetProjectArtifacts(projectPath string) (types.ProjectArtifacts, error) {
	return scanner.GetProjectArtifacts(a.baseContext(), filepath.Clean(projectPath))
}

// GetActivityReport aggregates recent git commit activity across all discovered git projects.
func (a *App) GetActivityReport(days int, onlyMine bool) (types.ActivityReport, error) {
	a.mu.RLock()
	projects := append([]types.Project(nil), a.snapshot.Projects...)
	ghUser := a.cfg.GitHubUsername
	a.mu.RUnlock()

	return gitops.BuildActivityReport(a.baseContext(), projects, days, onlyMine, ghUser), nil
}

// FetchAllRepos starts concurrent `git fetch --all --prune` across all projects with remotes.
func (a *App) FetchAllRepos() (int, error) {
	a.mu.Lock()
	if a.fetchCancel != nil {
		a.fetchCancel()
	}
	ctx, cancel := context.WithCancel(a.baseContext())
	a.fetchCancel = cancel

	var repoPaths []string
	for _, p := range a.snapshot.Projects {
		if p.Git.HasGit && p.Git.HasRemote {
			repoPaths = append(repoPaths, p.Path)
		}
	}
	ghUser := a.cfg.GitHubUsername
	a.mu.Unlock()

	if len(repoPaths) == 0 {
		cancel()
		return 0, nil
	}

	go func() {
		defer cancel()
		gitops.FetchAll(ctx, repoPaths, ghUser, 6, func(ev types.FetchProgressEvent) {
			if ev.Git != nil {
				a.updateProjectGit(ev.RepoPath, *ev.Git)
			}
			a.emit("fetch:progress", ev)
			if ev.Done {
				a.mu.RLock()
				snap := a.snapshot
				a.mu.RUnlock()
				_ = a.store.SaveCache(snap)
			}
		})
	}()
	return len(repoPaths), nil
}

// CancelFetch stops an in-progress mass fetch.
func (a *App) CancelFetch() {
	a.mu.Lock()
	if a.fetchCancel != nil {
		a.fetchCancel()
		a.fetchCancel = nil
	}
	a.mu.Unlock()
}

// FetchRepo runs `git fetch --all --prune` on a single repository and updates the snapshot.
func (a *App) FetchRepo(repoPath string) (types.GitInfo, error) {
	clean := filepath.Clean(repoPath)
	a.mu.RLock()
	ghUser := a.cfg.GitHubUsername
	a.mu.RUnlock()

	info, err := gitops.FetchSingle(a.baseContext(), clean, ghUser)
	a.updateProjectGit(clean, info)
	return info, err
}

// GetWorkingChanges lists modified, staged, and untracked files in a repo.
func (a *App) GetWorkingChanges(repoPath string) ([]types.WorkingChange, error) {
	return gitops.GetWorkingChanges(a.baseContext(), filepath.Clean(repoPath))
}

// QuickCommitAndPush stages, commits, and pushes changes for a repository.
func (a *App) QuickCommitAndPush(repoPath, message string, stageAll bool) (types.GitInfo, error) {
	clean := filepath.Clean(repoPath)
	a.mu.RLock()
	ghUser := a.cfg.GitHubUsername
	a.mu.RUnlock()
	info, err := gitops.QuickCommitAndPush(a.baseContext(), clean, message, stageAll, ghUser)
	a.updateProjectGit(clean, info)
	return info, err
}

// PushRepo pushes committed changes to remote.
func (a *App) PushRepo(repoPath string) (types.GitInfo, error) {
	clean := filepath.Clean(repoPath)
	a.mu.RLock()
	ghUser := a.cfg.GitHubUsername
	a.mu.RUnlock()
	info, err := gitops.PushOnly(a.baseContext(), clean, ghUser)
	a.updateProjectGit(clean, info)
	return info, err
}

// InitGit initializes a new git repository in projectPath.
func (a *App) InitGit(projectPath string) (types.GitInfo, error) {
	clean := filepath.Clean(projectPath)
	a.mu.RLock()
	ghUser := a.cfg.GitHubUsername
	a.mu.RUnlock()
	info, err := gitops.InitGitRepo(a.baseContext(), clean, ghUser)
	a.updateProjectGit(clean, info)
	return info, err
}

// PublishToGitHub creates a GitHub repository via `gh` CLI and pushes the project.
func (a *App) PublishToGitHub(projectPath, repoName string, isPrivate bool) (types.GitInfo, error) {
	clean := filepath.Clean(projectPath)
	a.mu.RLock()
	ghUser := a.cfg.GitHubUsername
	a.mu.RUnlock()
	info, err := gitops.PublishToGitHub(a.baseContext(), clean, repoName, isPrivate, ghUser)
	a.updateProjectGit(clean, info)
	return info, err
}

// CleanPaths deletes selected artifact/ignored paths inside projectPath via atomic rename + background parallel delete.
func (a *App) CleanPaths(projectPath string, paths []string, useRecycleBin bool) (int, error) {
	cleanProj := filepath.Clean(projectPath)
	normProj := config.NormalizePath(cleanProj)

	if len(paths) == 0 {
		return 0, errors.New("no paths selected")
	}

	started := 0
	for _, p := range paths {
		cleanTarget := filepath.Clean(p)
		normTarget := config.NormalizePath(cleanTarget)
		if normTarget == normProj || !strings.HasPrefix(normTarget, normProj+`\`) {
			return started, fmt.Errorf("refusing to clean path outside project %q: %s", cleanProj, p)
		}
		if _, err := a.deleter.DeleteFast(a.baseContext(), cleanTarget, filepath.Base(cleanProj)+" / "+filepath.Base(cleanTarget), useRecycleBin); err != nil {
			return started, err
		}
		started++
	}
	return started, nil
}

// DeleteProject deletes an entire project folder safely (never dev-dashboard itself).
func (a *App) DeleteProject(projectPath string, useRecycleBin bool) (string, error) {
	clean := filepath.Clean(projectPath)
	jobID, err := a.deleter.DeleteFast(a.baseContext(), clean, filepath.Base(clean), useRecycleBin)
	if err != nil {
		return "", err
	}

	a.mu.Lock()
	filtered := make([]types.Project, 0, len(a.snapshot.Projects))
	for _, p := range a.snapshot.Projects {
		if strings.EqualFold(p.Path, clean) {
			a.snapshot.TotalBytes -= p.TotalBytes
			a.snapshot.TotalFiles -= p.TotalFiles
			a.snapshot.TotalDirs -= p.TotalDirs
			a.snapshot.ReclaimableBytes -= p.ReclaimableBytes
			continue
		}
		filtered = append(filtered, p)
	}
	a.snapshot.Projects = filtered
	_ = a.store.SaveCache(a.snapshot)
	a.mu.Unlock()
	return jobID, nil
}

// OpenInTool launches a project in the chosen IDE, Unity version, Terminal, or Explorer.
func (a *App) OpenInTool(projectPath, toolID string) error {
	clean := filepath.Clean(projectPath)
	a.mu.RLock()
	ides := append([]types.DetectedIDE(nil), a.detectedIDEs...)
	var unityPath, unityVer string
	var stacks []string
	for _, p := range a.snapshot.Projects {
		if strings.EqualFold(p.Path, clean) {
			unityPath = p.UnityProjectPath
			unityVer = p.UnityVersion
			stacks = p.Stacks
			break
		}
	}
	a.mu.RUnlock()

	return launcher.LaunchProject(clean, unityPath, unityVer, stacks, toolID, ides)
}

// OpenFolder opens any folder path directly in Windows File Explorer.
func (a *App) OpenFolder(folderPath string) error {
	return launcher.LaunchProject(filepath.Clean(folderPath), "", "", nil, "explorer", a.detectedIDEs)
}

// OpenURL opens a web URL in the user's default browser.
func (a *App) OpenURL(rawURL string) error {
	return launcher.OpenURL(rawURL)
}

// UpdateConfig persists updated configuration and refreshes IDE paths & deleter roots.
func (a *App) UpdateConfig(cfg types.AppConfig) (types.AppConfig, error) {
	if len(cfg.RootDirs) == 0 {
		cfg.RootDirs = []string{`C:\dev`}
	}
	if strings.TrimSpace(cfg.GitHubUsername) == "" {
		cfg.GitHubUsername = "rubikon02"
	}
	if err := a.store.SaveConfig(cfg); err != nil {
		return a.cfg, err
	}
	a.mu.Lock()
	a.cfg = cfg
	a.detectedIDEs = launcher.DetectIDEs(cfg.CustomIDEPaths)
	a.mu.Unlock()
	a.deleter.UpdateRoots(cfg.RootDirs)
	return cfg, nil
}

// TogglePin pins or unpins a project.
func (a *App) TogglePin(projectPath string) (types.AppConfig, error) {
	return a.togglePathList(projectPath, func(c *types.AppConfig) *[]string { return &c.PinnedDirs }, func(p *types.Project, val bool) { p.IsPinned = val })
}

// ToggleHidden marks or unmarks a project as hidden/tool.
func (a *App) ToggleHidden(projectPath string) (types.AppConfig, error) {
	return a.togglePathList(projectPath, func(c *types.AppConfig) *[]string { return &c.HiddenDirs }, func(p *types.Project, val bool) { p.IsHidden = val })
}

// ToggleContainer marks or unmarks a folder as a multi-project container.
func (a *App) ToggleContainer(projectPath string) (types.AppConfig, error) {
	return a.togglePathList(projectPath, func(c *types.AppConfig) *[]string { return &c.ContainerDirs }, func(p *types.Project, val bool) { p.IsContainer = val })
}

// SaveProjectMeta saves a custom note and tags for a project.
func (a *App) SaveProjectMeta(projectPath, note string, tags []string) (types.AppConfig, error) {
	norm := config.NormalizePath(projectPath)
	a.mu.Lock()
	defer a.mu.Unlock()

	if strings.TrimSpace(note) == "" {
		delete(a.cfg.Notes, norm)
	} else {
		a.cfg.Notes[norm] = strings.TrimSpace(note)
	}
	cleanTags := make([]string, 0, len(tags))
	for _, t := range tags {
		if tt := strings.TrimSpace(t); tt != "" {
			cleanTags = append(cleanTags, tt)
		}
	}
	if len(cleanTags) == 0 {
		delete(a.cfg.Tags, norm)
	} else {
		a.cfg.Tags[norm] = cleanTags
	}
	for i := range a.snapshot.Projects {
		if config.NormalizePath(a.snapshot.Projects[i].Path) == norm {
			a.snapshot.Projects[i].Note = a.cfg.Notes[norm]
			a.snapshot.Projects[i].Tags = cleanTags
		}
	}
	err := a.store.SaveConfig(a.cfg)
	return a.cfg, err
}

// PickDirectoryDialog opens a native Windows folder selection dialog.
func (a *App) PickDirectoryDialog() (string, error) {
	if a.ctx == nil {
		return "", errors.New("app context not ready")
	}
	return wailsruntime.OpenDirectoryDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title: "Select workspace root folder",
	})
}

func (a *App) togglePathList(
	projectPath string,
	selector func(*types.AppConfig) *[]string,
	applyProject func(*types.Project, bool),
) (types.AppConfig, error) {
	norm := config.NormalizePath(projectPath)
	a.mu.Lock()
	defer a.mu.Unlock()

	listPtr := selector(&a.cfg)
	exists := false
	next := make([]string, 0, len(*listPtr))
	for _, item := range *listPtr {
		if config.NormalizePath(item) == norm {
			exists = true
			continue
		}
		next = append(next, item)
	}
	newVal := !exists
	if newVal {
		next = append(next, filepath.Clean(projectPath))
	}
	*listPtr = next

	for i := range a.snapshot.Projects {
		if config.NormalizePath(a.snapshot.Projects[i].Path) == norm {
			applyProject(&a.snapshot.Projects[i], newVal)
		}
	}
	err := a.store.SaveConfig(a.cfg)
	return a.cfg, err
}

func (a *App) updateProjectGit(repoPath string, info types.GitInfo) {
	norm := config.NormalizePath(repoPath)
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.snapshot.Projects {
		if config.NormalizePath(a.snapshot.Projects[i].Path) == norm {
			a.snapshot.Projects[i].Git = info
			break
		}
	}
}

func (a *App) baseContext() context.Context {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}

func (a *App) emit(event string, payload any) {
	if a.ctx != nil {
		wailsruntime.EventsEmit(a.ctx, event, payload)
	}
}

func toNormalizedSet(items []string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, it := range items {
		m[config.NormalizePath(it)] = true
	}
	return m
}
