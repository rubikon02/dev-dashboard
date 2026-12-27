package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"dev-dashboard/internal/aiusage"
	"dev-dashboard/internal/config"
	"dev-dashboard/internal/gitops"
	"dev-dashboard/internal/launcher"
	"dev-dashboard/internal/organizer"
	"dev-dashboard/internal/runner"
	"dev-dashboard/internal/scanner"
	"dev-dashboard/internal/tools"
	"dev-dashboard/internal/types"
	"dev-dashboard/internal/updater"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// App is the main Wails application facade bound to the React frontend.
type App struct {
	ctx           context.Context
	store         *config.Store
	selfPath      string
	deleter       *scanner.Deleter
	runnerMgr     *runner.Manager
	aiCollector   *aiusage.Collector
	mu            sync.RWMutex
	cfg           types.AppConfig
	snapshot      types.DashboardSnapshot
	detectedIDEs  []types.DetectedIDE
	commitsByDate map[string][]types.RecentCommitEntry
	fetchCancel   context.CancelFunc
	scanCancel    context.CancelFunc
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
		store:         store,
		selfPath:      selfPath,
		cfg:           cfg,
		aiCollector:   aiusage.NewCollector(),
		commitsByDate: map[string][]types.RecentCommitEntry{},
	}
	a.deleter = scanner.NewDeleter(cfg.RootDirs, selfPath, func(ev types.DeleteProgressEvent) {
		if ev.Done && ev.Error == "" && ev.BytesFreed > 0 {
			a.recordCleanupHistory(ev)
		}
		if a.ctx != nil {
			wailsruntime.EventsEmit(a.ctx, "delete:progress", ev)
		}
	})
	a.runnerMgr = runner.NewManager(func(info types.RunningProcessInfo) {
		if a.ctx != nil {
			wailsruntime.EventsEmit(a.ctx, "runner:update", info)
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
	if a.runnerMgr != nil {
		a.runnerMgr.StopAll()
	}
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
		meta := resolveProjectMeta(norm, gitInfo.NormalizedRemote, cfg)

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
			Category:           meta.Category,
			Semester:           meta.Semester,
			Subject:            meta.Subject,
			SidebarCleaned:     meta.SidebarCleaned,
			HasReadme:          hasReadmeFile(d.Path),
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
	dupSet := map[string]map[string]bool{}
	for i := range projects {
		nr := projects[i].Git.NormalizedRemote
		if nr == "" {
			continue
		}
		group := remoteGroups[nr]
		if len(group) > 1 {
			var others []string
			if dupSet[projects[i].Path] == nil {
				dupSet[projects[i].Path] = map[string]bool{}
			}
			for _, gp := range group {
				if !strings.EqualFold(gp, projects[i].Path) {
					others = append(others, gp)
					dupSet[projects[i].Path][strings.ToLower(gp)] = true
				}
			}
			projects[i].DuplicateRemotePaths = others
		}
	}

	// Mark related projects sharing a normalized name stem (e.g. thesis vs thesis final)
	stemGroups := map[string][]string{}
	for _, p := range projects {
		if p.IsHidden || p.SuggestedTool {
			continue
		}
		stem := normalizeProjectStem(p.Name)
		if len(stem) >= 4 {
			stemGroups[stem] = append(stemGroups[stem], p.Path)
		}
	}
	for i := range projects {
		stem := normalizeProjectStem(projects[i].Name)
		group := stemGroups[stem]
		if len(group) <= 1 {
			continue
		}
		var related []string
		for _, gp := range group {
			if strings.EqualFold(gp, projects[i].Path) {
				continue
			}
			if dupSet[projects[i].Path][strings.ToLower(gp)] {
				continue
			}
			related = append(related, gp)
		}
		projects[i].RelatedProjectPaths = related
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
			a.snapshot.Projects[i].HasReadme = hasReadmeFile(clean)
			meta := resolveProjectMeta(config.NormalizePath(clean), gitInfo.NormalizedRemote, a.cfg)
			a.snapshot.Projects[i].Category = meta.Category
			a.snapshot.Projects[i].Semester = meta.Semester
			a.snapshot.Projects[i].Subject = meta.Subject
			a.snapshot.Projects[i].SidebarCleaned = meta.SidebarCleaned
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
func (a *App) GetActivityReport(days int, onlyMine bool, includeCloud bool) (types.ActivityReport, error) {
	a.mu.RLock()
	projects := append([]types.Project(nil), a.snapshot.Projects...)
	ghUser := a.cfg.GitHubUsername
	a.mu.RUnlock()

	rep := gitops.BuildActivityReportWithOptions(a.baseContext(), projects, days, onlyMine, includeCloud, ghUser)
	a.mu.Lock()
	a.commitsByDate = rep.CommitsByDate
	a.mu.Unlock()
	return rep, nil
}

// GetActivityCommitsForDate returns all cached commits for a specific YYYY-MM-DD date from the latest report.
func (a *App) GetActivityCommitsForDate(date string) []types.RecentCommitEntry {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.commitsByDate == nil {
		return []types.RecentCommitEntry{}
	}
	list := a.commitsByDate[strings.TrimSpace(date)]
	if list == nil {
		return []types.RecentCommitEntry{}
	}
	out := make([]types.RecentCommitEntry, len(list))
	copy(out, list)
	return out
}

// GetAIUsageReport scans local Antigravity and Local AI logs for token consumption, active quota cycles, ROI, and advisor tips.
func (a *App) GetAIUsageReport(days int, sourceFilter string) (types.AIUsageReport, error) {
	a.mu.RLock()
	projects := append([]types.Project(nil), a.snapshot.Projects...)
	cfg := a.cfg
	collector := a.aiCollector
	a.mu.RUnlock()
	if collector == nil {
		collector = aiusage.NewCollector()
	}

	events, sourcesSummary, err := collector.Collect(a.baseContext(), aiusage.DefaultGeminiHome(), projects)
	if err != nil {
		return types.AIUsageReport{}, err
	}

	var reset5h, resetWeek time.Time
	if cfg.AIQuota5hResetISO != "" {
		reset5h, _ = time.Parse(time.RFC3339, cfg.AIQuota5hResetISO)
	}
	if cfg.AIQuotaWeeklyResetISO != "" {
		resetWeek, _ = time.Parse(time.RFC3339, cfg.AIQuotaWeeklyResetISO)
	}

	rep := aiusage.BuildReport(events, aiusage.ReportOptions{
		Days:               days,
		SourceFilter:       sourceFilter,
		PlanPreset:         cfg.AIPlanPreset,
		Budget5hUSD:        cfg.AIQuota5hBudgetUSD,
		BudgetWeeklyUSD:    cfg.AIQuotaWeeklyBudgetUSD,
		Quota5hResetAt:     reset5h,
		QuotaWeeklyResetAt: resetWeek,
		SubLabel:           cfg.AISubscriptionLabel,
		SubPrice:           cfg.AISubscriptionPrice,
		SubCurrency:        cfg.AISubscriptionCurrency,
		ExchangeRateToUSD:  cfg.AIExchangeRateToUSD,
		SourcesSummary:     sourcesSummary,
		Now:                time.Now(),
	})
	return rep, nil
}

// GetProjectAIUsage returns compact AI token statistics for a single local project.
func (a *App) GetProjectAIUsage(projectPath string) (types.ProjectAIUsageSummary, error) {
	a.mu.RLock()
	projects := append([]types.Project(nil), a.snapshot.Projects...)
	collector := a.aiCollector
	a.mu.RUnlock()
	if collector == nil {
		collector = aiusage.NewCollector()
	}

	events, _, err := collector.Collect(a.baseContext(), aiusage.DefaultGeminiHome(), projects)
	if err != nil {
		return types.ProjectAIUsageSummary{ProjectPath: projectPath}, err
	}
	return aiusage.BuildProjectSummary(events, filepath.Clean(projectPath)), nil
}

// UpdateAIQuotaBudgets saves the user's selected plan preset and 5h/weekly quota budgets.
func (a *App) UpdateAIQuotaBudgets(planPreset string, budget5h float64, budgetWeekly float64) (types.AppConfig, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch planPreset {
	case "pro":
		a.cfg.AIPlanPreset = "pro"
		if budget5h <= 0 {
			budget5h = 25.0
		}
		if budgetWeekly <= 0 {
			budgetWeekly = 160.0
		}
	case "ultra":
		a.cfg.AIPlanPreset = "ultra"
		if budget5h <= 0 {
			budget5h = 125.0
		}
		if budgetWeekly <= 0 {
			budgetWeekly = 800.0
		}
	default:
		a.cfg.AIPlanPreset = "custom"
	}
	if budget5h > 0 {
		a.cfg.AIQuota5hBudgetUSD = budget5h
	}
	if budgetWeekly > 0 {
		a.cfg.AIQuotaWeeklyBudgetUSD = budgetWeekly
	}
	err := a.store.SaveConfig(a.cfg)
	return a.cfg, err
}

// SyncAIQuotaLive syncs exact reset countdown and optionally calibrates budget from Antigravity's "% left" reading.
func (a *App) SyncAIQuotaLive(windowType string, percentLeft float64, resetHours int, resetMinutes int) (types.AppConfig, error) {
	if percentLeft < 0 || percentLeft > 100 {
		return a.cfg, errors.New("percent left must be between 0 and 100")
	}
	now := time.Now().UTC()
	dur := time.Duration(resetHours)*time.Hour + time.Duration(resetMinutes)*time.Minute
	var resetAt time.Time
	if dur > 0 {
		resetAt = now.Add(dur)
	}

	a.mu.RLock()
	projects := append([]types.Project(nil), a.snapshot.Projects...)
	collector := a.aiCollector
	a.mu.RUnlock()
	if collector == nil {
		collector = aiusage.NewCollector()
	}
	events, _, err := collector.Collect(a.baseContext(), aiusage.DefaultGeminiHome(), projects)
	if err != nil {
		return a.cfg, err
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	pctUsed := 100.0 - percentLeft

	if windowType == "5h" {
		if !resetAt.IsZero() {
			a.cfg.AIQuota5hResetISO = resetAt.Format(time.RFC3339)
			spend, _ := aiusage.ComputeWindowSpend(events, resetAt.Add(-5*time.Hour), now.Add(5*time.Minute))
			if pctUsed >= 1 && spend > 0.01 {
				a.cfg.AIQuota5hBudgetUSD = float64(int((spend/(pctUsed/100.0))*100+0.5)) / 100.0
				a.cfg.AIPlanPreset = "custom"
			}
		} else if pctUsed >= 1 {
			spend, _ := aiusage.ComputeWindowSpend(events, now.Add(-5*time.Hour), now.Add(5*time.Minute))
			if spend > 0.01 {
				a.cfg.AIQuota5hBudgetUSD = float64(int((spend/(pctUsed/100.0))*100+0.5)) / 100.0
				a.cfg.AIPlanPreset = "custom"
			}
		}
	} else {
		if !resetAt.IsZero() {
			a.cfg.AIQuotaWeeklyResetISO = resetAt.Format(time.RFC3339)
			spend, _ := aiusage.ComputeWindowSpend(events, resetAt.AddDate(0, 0, -7), now.Add(5*time.Minute))
			if pctUsed >= 1 && spend > 0.01 {
				a.cfg.AIQuotaWeeklyBudgetUSD = float64(int((spend/(pctUsed/100.0))*100+0.5)) / 100.0
				a.cfg.AIPlanPreset = "custom"
			}
		} else if pctUsed >= 1 {
			spend, _ := aiusage.ComputeWindowSpend(events, now.AddDate(0, 0, -7), now.Add(5*time.Minute))
			if spend > 0.01 {
				a.cfg.AIQuotaWeeklyBudgetUSD = float64(int((spend/(pctUsed/100.0))*100+0.5)) / 100.0
				a.cfg.AIPlanPreset = "custom"
			}
		}
	}
	err = a.store.SaveConfig(a.cfg)
	return a.cfg, err
}

// UpdateAISubscription updates the user's monthly AI subscription details for ROI tracking.
func (a *App) UpdateAISubscription(label string, monthlyPrice float64, currency string, exchangeRateToUSD float64) (types.AppConfig, error) {
	if monthlyPrice <= 0 {
		return a.cfg, errors.New("monthly price must be greater than 0")
	}
	if exchangeRateToUSD <= 0 {
		return a.cfg, errors.New("exchange rate must be greater than 0")
	}
	cur := strings.ToUpper(strings.TrimSpace(currency))
	if cur != "PLN" && cur != "USD" && cur != "EUR" {
		cur = "PLN"
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if strings.TrimSpace(label) != "" {
		a.cfg.AISubscriptionLabel = strings.TrimSpace(label)
	}
	a.cfg.AISubscriptionPrice = monthlyPrice
	a.cfg.AISubscriptionCurrency = cur
	a.cfg.AIExchangeRateToUSD = exchangeRateToUSD
	err := a.store.SaveConfig(a.cfg)
	return a.cfg, err
}

// CalibrateAIQuota calculates personal 5h or weekly budget from the user's current Antigravity % used reading.
func (a *App) CalibrateAIQuota(windowType string, currentUsedPercent float64) (types.AppConfig, error) {
	if currentUsedPercent < 1 || currentUsedPercent > 100 {
		return a.cfg, errors.New("enter a percentage between 1 and 100")
	}
	rep, err := a.GetAIUsageReport(30, "antigravity")
	if err != nil {
		return a.cfg, err
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	if windowType == "5h" {
		spend := rep.Current5h.EstCostUSD
		if spend <= 0 {
			return a.cfg, errors.New("no Antigravity usage recorded in the last 5 hours to calibrate from")
		}
		a.cfg.AIQuota5hBudgetUSD = float64(int((spend/(currentUsedPercent/100.0))*100+0.5)) / 100.0
		a.cfg.AIPlanPreset = "custom"
	} else {
		spend := rep.CurrentWeek.EstCostUSD
		if spend <= 0 {
			return a.cfg, errors.New("no Antigravity usage recorded in the last 7 days to calibrate from")
		}
		a.cfg.AIQuotaWeeklyBudgetUSD = float64(int((spend/(currentUsedPercent/100.0))*100+0.5)) / 100.0
		a.cfg.AIPlanPreset = "custom"
	}
	err = a.store.SaveConfig(a.cfg)
	return a.cfg, err
}

// ListGitHubRepos fetches the user's GitHub repositories and maps local clones & metadata.
func (a *App) ListGitHubRepos() ([]types.GitHubRepo, error) {
	a.mu.RLock()
	projects := append([]types.Project(nil), a.snapshot.Projects...)
	cfg := a.cfg
	a.mu.RUnlock()
	return gitops.ListGitHubRepos(a.baseContext(), cfg.GitHubUsername, projects, cfg)
}

// GetEnvironmentStatus probes installed git, gh CLI, and AI CLI tools.
// When GitHubUsername is empty, auto-populates it from the authenticated `gh` account.
func (a *App) GetEnvironmentStatus() types.EnvironmentStatus {
	a.mu.RLock()
	pref := a.cfg.PreferredAICLI
	customCmd := a.cfg.CustomAICLICommand
	a.mu.RUnlock()
	status := tools.DetectEnvironmentStatus(a.baseContext(), pref, customCmd)
	if status.GitHubUser != "" {
		a.mu.Lock()
		if strings.TrimSpace(a.cfg.GitHubUsername) == "" {
			a.cfg.GitHubUsername = status.GitHubUser
			_ = a.store.SaveConfig(a.cfg)
		}
		a.mu.Unlock()
	}
	return status
}

// GetDefaultReadmePrompt returns the built-in AI prompt template for generating README.md files.
func (a *App) GetDefaultReadmePrompt() string {
	return organizer.DefaultReadmePrompt
}

// GetAppVersion returns the running application version string.
func (a *App) GetAppVersion() string {
	return updater.CurrentVersion
}

// CheckForUpdates checks GitHub Releases for a newer version of Dev Dashboard.
func (a *App) CheckForUpdates() types.UpdateInfo {
	return updater.CheckForUpdates(a.baseContext())
}

// ApplyUpdate downloads and applies the update on Windows (quitting to finish swap),
// or opens the GitHub release page on macOS/Linux.
func (a *App) ApplyUpdate(info types.UpdateInfo) (bool, error) {
	shouldQuit, err := updater.ApplyUpdate(a.baseContext(), info)
	if err != nil {
		return false, err
	}
	if shouldQuit && a.ctx != nil {
		go func() {
			time.Sleep(350 * time.Millisecond)
			wailsruntime.Quit(a.ctx)
		}()
	}
	return shouldQuit, nil
}

// SaveProjectOrganization persists category, semester, subject, and sidebar status for a local project and/or GitHub repo.
func (a *App) SaveProjectOrganization(projectPath, remoteKey string, meta types.ProjectMetadata) (types.AppConfig, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.applyOrganizationLocked(projectPath, remoteKey, meta)
	err := a.store.SaveConfig(a.cfg)
	_ = a.store.SaveCache(a.snapshot)
	return a.cfg, err
}

// BulkSetProjectCategory assigns category (and optional semester/subject) to multiple local projects and/or GitHub repos.
func (a *App) BulkSetProjectCategory(projectPaths []string, remoteKeys []string, meta types.ProjectMetadata) (types.AppConfig, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, pp := range projectPaths {
		if strings.TrimSpace(pp) == "" {
			continue
		}
		norm := config.NormalizePath(pp)
		rk := ""
		for _, p := range a.snapshot.Projects {
			if config.NormalizePath(p.Path) == norm {
				rk = p.Git.NormalizedRemote
				break
			}
		}
		cur := a.cfg.ProjectMeta[norm]
		cur.Category = meta.Category
		if meta.Category == "studies" {
			if meta.Semester > 0 {
				cur.Semester = meta.Semester
			}
			if strings.TrimSpace(meta.Subject) != "" {
				cur.Subject = strings.TrimSpace(meta.Subject)
			}
		} else {
			cur.Semester = 0
			cur.Subject = ""
		}
		a.applyOrganizationLocked(pp, rk, cur)
	}
	for _, rk := range remoteKeys {
		nk := config.NormalizeRemoteKey(rk)
		if nk == "" {
			continue
		}
		cur := a.cfg.RepoMeta[nk]
		cur.Category = meta.Category
		if meta.Category == "studies" {
			if meta.Semester > 0 {
				cur.Semester = meta.Semester
			}
			if strings.TrimSpace(meta.Subject) != "" {
				cur.Subject = strings.TrimSpace(meta.Subject)
			}
		} else {
			cur.Semester = 0
			cur.Subject = ""
		}
		a.applyOrganizationLocked("", nk, cur)
	}
	err := a.store.SaveConfig(a.cfg)
	_ = a.store.SaveCache(a.snapshot)
	return a.cfg, err
}

// GetOrganizationSuggestions returns auto-detected category/course/description/topic suggestions.
func (a *App) GetOrganizationSuggestions(includeCloud bool) ([]types.ProjectSuggestion, error) {
	a.mu.RLock()
	projects := append([]types.Project(nil), a.snapshot.Projects...)
	cfg := a.cfg
	a.mu.RUnlock()

	var cloud []types.GitHubRepo
	if includeCloud {
		if list, err := gitops.ListGitHubRepos(a.baseContext(), cfg.GitHubUsername, projects, cfg); err == nil {
			cloud = list
		}
	}
	return organizer.SuggestForProjects(projects, cloud, cfg), nil
}

// ApplyOrganizationSuggestions saves suggested metadata locally and optionally pushes missing description/topics to GitHub.
func (a *App) ApplyOrganizationSuggestions(suggestions []types.ProjectSuggestion, syncToGitHub bool) (types.BulkActionResult, error) {
	res := types.BulkActionResult{Errors: []string{}}
	var ghUpdates []types.GitHubRepoUpdate

	a.mu.Lock()
	for _, s := range suggestions {
		meta := types.ProjectMetadata{
			Category: s.SuggestedCategory,
			Semester: s.SuggestedSemester,
			Subject:  s.SuggestedSubject,
		}
		a.applyOrganizationLocked(s.LocalPath, s.GitHubFullName, meta)
		res.Succeeded++

		if syncToGitHub && strings.TrimSpace(s.GitHubFullName) != "" && (strings.TrimSpace(s.SuggestedDescription) != "" || len(s.SuggestedTopics) > 0) {
			upd := types.GitHubRepoUpdate{
				FullName: s.GitHubFullName,
			}
			if d := strings.TrimSpace(s.SuggestedDescription); d != "" {
				upd.Description = &d
			}
			if len(s.SuggestedTopics) > 0 {
				upd.Topics = s.SuggestedTopics
				upd.UpdateTopics = true
			}
			ghUpdates = append(ghUpdates, upd)
		}
	}
	err := a.store.SaveConfig(a.cfg)
	_ = a.store.SaveCache(a.snapshot)
	a.mu.Unlock()
	if err != nil {
		return res, err
	}

	if len(ghUpdates) > 0 {
		ghRes := a.BulkUpdateGitHubRepos(ghUpdates)
		res.Failed += ghRes.Failed
		res.Errors = append(res.Errors, ghRes.Errors...)
	}
	return res, nil
}

// UpdateGitHubRepo updates metadata (description, homepage, topics, tabs, visibility, archive) for a GitHub repository.
func (a *App) UpdateGitHubRepo(req types.GitHubRepoUpdate) error {
	return gitops.UpdateGitHubRepo(a.baseContext(), req)
}

// BulkUpdateGitHubRepos applies metadata updates concurrently with bounded workers.
func (a *App) BulkUpdateGitHubRepos(reqs []types.GitHubRepoUpdate) types.BulkActionResult {
	res := types.BulkActionResult{Errors: []string{}}
	if len(reqs) == 0 {
		return res
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	ctx := a.baseContext()
	for _, req := range reqs {
		r := req
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() {
				<-sem
				wg.Done()
			}()
			err := gitops.UpdateGitHubRepo(ctx, r)
			mu.Lock()
			if err != nil {
				res.Failed++
				res.Errors = append(res.Errors, fmt.Sprintf("%s: %s", r.FullName, err.Error()))
			} else {
				res.Succeeded++
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	return res
}

// GenerateProjectReadme builds a README.md draft using deterministic template or configured AI CLI.
func (a *App) GenerateProjectReadme(req types.ReadmeGenerateRequest) (types.ReadmeGenerateResult, error) {
	a.mu.RLock()
	cfg := a.cfg
	a.mu.RUnlock()

	ctx := a.baseContext()
	var rctx organizer.ProjectReadmeContext
	workDir := ""

	if strings.TrimSpace(req.ProjectPath) != "" {
		clean := filepath.Clean(req.ProjectPath)
		workDir = clean
		rctx = organizer.CollectLocalContext(ctx, clean, req, cfg)
	} else if strings.TrimSpace(req.GitHubFullName) != "" {
		paths, existing, err := gitops.GetGitHubRepoTreeAndReadme(ctx, req.GitHubFullName)
		if err != nil {
			return types.ReadmeGenerateResult{}, err
		}
		rctx = organizer.BuildCloudContext(req.GitHubFullName, paths, existing, req, cfg)
	} else {
		return types.ReadmeGenerateResult{}, errors.New("either projectPath or githubFullName is required")
	}

	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "ai" {
		customPrompt := strings.TrimSpace(req.CustomPrompt)
		if customPrompt == "" {
			customPrompt = strings.TrimSpace(cfg.ReadmePromptTemplate)
		}
		fullPrompt := organizer.BuildFullAIPrompt(rctx, customPrompt)
		prefAI := strings.TrimSpace(req.AICLI)
		if prefAI == "" {
			prefAI = cfg.PreferredAICLI
		}
		out, usedTool, err := tools.RunAICLI(ctx, prefAI, cfg.CustomAICLICommand, workDir, fullPrompt)
		if err != nil {
			return types.ReadmeGenerateResult{
				Content:    organizer.BuildTemplateReadme(rctx),
				Existing:   rctx.ExistingReadme,
				UsedMode:   "template",
				UsedTool:   usedTool,
				PromptUsed: fullPrompt,
				Warning:    err.Error() + " — fell back to template draft.",
			}, nil
		}
		return types.ReadmeGenerateResult{
			Content:    out,
			Existing:   rctx.ExistingReadme,
			UsedMode:   "ai",
			UsedTool:   usedTool,
			PromptUsed: fullPrompt,
		}, nil
	}

	return types.ReadmeGenerateResult{
		Content:  organizer.BuildTemplateReadme(rctx),
		Existing: rctx.ExistingReadme,
		UsedMode: "template",
	}, nil
}

// SaveLocalReadme writes README.md to a local project and optionally commits and pushes it.
func (a *App) SaveLocalReadme(projectPath, content string, commitAndPush bool, commitMessage string) (types.GitInfo, error) {
	clean := filepath.Clean(projectPath)
	if err := os.WriteFile(filepath.Join(clean, "README.md"), []byte(content), 0o644); err != nil {
		return types.GitInfo{}, err
	}

	a.mu.Lock()
	ghUser := a.cfg.GitHubUsername
	norm := config.NormalizePath(clean)
	for i := range a.snapshot.Projects {
		if config.NormalizePath(a.snapshot.Projects[i].Path) == norm {
			a.snapshot.Projects[i].HasReadme = true
			break
		}
	}
	_ = a.store.SaveCache(a.snapshot)
	a.mu.Unlock()

	if commitAndPush {
		msg := strings.TrimSpace(commitMessage)
		if msg == "" {
			msg = "docs: add README.md"
		}
		info, err := gitops.QuickCommitAndPush(a.baseContext(), clean, msg, true, ghUser)
		a.updateProjectGit(clean, info)
		return info, err
	}
	info := gitops.InspectRepo(a.baseContext(), clean, ghUser)
	a.updateProjectGit(clean, info)
	return info, nil
}

// SaveGitHubReadme creates or updates README.md directly on GitHub for a repository.
func (a *App) SaveGitHubReadme(fullName, content, commitMessage string) error {
	return gitops.UpsertGitHubReadme(a.baseContext(), fullName, content, commitMessage)
}

// PublishProjectWithOptions saves organization metadata, optionally generates .gitignore/README,
// publishes the local project to GitHub, and applies repo settings/topics.
func (a *App) PublishProjectWithOptions(opts types.PublishRepoOptions) (types.GitInfo, error) {
	clean := filepath.Clean(opts.ProjectPath)
	opts.ProjectPath = clean

	a.mu.RLock()
	ghUser := a.cfg.GitHubUsername
	var stacks []string
	norm := config.NormalizePath(clean)
	for _, p := range a.snapshot.Projects {
		if config.NormalizePath(p.Path) == norm {
			stacks = p.Stacks
			break
		}
	}
	a.mu.RUnlock()

	giContent := ""
	if opts.GenerateGitignore {
		giContent = organizer.BuildSmartGitignore(stacks)
	}

	info, err := gitops.PublishToGitHubWithOptions(a.baseContext(), opts, giContent, ghUser)
	a.updateProjectGit(clean, info)
	if err == nil {
		a.mu.Lock()
		if opts.Category != "" || opts.Semester > 0 || opts.Subject != "" {
			a.applyOrganizationLocked(clean, info.NormalizedRemote, types.ProjectMetadata{
				Category: opts.Category,
				Semester: opts.Semester,
				Subject:  opts.Subject,
			})
		}
		if strings.TrimSpace(opts.ReadmeContent) != "" {
			for i := range a.snapshot.Projects {
				if config.NormalizePath(a.snapshot.Projects[i].Path) == norm {
					a.snapshot.Projects[i].HasReadme = true
					break
				}
			}
		}
		_ = a.store.SaveConfig(a.cfg)
		_ = a.store.SaveCache(a.snapshot)
		a.mu.Unlock()
	}
	return info, err
}

// CloneRepo clones a remote repository into one of the configured workspace root folders.
func (a *App) CloneRepo(remoteURL, targetRootDir, folderName string) (string, error) {
	a.mu.RLock()
	roots := append([]string(nil), a.cfg.RootDirs...)
	a.mu.RUnlock()
	if strings.TrimSpace(targetRootDir) == "" && len(roots) > 0 {
		targetRootDir = roots[0]
	}
	return gitops.CloneRepo(a.baseContext(), remoteURL, targetRootDir, folderName, roots)
}

// RemoveArchivedProject removes an entry from ArchivedProjects in config.
func (a *App) RemoveArchivedProject(remoteURL string) (types.AppConfig, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	next := make([]types.ArchivedProject, 0, len(a.cfg.ArchivedProjects))
	for _, ap := range a.cfg.ArchivedProjects {
		if strings.EqualFold(ap.RemoteURL, remoteURL) {
			continue
		}
		next = append(next, ap)
	}
	a.cfg.ArchivedProjects = next
	err := a.store.SaveConfig(a.cfg)
	return a.cfg, err
}

// ListStashes returns parsed git stashes for a repo.
func (a *App) ListStashes(repoPath string) ([]types.StashEntry, error) {
	return gitops.ListStashes(a.baseContext(), filepath.Clean(repoPath))
}

// GetStashDiff returns the patch diff for a stash ref.
func (a *App) GetStashDiff(repoPath, ref string) (string, error) {
	return gitops.GetStashDiff(a.baseContext(), filepath.Clean(repoPath), ref)
}

// ApplyStash applies or pops a stash entry and updates snapshot GitInfo.
func (a *App) ApplyStash(repoPath, ref string, pop bool) (types.GitInfo, error) {
	clean := filepath.Clean(repoPath)
	a.mu.RLock()
	ghUser := a.cfg.GitHubUsername
	a.mu.RUnlock()
	info, err := gitops.ApplyStash(a.baseContext(), clean, ref, pop, ghUser)
	a.updateProjectGit(clean, info)
	return info, err
}

// DropStash removes a stash entry and updates snapshot GitInfo.
func (a *App) DropStash(repoPath, ref string) (types.GitInfo, error) {
	clean := filepath.Clean(repoPath)
	a.mu.RLock()
	ghUser := a.cfg.GitHubUsername
	a.mu.RUnlock()
	info, err := gitops.DropStash(a.baseContext(), clean, ref, ghUser)
	a.updateProjectGit(clean, info)
	return info, err
}

// ListMergedBranches returns local branches already merged into HEAD.
func (a *App) ListMergedBranches(repoPath string) ([]string, error) {
	return gitops.ListMergedBranches(a.baseContext(), filepath.Clean(repoPath))
}

// DeleteLocalBranch safely deletes a merged local branch (`git branch -d`).
func (a *App) DeleteLocalBranch(repoPath, branch string) (types.GitInfo, error) {
	clean := filepath.Clean(repoPath)
	a.mu.RLock()
	ghUser := a.cfg.GitHubUsername
	a.mu.RUnlock()
	info, err := gitops.DeleteLocalBranch(a.baseContext(), clean, branch, ghUser)
	a.updateProjectGit(clean, info)
	return info, err
}

// PullSafe performs a conflict-free `git pull --ff-only` and refreshes GitInfo.
func (a *App) PullSafe(repoPath string) (types.GitInfo, error) {
	clean := filepath.Clean(repoPath)
	a.mu.RLock()
	ghUser := a.cfg.GitHubUsername
	a.mu.RUnlock()
	info, err := gitops.PullSafe(a.baseContext(), clean, ghUser)
	a.updateProjectGit(clean, info)
	return info, err
}

// GetWorkingDiff returns the diff or untracked preview for a changed file in repoPath.
func (a *App) GetWorkingDiff(repoPath, relPath string) (string, error) {
	return gitops.GetWorkingDiff(a.baseContext(), filepath.Clean(repoPath), relPath)
}

// ScanLargeFiles returns the largest files (>= minMB) across workspace roots.
func (a *App) ScanLargeFiles(minMB int, limit int) []types.LargeFileEntry {
	if minMB <= 0 {
		minMB = 50
	}
	a.mu.RLock()
	roots := append([]string(nil), a.cfg.RootDirs...)
	projects := append([]types.Project(nil), a.snapshot.Projects...)
	a.mu.RUnlock()
	return scanner.ScanLargeFiles(a.baseContext(), roots, projects, int64(minMB)*1024*1024, limit)
}

// InspectEnvFiles parses .env* files in projectPath and compares against .env.example.
func (a *App) InspectEnvFiles(projectPath string) ([]types.EnvFileSummary, error) {
	return scanner.InspectEnvFiles(filepath.Clean(projectPath))
}

// ExportEnvBackup exports all .env* files from projectPath into destDir.
func (a *App) ExportEnvBackup(projectPath, destDir string) (string, error) {
	outDir, count, err := scanner.ExportEnvBackup(filepath.Clean(projectPath), destDir)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Exported %d file(s) to %s", count, outDir), nil
}

// InspectProjectHealth checks dependencies, Python venv, and Unity Editor status.
func (a *App) InspectProjectHealth(projectPath string) types.ProjectHealth {
	clean := filepath.Clean(projectPath)
	a.mu.RLock()
	ides := append([]types.DetectedIDE(nil), a.detectedIDEs...)
	unityVer := ""
	for _, p := range a.snapshot.Projects {
		if strings.EqualFold(p.Path, clean) {
			unityVer = p.UnityVersion
			break
		}
	}
	a.mu.RUnlock()
	return scanner.InspectProjectHealth(clean, unityVer, ides)
}

// DetectProjectScripts returns runnable dev/build/test scripts for a project.
func (a *App) DetectProjectScripts(projectPath string) []types.RunnableScript {
	return runner.DetectScripts(filepath.Clean(projectPath))
}

// StartProjectScript starts a detected script for a project.
func (a *App) StartProjectScript(projectPath, scriptID string) (types.RunningProcessInfo, error) {
	return a.runnerMgr.StartScript(filepath.Clean(projectPath), scriptID)
}

// StopProjectScript kills the managed running process tree for projectPath.
func (a *App) StopProjectScript(projectPath string) error {
	return a.runnerMgr.StopProject(filepath.Clean(projectPath))
}

// ListRunningScripts returns all managed processes started by Dev Dashboard.
func (a *App) ListRunningScripts() []types.RunningProcessInfo {
	return a.runnerMgr.ListRunning()
}

// ListActiveDevPorts returns active listening TCP dev ports on localhost.
func (a *App) ListActiveDevPorts() ([]types.ListeningPort, error) {
	a.mu.RLock()
	projects := append([]types.Project(nil), a.snapshot.Projects...)
	roots := append([]string(nil), a.cfg.RootDirs...)
	a.mu.RUnlock()
	return runner.ListActiveDevPorts(a.baseContext(), projects, roots)
}

// KillDevPID terminates a listening dev process tree by PID.
func (a *App) KillDevPID(pid int) error {
	return runner.KillPID(pid)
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
			if p.Git.HasRemote && p.Git.RemoteURL != "" {
				a.recordArchivedProjectLocked(p)
			}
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
		cfg.RootDirs = []string{config.DefaultRootDir()}
	}
	cfg.GitHubUsername = strings.TrimSpace(cfg.GitHubUsername)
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

func (a *App) recordCleanupHistory(ev types.DeleteProgressEvent) {
	a.mu.Lock()
	defer a.mu.Unlock()
	projName := ev.Label
	if idx := strings.Index(ev.Label, " / "); idx > 0 {
		projName = ev.Label[:idx]
	}
	rec := types.CleanupRecord{
		Timestamp:    time.Now().Format(time.RFC3339),
		ProjectName:  projName,
		Label:        ev.Label,
		BytesFreed:   ev.BytesFreed,
		FilesDeleted: ev.FilesDeleted,
	}
	a.cfg.CleanupHistory = append([]types.CleanupRecord{rec}, a.cfg.CleanupHistory...)
	if len(a.cfg.CleanupHistory) > 200 {
		a.cfg.CleanupHistory = a.cfg.CleanupHistory[:200]
	}
	_ = a.store.SaveConfig(a.cfg)
}

func (a *App) recordArchivedProjectLocked(p types.Project) {
	next := make([]types.ArchivedProject, 0, len(a.cfg.ArchivedProjects)+1)
	next = append(next, types.ArchivedProject{
		Name:          p.Name,
		RemoteURL:     p.Git.RemoteURL,
		WebURL:        p.Git.WebURL,
		DeletedAt:     time.Now().Format(time.RFC3339),
		LastSizeBytes: p.TotalBytes,
	})
	for _, existing := range a.cfg.ArchivedProjects {
		if !strings.EqualFold(existing.RemoteURL, p.Git.RemoteURL) {
			next = append(next, existing)
		}
	}
	if len(next) > 100 {
		next = next[:100]
	}
	a.cfg.ArchivedProjects = next
	_ = a.store.SaveConfig(a.cfg)
}

func normalizeProjectStem(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	for _, suffix := range []string{".old", "-old", "_old", " final", "-final", "_final", "-reboot", "_reboot", "-main", "_main", "-client", "-server"} {
		s = strings.TrimSuffix(s, suffix)
	}
	s = strings.NewReplacer("-", "", "_", "", " ", "", ".", "").Replace(s)
	return s
}

func (a *App) applyOrganizationLocked(projectPath, remoteKey string, meta types.ProjectMetadata) {
	if a.cfg.ProjectMeta == nil {
		a.cfg.ProjectMeta = map[string]types.ProjectMetadata{}
	}
	if a.cfg.RepoMeta == nil {
		a.cfg.RepoMeta = map[string]types.ProjectMetadata{}
	}
	meta.Category = strings.TrimSpace(meta.Category)
	meta.Subject = strings.TrimSpace(meta.Subject)
	if meta.Category != "studies" {
		meta.Semester = 0
		meta.Subject = ""
	}
	isEmpty := meta.Category == "" && meta.Semester == 0 && meta.Subject == "" && !meta.SidebarCleaned

	normPath := ""
	if strings.TrimSpace(projectPath) != "" {
		normPath = config.NormalizePath(projectPath)
		if isEmpty {
			delete(a.cfg.ProjectMeta, normPath)
		} else {
			a.cfg.ProjectMeta[normPath] = meta
		}
	}
	normRemote := config.NormalizeRemoteKey(remoteKey)
	if normRemote != "" {
		if isEmpty {
			delete(a.cfg.RepoMeta, normRemote)
		} else {
			a.cfg.RepoMeta[normRemote] = meta
		}
	}

	for i := range a.snapshot.Projects {
		matchPath := normPath != "" && config.NormalizePath(a.snapshot.Projects[i].Path) == normPath
		matchRemote := normRemote != "" && config.NormalizeRemoteKey(a.snapshot.Projects[i].Git.NormalizedRemote) == normRemote
		if matchPath || matchRemote {
			a.snapshot.Projects[i].Category = meta.Category
			a.snapshot.Projects[i].Semester = meta.Semester
			a.snapshot.Projects[i].Subject = meta.Subject
			a.snapshot.Projects[i].SidebarCleaned = meta.SidebarCleaned
		}
	}
}

func resolveProjectMeta(normPath, normalizedRemote string, cfg types.AppConfig) types.ProjectMetadata {
	if pm, ok := cfg.ProjectMeta[normPath]; ok && (pm.Category != "" || pm.Semester > 0 || pm.Subject != "" || pm.SidebarCleaned) {
		return pm
	}
	if rk := config.NormalizeRemoteKey(normalizedRemote); rk != "" {
		if rm, ok := cfg.RepoMeta[rk]; ok {
			return rm
		}
	}
	return types.ProjectMetadata{}
}

func hasReadmeFile(dir string) bool {
	for _, name := range []string{"README.md", "readme.md", "README.MD", "Readme.md"} {
		if info, err := os.Stat(filepath.Join(dir, name)); err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

func toNormalizedSet(items []string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, it := range items {
		m[config.NormalizePath(it)] = true
	}
	return m
}
