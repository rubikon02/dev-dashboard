package types

import "time"

// CategoryDef defines a user-configurable project category badge.
type CategoryDef struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Color string `json:"color"` // "sky" | "emerald" | "violet" | "amber" | "rose" | "neutral"
	Icon  string `json:"icon"`  // "graduation-cap" | "rocket" | "trophy" | "users" | "book-open" | "wrench" | "tag"
}

// ProjectMetadata stores organization fields for a local project or GitHub repo.
type ProjectMetadata struct {
	Category       string `json:"category,omitempty"`
	Semester       int    `json:"semester,omitempty"`
	Subject        string `json:"subject,omitempty"`
	SidebarCleaned bool   `json:"sidebarCleaned,omitempty"`
}

// AppConfig stores persistent user preferences and workspace metadata.
type AppConfig struct {
	RootDirs               []string                   `json:"rootDirs"`
	GitHubUsername         string                     `json:"githubUsername"`
	ContainerDirs          []string                   `json:"containerDirs"`
	HiddenDirs             []string                   `json:"hiddenDirs"`
	PinnedDirs             []string                   `json:"pinnedDirs"`
	Notes                  map[string]string          `json:"notes"`
	Tags                   map[string][]string        `json:"tags"`
	CustomIDEPaths         map[string]string          `json:"customIdePaths"`
	Theme                  string                     `json:"theme"` // "dark" | "light"
	AutoScanOnStartup      bool                       `json:"autoScanOnStartup"`
	Density                string                     `json:"density"` // "comfortable" | "compact"
	SortBy                 string                     `json:"sortBy"`
	SortDesc               bool                       `json:"sortDesc"`
	ArchivedProjects       []ArchivedProject          `json:"archivedProjects"`
	CleanupHistory         []CleanupRecord            `json:"cleanupHistory"`
	AIPlanPreset           string                     `json:"aiPlanPreset"` // "pro" | "ultra" | "custom"
	AIQuota5hBudgetUSD     float64                    `json:"aiQuota5hBudgetUsd"`
	AIQuotaWeeklyBudgetUSD float64                    `json:"aiQuotaWeeklyBudgetUsd"`
	AISubscriptionLabel    string                     `json:"aiSubscriptionLabel"`
	AISubscriptionPrice    float64                    `json:"aiSubscriptionPrice"`
	AISubscriptionCurrency string                     `json:"aiSubscriptionCurrency"` // "PLN" | "USD" | "EUR"
	AIExchangeRateToUSD    float64                    `json:"aiExchangeRateToUsd"`
	AIQuota5hResetISO      string                     `json:"aiQuota5hResetIso,omitempty"`
	AIQuotaWeeklyResetISO  string                     `json:"aiQuotaWeeklyResetIso,omitempty"`
	Categories             []CategoryDef              `json:"categories"`
	ProjectMeta            map[string]ProjectMetadata `json:"projectMeta"`
	RepoMeta               map[string]ProjectMetadata `json:"repoMeta"`
	UniversityLabel        string                     `json:"universityLabel"`
	UniversityTag          string                     `json:"universityTag"`
	PreferredAICLI         string                     `json:"preferredAiCli"` // "auto" | "gemini" | "claude" | "codex" | "custom"
	CustomAICLICommand     string                     `json:"customAiCliCommand"`
	ReadmePromptTemplate   string                     `json:"readmePromptTemplate"`
}

// ArchivedProject records a local project with a remote that was deleted to free disk space.
type ArchivedProject struct {
	Name          string `json:"name"`
	RemoteURL     string `json:"remoteUrl"`
	WebURL        string `json:"webUrl"`
	DeletedAt     string `json:"deletedAt"`
	LastSizeBytes int64  `json:"lastSizeBytes"`
}

// CleanupRecord tracks freed bytes from artifact or project deletions over time.
type CleanupRecord struct {
	Timestamp    string `json:"timestamp"`
	ProjectName  string `json:"projectName"`
	Label        string `json:"label"`
	BytesFreed   int64  `json:"bytesFreed"`
	FilesDeleted int64  `json:"filesDeleted"`
}

// DirNode represents a directory or synthetic "Other files" entry in a disk usage tree.
type DirNode struct {
	Name       string     `json:"name"`
	Path       string     `json:"path"`
	Bytes      int64      `json:"bytes"`
	Files      int64      `json:"files"`
	Dirs       int64      `json:"dirs"`
	IsArtifact bool       `json:"isArtifact,omitempty"`
	ArtifactKind string   `json:"artifactKind,omitempty"`
	IsSynthetic bool      `json:"isSynthetic,omitempty"`
	Children   []*DirNode `json:"children,omitempty"`
}

// LooseFile represents a direct file in a root directory (e.g. C:\dev\s7.zip).
type LooseFile struct {
	Name      string    `json:"name"`
	Path      string    `json:"path"`
	Bytes     int64     `json:"bytes"`
	ModTime   time.Time `json:"modTime"`
}

// ArtifactEntry describes a regenerable heavy folder or file inside a project.
type ArtifactEntry struct {
	Name        string    `json:"name"`
	Path        string    `json:"path"`
	RelPath     string    `json:"relPath"`
	Kind        string    `json:"kind"` // node, unity, python, dotnet, rust, java, flutter, build, gitignored
	Bytes       int64     `json:"bytes"`
	Files       int64     `json:"files"`
	ModTime     time.Time `json:"modTime"`
	SafeDefault bool      `json:"safeDefault"`
	IsSensitive bool      `json:"isSensitive"`
	Note        string    `json:"note,omitempty"`
}

// ProjectArtifacts bundles Smart Artifacts and Git Ignored/Untracked breakdown for a project.
type ProjectArtifacts struct {
	ProjectPath    string          `json:"projectPath"`
	SmartArtifacts []ArtifactEntry `json:"smartArtifacts"`
	GitIgnored     []ArtifactEntry `json:"gitIgnored"`
	TotalSmartBytes int64          `json:"totalSmartBytes"`
}

// BranchInfo summarizes a local or remote git branch.
type BranchInfo struct {
	Name           string `json:"name"`
	IsCurrent      bool   `json:"isCurrent"`
	IsRemote       bool   `json:"isRemote"`
	Upstream       string `json:"upstream,omitempty"`
	Ahead          int    `json:"ahead"`
	Behind         int    `json:"behind"`
	LastCommitHash string `json:"lastCommitHash"`
	LastCommitDate string `json:"lastCommitDate"`
	LastCommitMsg  string `json:"lastCommitMsg"`
	LastAuthor     string `json:"lastAuthor"`
}

// WorkingChange represents a single modified, staged, or untracked file in a git repo.
type WorkingChange struct {
	Code    string `json:"code"` // M, A, D, R, ??, etc.
	Path    string `json:"path"`
	Staged  bool   `json:"staged"`
}

// BackupStatus classifies how safely a project is backed up on a remote.
type BackupStatus string

const (
	BackupNoGit     BackupStatus = "no_git"
	BackupLocalOnly BackupStatus = "local_only"
	BackupBackedUp  BackupStatus = "backed_up"
	BackupNeedsPush BackupStatus = "needs_push"
)

// ActivityState summarizes local vs remote commit freshness.
type ActivityState string

const (
	ActivityNone        ActivityState = "none"
	ActivityLocalActive ActivityState = "local_active"
	ActivityAhead       ActivityState = "ahead"
	ActivityBehind      ActivityState = "behind"
	ActivityDiverged    ActivityState = "diverged"
	ActivityRemoteNewer ActivityState = "remote_newer"
)

// GitInfo contains full repository status, remote ownership, backup audit, and Activity Pulse.
type GitInfo struct {
	HasGit              bool          `json:"hasGit"`
	HasRemote           bool          `json:"hasRemote"`
	RemoteName          string        `json:"remoteName"`
	RemoteURL           string        `json:"remoteUrl"`
	NormalizedRemote    string        `json:"normalizedRemote"`
	WebURL              string        `json:"webUrl"`
	Host                string        `json:"host"` // github, overleaf, gitlab, other
	Owner               string        `json:"owner"`
	RepoName            string        `json:"repoName"`
	IsOwnedByUser       bool          `json:"isOwnedByUser"`
	CurrentBranch       string        `json:"currentBranch"`
	Upstream            string        `json:"upstream"`
	IsDetachedHead      bool          `json:"isDetachedHead"`
	DetachedOnRemote    bool          `json:"detachedOnRemote"`
	ModifiedCount       int           `json:"modifiedCount"`
	StagedCount         int           `json:"stagedCount"`
	UntrackedCount      int           `json:"untrackedCount"`
	StashCount          int           `json:"stashCount"`
	AheadCount          int           `json:"aheadCount"`
	BehindCount         int           `json:"behindCount"`
	TotalUnpushedCommits int          `json:"totalUnpushedCommits"`
	BackupStatus        BackupStatus  `json:"backupStatus"`
	BackupIssues        []string      `json:"backupIssues"`
	LocalLastHash       string        `json:"localLastHash"`
	LocalLastDate       string        `json:"localLastDate"`
	LocalLastAuthor     string        `json:"localLastAuthor"`
	LocalLastMsg        string        `json:"localLastMsg"`
	RemoteLatestBranch  string        `json:"remoteLatestBranch"`
	RemoteLatestHash    string        `json:"remoteLatestHash"`
	RemoteLatestDate    string        `json:"remoteLatestDate"`
	RemoteLatestAuthor  string        `json:"remoteLatestAuthor"`
	RemoteLatestMsg     string        `json:"remoteLatestMsg"`
	ActivityState       ActivityState `json:"activityState"`
	Branches            []BranchInfo  `json:"branches"`
	SensitiveIgnored    []string      `json:"sensitiveIgnored"`
	LastFetchedAt       string        `json:"lastFetchedAt,omitempty"`
	InspectError        string        `json:"inspectError,omitempty"`
}

// Project represents a discovered project or folder in a configured workspace root.
type Project struct {
	ID                   string          `json:"id"`
	Name                 string          `json:"name"`
	Path                 string          `json:"path"`
	RootDir              string          `json:"rootDir"`
	ParentGroup          string          `json:"parentGroup,omitempty"`
	IsSelf               bool            `json:"isSelf"`
	SuggestedContainer   bool            `json:"suggestedContainer"`
	IsContainer          bool            `json:"isContainer"`
	SuggestedTool        bool            `json:"suggestedTool"`
	IsHidden             bool            `json:"isHidden"`
	IsPinned             bool            `json:"isPinned"`
	Note                 string          `json:"note"`
	Tags                 []string        `json:"tags"`
	Stacks               []string        `json:"stacks"`
	UnityVersion         string          `json:"unityVersion,omitempty"`
	UnityProjectPath     string          `json:"unityProjectPath,omitempty"`
	TotalBytes           int64           `json:"totalBytes"`
	TotalFiles           int64           `json:"totalFiles"`
	TotalDirs            int64           `json:"totalDirs"`
	LastModified         time.Time       `json:"lastModified"`
	Artifacts            []ArtifactEntry `json:"artifacts"`
	ReclaimableBytes     int64           `json:"reclaimableBytes"`
	Git                  GitInfo         `json:"git"`
	DuplicateRemotePaths []string        `json:"duplicateRemotePaths,omitempty"`
	RelatedProjectPaths  []string        `json:"relatedProjectPaths,omitempty"`
	RecommendedIDE       string          `json:"recommendedIde"`
	DiskTree             *DirNode        `json:"diskTree,omitempty"`
	Category             string          `json:"category,omitempty"`
	Semester             int             `json:"semester,omitempty"`
	Subject              string          `json:"subject,omitempty"`
	HasReadme            bool            `json:"hasReadme"`
	SidebarCleaned       bool            `json:"sidebarCleaned,omitempty"`
}

// DashboardSnapshot holds the complete state returned on startup and after scans.
type DashboardSnapshot struct {
	Projects          []Project   `json:"projects"`
	LooseFiles        []LooseFile `json:"looseFiles"`
	TotalBytes        int64       `json:"totalBytes"`
	TotalFiles        int64       `json:"totalFiles"`
	TotalDirs         int64       `json:"totalDirs"`
	ReclaimableBytes  int64       `json:"reclaimableBytes"`
	ScanDurationMs    int64       `json:"scanDurationMs"`
	ScannedAt         time.Time   `json:"scannedAt"`
	FromCache         bool        `json:"fromCache"`
}

// DetectedIDE describes an installed editor, IDE, or Unity version on the system.
type DetectedIDE struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"` // editor, jetbrains, unity, system
	Path    string `json:"path"`
	Version string `json:"version,omitempty"`
	Found   bool   `json:"found"`
}

// InitialState is sent immediately on UI load before background refresh finishes.
type InitialState struct {
	Config       AppConfig         `json:"config"`
	Snapshot     DashboardSnapshot `json:"snapshot"`
	DetectedIDEs []DetectedIDE     `json:"detectedIdes"`
	SelfPath     string            `json:"selfPath"`
}

// ScanProgressEvent reports live discovery/disk-scanning progress.
type ScanProgressEvent struct {
	Phase     string `json:"phase"` // discovering, scanning, git, done
	Current   int    `json:"current"`
	Total     int    `json:"total"`
	ItemName  string `json:"itemName"`
	BytesSeen int64  `json:"bytesSeen"`
}

// FetchProgressEvent reports live parallel git fetch progress.
type FetchProgressEvent struct {
	Current  int      `json:"current"`
	Total    int      `json:"total"`
	RepoPath string   `json:"repoPath"`
	RepoName string   `json:"repoName"`
	Success  bool     `json:"success"`
	Error    string   `json:"error,omitempty"`
	Done     bool     `json:"done"`
	Git      *GitInfo `json:"git,omitempty"`
}

// DeleteProgressEvent reports background parallel deletion progress.
type DeleteProgressEvent struct {
	JobID        string `json:"jobId"`
	Label        string `json:"label"`
	FilesDeleted int64  `json:"filesDeleted"`
	BytesFreed   int64  `json:"bytesFreed"`
	Done         bool   `json:"done"`
	Error        string `json:"error,omitempty"`
}

// ProjectDayCount holds commit count for a project on a specific date.
type ProjectDayCount struct {
	ProjectName string `json:"projectName"`
	ProjectPath string `json:"projectPath"`
	Count       int    `json:"count"`
}

// ActivityDay represents one calendar day in the GitHub-style contribution heatmap.
type ActivityDay struct {
	Date           string            `json:"date"`
	Count          int               `json:"count"`
	CloudOnlyCount int               `json:"cloudOnlyCount"`
	TopProjects    []ProjectDayCount `json:"topProjects"`
}

// ProjectActivitySummary aggregates commit work across a time window for a single project.
type ProjectActivitySummary struct {
	ProjectName    string  `json:"projectName"`
	ProjectPath    string  `json:"projectPath"`
	Commits        int     `json:"commits"`
	ActiveDays     int     `json:"activeDays"`
	LastCommitDate string  `json:"lastCommitDate"`
	SharePercent   float64 `json:"sharePercent"`
	Color          string  `json:"color"`
}

// RecentCommitEntry represents a recent commit across any repository.
type RecentCommitEntry struct {
	Date        string `json:"date"`
	DateISO     string `json:"dateIso"`
	ProjectName string `json:"projectName"`
	ProjectPath string `json:"projectPath"`
	Hash        string `json:"hash"`
	Author      string `json:"author"`
	Message     string `json:"message"`
}

// ActivityReport aggregates contribution heatmap, per-project breakdown, streaks, and recent commits.
type ActivityReport struct {
	Days           int                            `json:"days"`
	OnlyMine       bool                           `json:"onlyMine"`
	CloudMerged    bool                           `json:"cloudMerged"`
	UserIdentity   string                         `json:"userIdentity"`
	TotalCommits   int                            `json:"totalCommits"`
	ActiveDays     int                            `json:"activeDays"`
	CurrentStreak  int                            `json:"currentStreak"`
	LongestStreak  int                            `json:"longestStreak"`
	WeekdayCounts  []int                          `json:"weekdayCounts"`
	HourCounts     []int                          `json:"hourCounts"`
	Daily          []ActivityDay                  `json:"daily"`
	TopProjects    []ProjectActivitySummary       `json:"topProjects"`
	RecentCommits  []RecentCommitEntry            `json:"recentCommits"`
	CommitsByDate  map[string][]RecentCommitEntry `json:"-"`
}

// GitHubRepo describes a repository fetched from the user's GitHub account via gh CLI.
type GitHubRepo struct {
	Name            string   `json:"name"`
	FullName        string   `json:"fullName"`
	Description     string   `json:"description"`
	HomepageURL     string   `json:"homepageUrl"`
	URL             string   `json:"url"`
	SSHURL          string   `json:"sshUrl"`
	IsPrivate       bool     `json:"isPrivate"`
	IsArchived      bool     `json:"isArchived"`
	PushedAt        string   `json:"pushedAt"`
	DiskUsageKB     int64    `json:"diskUsageKb"`
	PrimaryLanguage string   `json:"primaryLanguage"`
	Topics          []string `json:"topics"`
	HasReadme       bool     `json:"hasReadme"`
	HasIssues       bool     `json:"hasIssues"`
	HasProjects     bool     `json:"hasProjects"`
	HasWiki         bool     `json:"hasWiki"`
	HasDiscussions  bool     `json:"hasDiscussions"`
	ClonedLocalPath string   `json:"clonedLocalPath,omitempty"`
	Category        string   `json:"category,omitempty"`
	Semester        int      `json:"semester,omitempty"`
	Subject         string   `json:"subject,omitempty"`
	SidebarCleaned  bool     `json:"sidebarCleaned,omitempty"`
	HealthScore     int      `json:"healthScore"`
	MissingItems    []string `json:"missingItems"`
}

// GitHubRepoUpdate represents a partial metadata update for a GitHub repository.
type GitHubRepoUpdate struct {
	FullName       string   `json:"fullName"`
	Description    *string  `json:"description,omitempty"`
	HomepageURL    *string  `json:"homepageUrl,omitempty"`
	Topics         []string `json:"topics"`
	UpdateTopics   bool     `json:"updateTopics"`
	HasIssues      *bool    `json:"hasIssues,omitempty"`
	HasProjects    *bool    `json:"hasProjects,omitempty"`
	HasWiki        *bool    `json:"hasWiki,omitempty"`
	HasDiscussions *bool    `json:"hasDiscussions,omitempty"`
	IsPrivate      *bool    `json:"isPrivate,omitempty"`
	IsArchived     *bool    `json:"isArchived,omitempty"`
}

// PublishRepoOptions describes parameters for the enhanced Publish to GitHub wizard.
type PublishRepoOptions struct {
	ProjectPath       string   `json:"projectPath"`
	RepoName          string   `json:"repoName"`
	IsPrivate         bool     `json:"isPrivate"`
	Description       string   `json:"description"`
	Topics            []string `json:"topics"`
	DisableWiki       bool     `json:"disableWiki"`
	DisableProjects   bool     `json:"disableProjects"`
	DisableIssues     bool     `json:"disableIssues"`
	GenerateGitignore bool     `json:"generateGitignore"`
	ReadmeContent     string   `json:"readmeContent"`
	Category          string   `json:"category"`
	Semester          int      `json:"semester"`
	Subject           string   `json:"subject"`
}

// ProjectSuggestion describes an auto-detected category, course, description, and topics suggestion.
type ProjectSuggestion struct {
	Key                  string   `json:"key"`
	Name                 string   `json:"name"`
	LocalPath            string   `json:"localPath,omitempty"`
	GitHubFullName       string   `json:"githubFullName,omitempty"`
	SuggestedCategory    string   `json:"suggestedCategory"`
	SuggestedSemester    int      `json:"suggestedSemester,omitempty"`
	SuggestedSubject     string   `json:"suggestedSubject,omitempty"`
	SuggestedDescription string   `json:"suggestedDescription,omitempty"`
	SuggestedTopics      []string `json:"suggestedTopics"`
	Reason               string   `json:"reason"`
}

// ToolStatus reports installation and authentication status for an external CLI tool.
type ToolStatus struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Kind      string   `json:"kind"` // "vcs" | "github" | "ai"
	Installed bool     `json:"installed"`
	Ready     bool     `json:"ready"`
	Path      string   `json:"path,omitempty"`
	Version   string   `json:"version,omitempty"`
	Account   string   `json:"account,omitempty"`
	Scopes    []string `json:"scopes"`
	Detail    string   `json:"detail,omitempty"`
}

// EnvironmentStatus aggregates availability of git, gh, and supported AI CLIs.
type EnvironmentStatus struct {
	Tools              []ToolStatus `json:"tools"`
	ActiveAICLI        string       `json:"activeAiCli"`
	GitHubReady        bool         `json:"githubReady"`
	GitHubUser         string       `json:"githubUser,omitempty"`
	GitHubHasRepoScope bool         `json:"githubHasRepoScope"`
}

// ReadmeGenerateRequest specifies parameters for generating a project or repo README.md.
type ReadmeGenerateRequest struct {
	ProjectPath    string `json:"projectPath,omitempty"`
	GitHubFullName string `json:"githubFullName,omitempty"`
	Mode           string `json:"mode"` // "template" | "ai"
	AICLI          string `json:"aiCli,omitempty"`
	CustomPrompt   string `json:"customPrompt,omitempty"`
	Category       string `json:"category,omitempty"`
	Semester       int    `json:"semester,omitempty"`
	Subject        string `json:"subject,omitempty"`
	Description    string `json:"description,omitempty"`
}

// ReadmeGenerateResult returns the generated README draft and diagnostic metadata.
type ReadmeGenerateResult struct {
	Content    string `json:"content"`
	Existing   string `json:"existing,omitempty"`
	UsedMode   string `json:"usedMode"`
	UsedTool   string `json:"usedTool,omitempty"`
	PromptUsed string `json:"promptUsed,omitempty"`
	Warning    string `json:"warning,omitempty"`
}

// BulkActionResult summarizes success/failure counts across bulk operations.
type BulkActionResult struct {
	Succeeded int      `json:"succeeded"`
	Failed    int      `json:"failed"`
	Errors    []string `json:"errors"`
}

// StashEntry represents an entry in `git stash list`.
type StashEntry struct {
	Index   int    `json:"index"`
	Ref     string `json:"ref"`
	Branch  string `json:"branch"`
	Message string `json:"message"`
	Date    string `json:"date"`
}

// LargeFileEntry represents a large file (>= threshold) found in the workspace.
type LargeFileEntry struct {
	Name         string    `json:"name"`
	Path         string    `json:"path"`
	ProjectName  string    `json:"projectName"`
	ProjectPath  string    `json:"projectPath"`
	Bytes        int64     `json:"bytes"`
	ModTime      time.Time `json:"modTime"`
	InGitRepo    bool      `json:"inGitRepo"`
	IsGitTracked bool      `json:"isGitTracked"`
	SuggestLFS   bool      `json:"suggestLfs"`
}

// EnvVarEntry holds a single parsed key-value pair from a .env file.
type EnvVarEntry struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Line  int    `json:"line"`
}

// EnvFileSummary represents a parsed .env* file and its key comparison against .env.example.
type EnvFileSummary struct {
	RelPath            string        `json:"relPath"`
	FullPath           string        `json:"fullPath"`
	Vars               []EnvVarEntry `json:"vars"`
	MissingFromExample []string      `json:"missingFromExample"`
	ExtraNotInExample  []string      `json:"extraNotInExample"`
}

// ProjectHealth summarizes dependency versions, Python venv status, Unity match, and warnings.
type ProjectHealth struct {
	PackageManager       string            `json:"packageManager,omitempty"`
	Frameworks           []string          `json:"frameworks"`
	Details              map[string]string `json:"details"`
	PythonVenvStatus     string            `json:"pythonVenvStatus"` // "ok" | "broken" | "none"
	PythonVenvDetail     string            `json:"pythonVenvDetail,omitempty"`
	UnityEditorInstalled bool              `json:"unityEditorInstalled"`
	Warnings             []string          `json:"warnings"`
}

// RunnableScript describes a detected dev/build/test command for a project.
type RunnableScript struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Command string `json:"command"`
	Source  string `json:"source"` // npm, pnpm, bun, docker, wails, go
}

// RunningProcessInfo describes a dev server or script started from Dev Dashboard.
type RunningProcessInfo struct {
	ProjectPath string   `json:"projectPath"`
	ProjectName string   `json:"projectName"`
	ScriptID    string   `json:"scriptId"`
	ScriptName  string   `json:"scriptName"`
	Command     string   `json:"command"`
	PID         int      `json:"pid"`
	Status      string   `json:"status"` // running, stopped, error
	DetectedURL string   `json:"detectedUrl,omitempty"`
	RecentLines []string `json:"recentLines"`
	StartedAt   string   `json:"startedAt"`
	ExitError   string   `json:"exitError,omitempty"`
}

// ListeningPort describes an active local TCP listening port (e.g. dev server on localhost).
type ListeningPort struct {
	Port        int    `json:"port"`
	Address     string `json:"address"`
	PID         int    `json:"pid"`
	ProcessName string `json:"processName"`
	URL         string `json:"url"`
	Kind        string `json:"kind"` // "web" | "api" | "tcp" | "system"
	HTTPStatus  int    `json:"httpStatus,omitempty"`
	ContentType string `json:"contentType,omitempty"`
	PageTitle   string `json:"pageTitle,omitempty"`
	ProjectName string `json:"projectName,omitempty"`
	ProjectPath string `json:"projectPath,omitempty"`
	Executable  string `json:"executable,omitempty"`
	CommandLine string `json:"commandLine,omitempty"`
}

// AIModelBreakdown summarizes token consumption and estimated API-equivalent cost for one model+effort.
type AIModelBreakdown struct {
	ModelID          string  `json:"modelId"`
	Label            string  `json:"label"`
	Family           string  `json:"family"`
	Effort           string  `json:"effort"`
	Source           string  `json:"source"` // "antigravity" | "gemini-cli"
	Turns            int     `json:"turns"`
	InputTokens      int64   `json:"inputTokens"`
	CacheReadTokens  int64   `json:"cacheReadTokens"`
	OutputTokens     int64   `json:"outputTokens"`
	ThoughtTokens    int64   `json:"thoughtTokens"`
	EstCostUSD       float64 `json:"estCostUsd"`
	SharePercent     float64 `json:"sharePercent"`
	AvgOutputPerTurn float64 `json:"avgOutputPerTurn"`
	InputRatePerM    float64 `json:"inputRatePerM"`
	CacheRatePerM    float64 `json:"cacheRatePerM"`
	OutputRatePerM   float64 `json:"outputRatePerM"`
}

// AIProjectUsage aggregates AI token consumption attributed to a project or unmapped workspace.
type AIProjectUsage struct {
	ProjectName     string  `json:"projectName"`
	ProjectPath     string  `json:"projectPath"`
	Conversations   int     `json:"conversations"`
	Turns           int     `json:"turns"`
	InputTokens     int64   `json:"inputTokens"`
	CacheReadTokens int64   `json:"cacheReadTokens"`
	OutputTokens    int64   `json:"outputTokens"`
	EstCostUSD      float64 `json:"estCostUsd"`
	SharePercent    float64 `json:"sharePercent"`
	CacheHitPercent float64 `json:"cacheHitPercent"`
	TopModel        string  `json:"topModel"`
	LastActive      string  `json:"lastActive"`
	MappedToLocal   bool    `json:"mappedToLocal"`
	Color           string  `json:"color"`
}

// AIEffortBreakdown summarizes one effort tier inside a model family group.
type AIEffortBreakdown struct {
	ModelID              string  `json:"modelId"`
	Effort               string  `json:"effort"` // "xhigh" | "high" | "medium" | "low" | "default"
	EffortLabel          string  `json:"effortLabel"`
	Turns                int     `json:"turns"`
	InputTokens          int64   `json:"inputTokens"`
	CacheReadTokens      int64   `json:"cacheReadTokens"`
	OutputTokens         int64   `json:"outputTokens"`
	EstCostUSD           float64 `json:"estCostUsd"`
	ShareOfFamilyPercent float64 `json:"shareOfFamilyPercent"`
	ShareOfTotalPercent  float64 `json:"shareOfTotalPercent"`
	AvgOutputPerTurn     float64 `json:"avgOutputPerTurn"`
	InputRatePerM        float64 `json:"inputRatePerM"`
	CacheRatePerM        float64 `json:"cacheRatePerM"`
	OutputRatePerM       float64 `json:"outputRatePerM"`
}

// AIModelFamilyGroup groups usage by model family with nested effort breakdown.
type AIModelFamilyGroup struct {
	Family           string              `json:"family"`
	Source           string              `json:"source"` // "antigravity" | "local-ai"
	IsLocal          bool                `json:"isLocal"`
	Turns            int                 `json:"turns"`
	InputTokens      int64               `json:"inputTokens"`
	CacheReadTokens  int64               `json:"cacheReadTokens"`
	OutputTokens     int64               `json:"outputTokens"`
	EstCostUSD       float64             `json:"estCostUsd"`
	SharePercent     float64             `json:"sharePercent"`
	AvgOutputPerTurn float64             `json:"avgOutputPerTurn"`
	Color            string              `json:"color"`
	Efforts          []AIEffortBreakdown `json:"efforts"`
}

// AIOrchestratorRoleItem summarizes one model family + effort tier inside Orchestrator planner or executor turns.
type AIOrchestratorRoleItem struct {
	Family          string  `json:"family"`
	Effort          string  `json:"effort"`
	EffortLabel     string  `json:"effortLabel"`
	Label           string  `json:"label"`
	Turns           int     `json:"turns"`
	InputTokens     int64   `json:"inputTokens"`
	CacheReadTokens int64   `json:"cacheReadTokens"`
	OutputTokens    int64   `json:"outputTokens"`
	EstCostUSD      float64 `json:"estCostUsd"`
	ShareOfRolePct  float64 `json:"shareOfRolePct"`
}

// AIOrchestratorStats summarizes planner + executor Orchestrator conversations.
type AIOrchestratorStats struct {
	Conversations       int                      `json:"conversations"`
	TotalTurns          int                      `json:"totalTurns"`
	PlannerTurns        int                      `json:"plannerTurns"`
	ExecutorTurns       int                      `json:"executorTurns"`
	PlannerCostUSD      float64                  `json:"plannerCostUsd"`
	ExecutorCostUSD     float64                  `json:"executorCostUsd"`
	TotalCostUSD        float64                  `json:"totalCostUsd"`
	EstimatedSavedUSD   float64                  `json:"estimatedSavedUsd"`
	ShareOfCloudPercent float64                  `json:"shareOfCloudPercent"`
	PlannerModels       []string                 `json:"plannerModels"`
	ExecutorModels      []string                 `json:"executorModels"`
	PlannerBreakdown    []AIOrchestratorRoleItem `json:"plannerBreakdown"`
	ExecutorBreakdown   []AIOrchestratorRoleItem `json:"executorBreakdown"`
}

// AILocalSummary summarizes local AI usage (local-ai-stack / OpenCode / local Claude) and estimated cloud savings.
type AILocalSummary struct {
	Conversations        int      `json:"conversations"`
	Turns                int      `json:"turns"`
	InputTokens          int64    `json:"inputTokens"`
	CacheReadTokens      int64    `json:"cacheReadTokens"`
	OutputTokens         int64    `json:"outputTokens"`
	ReasoningTokens      int64    `json:"reasoningTokens"`
	CloudEquivalentUSD   float64  `json:"cloudEquivalentUsd"`
	CloudEquivalentLocal float64  `json:"cloudEquivalentLocal"`
	TopModel             string   `json:"topModel"`
	Sources              []string `json:"sources"`
}

// AISubscriptionROI compares 30-day API-equivalent value against the user's monthly subscription price.
type AISubscriptionROI struct {
	PlanLabel           string  `json:"planLabel"`
	MonthlyPrice        float64 `json:"monthlyPrice"`
	Currency            string  `json:"currency"`
	ExchangeRateToUSD   float64 `json:"exchangeRateToUsd"`
	MonthlyPriceUSD     float64 `json:"monthlyPriceUsd"`
	Antigravity30dUSD   float64 `json:"antigravity30dUsd"`
	Antigravity30dLocal float64 `json:"antigravity30dLocal"`
	ValueMultiplier     float64 `json:"valueMultiplier"`
	LocalAI30dUSD       float64 `json:"localAi30dUsd"`
	LocalAI30dLocal     float64 `json:"localAi30dLocal"`
	Combined30dUSD      float64 `json:"combined30dUsd"`
	CombinedMultiplier  float64 `json:"combinedMultiplier"`
}

// AIConversationSummary summarizes a single Antigravity or Local AI conversation.
type AIConversationSummary struct {
	ConversationID  string  `json:"conversationId"`
	Title           string  `json:"title"`
	ProjectName     string  `json:"projectName"`
	ProjectPath     string  `json:"projectPath"`
	Source          string  `json:"source"`
	Turns           int     `json:"turns"`
	InputTokens     int64   `json:"inputTokens"`
	CacheReadTokens int64   `json:"cacheReadTokens"`
	OutputTokens    int64   `json:"outputTokens"`
	EstCostUSD      float64 `json:"estCostUsd"`
	CacheHitPercent float64 `json:"cacheHitPercent"`
	TopModel        string  `json:"topModel"`
	LastActive      string  `json:"lastActive"`
	IsSubagent      bool    `json:"isSubagent"`
	IsOrchestrator  bool    `json:"isOrchestrator"`
}

// AIWindowDriver explains which project, conversation, and model drove consumption inside a 5h or weekly window.
type AIWindowDriver struct {
	ProjectName    string  `json:"projectName"`
	ProjectPath    string  `json:"projectPath"`
	ConversationID string  `json:"conversationId"`
	Title          string  `json:"title"`
	Model          string  `json:"model"`
	Turns          int     `json:"turns"`
	InputTokens    int64   `json:"inputTokens"`
	OutputTokens   int64   `json:"outputTokens"`
	EstCostUSD     float64 `json:"estCostUsd"`
	SharePercent   float64 `json:"sharePercent"`
}

// AIQuotaWindow represents a 5-hour quota bucket or weekly quota window with top cost drivers.
type AIQuotaWindow struct {
	ID                string           `json:"id"`
	StartISO          string           `json:"startIso"`
	EndISO            string           `json:"endIso"`
	Label             string           `json:"label"`
	Turns             int              `json:"turns"`
	InputTokens       int64            `json:"inputTokens"`
	CacheReadTokens   int64            `json:"cacheReadTokens"`
	OutputTokens      int64            `json:"outputTokens"`
	EstCostUSD        float64          `json:"estCostUsd"`
	BudgetPercent     float64          `json:"budgetPercent"`
	HitWarning        bool             `json:"hitWarning"`
	HitCap            bool             `json:"hitCap"`
	NextDropInMinutes int              `json:"nextDropInMinutes,omitempty"`
	NextDropUSD       float64          `json:"nextDropUsd,omitempty"`
	ResetInMinutes    int              `json:"resetInMinutes,omitempty"`
	ResetAtISO        string           `json:"resetAtIso,omitempty"`
	CycleSynced       bool             `json:"cycleSynced,omitempty"`
	TopDrivers        []AIWindowDriver `json:"topDrivers"`
}

// AIDailyUsage aggregates daily AI token consumption.
type AIDailyUsage struct {
	Date            string  `json:"date"`
	Turns           int     `json:"turns"`
	InputTokens     int64   `json:"inputTokens"`
	CacheReadTokens int64   `json:"cacheReadTokens"`
	OutputTokens    int64   `json:"outputTokens"`
	EstCostUSD      float64 `json:"estCostUsd"`
}

// AIRecommendation is an automated, math-backed model/effort/context suggestion.
type AIRecommendation struct {
	ID                     string  `json:"id"`
	Kind                   string  `json:"kind"`     // "upgrade_quality" | "save_5h" | "reduce_context" | "orchestrator"
	Severity               string  `json:"severity"` // "opportunity" | "warn" | "tip"
	Title                  string  `json:"title"`
	Summary                string  `json:"summary"`
	FromModel              string  `json:"fromModel,omitempty"`
	ToModel                string  `json:"toModel,omitempty"`
	CostMultiplier         float64 `json:"costMultiplier,omitempty"`
	DeltaWeeklyUSD         float64 `json:"deltaWeeklyUsd,omitempty"`
	ProjectedWeeklyPercent float64 `json:"projectedWeeklyPercent,omitempty"`
}

// AIModelOption describes a model+effort preset available in the What-If Simulator.
type AIModelOption struct {
	ID             string  `json:"id"`
	Label          string  `json:"label"`
	Family         string  `json:"family"`
	Effort         string  `json:"effort"`
	InputRatePerM  float64 `json:"inputRatePerM"`
	CacheRatePerM  float64 `json:"cacheRatePerM"`
	OutputRatePerM float64 `json:"outputRatePerM"`
	EffortFactor   float64 `json:"effortFactor"`
}

// UpdateInfo describes the latest GitHub Release compared to the running binary version.
type UpdateInfo struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	HasUpdate      bool   `json:"hasUpdate"`
	ReleaseURL     string `json:"releaseUrl,omitempty"`
	ReleaseNotes   string `json:"releaseNotes,omitempty"`
	AssetName      string `json:"assetName,omitempty"`
	AssetURL       string `json:"assetUrl,omitempty"`
	AssetSize      int64  `json:"assetSize,omitempty"`
	PublishedAt    string `json:"publishedAt,omitempty"`
	CanSelfUpdate  bool   `json:"canSelfUpdate"`
	Error          string `json:"error,omitempty"`
}

// AIUsageReport holds complete local Antigravity + Gemini CLI token, quota, and advisor analytics.
type AIUsageReport struct {
	Days               int                     `json:"days"`
	SourceFilter       string                  `json:"sourceFilter"`
	PlanPreset         string                  `json:"planPreset"`
	Budget5hUSD        float64                 `json:"budget5hUsd"`
	BudgetWeeklyUSD    float64                 `json:"budgetWeeklyUsd"`
	TotalConversations int                     `json:"totalConversations"`
	TotalTurns         int                     `json:"totalTurns"`
	InputTokens        int64                   `json:"inputTokens"`
	CacheReadTokens    int64                   `json:"cacheReadTokens"`
	OutputTokens       int64                   `json:"outputTokens"`
	CacheHitPercent    float64                 `json:"cacheHitPercent"`
	EstTotalCostUSD    float64                 `json:"estTotalCostUsd"`
	Current5h          AIQuotaWindow           `json:"current5h"`
	CurrentWeek        AIQuotaWindow           `json:"currentWeek"`
	Total5hWindows     int                     `json:"total5hWindows"`
	Heavy5hWindows     int                     `json:"heavy5hWindows"`
	Capped5hWindows    int                     `json:"capped5hWindows"`
	TotalWeeks         int                     `json:"totalWeeks"`
	HeavyWeeks         int                     `json:"heavyWeeks"`
	CappedWeeks        int                     `json:"cappedWeeks"`
	Peak5hUSD          float64                 `json:"peak5hUsd"`
	PeakWeeklyUSD      float64                 `json:"peakWeeklyUsd"`
	AvgWeeklyUSD       float64                 `json:"avgWeeklyUsd"`
	AvgWeeklyPercent   float64                 `json:"avgWeeklyPercent"`
	Projects           []AIProjectUsage        `json:"projects"`
	Models             []AIModelBreakdown      `json:"models"`
	ModelFamilies      []AIModelFamilyGroup    `json:"modelFamilies"`
	Orchestrator       AIOrchestratorStats     `json:"orchestrator"`
	LocalAI            AILocalSummary          `json:"localAi"`
	ROI                AISubscriptionROI       `json:"roi"`
	Daily              []AIDailyUsage          `json:"daily"`
	Windows5h          []AIQuotaWindow         `json:"windows5h"`
	Weeks              []AIQuotaWindow         `json:"weeks"`
	TopConversations   []AIConversationSummary `json:"topConversations"`
	Recommendations    []AIRecommendation      `json:"recommendations"`
	ModelOptions       []AIModelOption         `json:"modelOptions"`
	SourcesSummary     string                  `json:"sourcesSummary"`
}

// ProjectAIUsageSummary is a compact per-project AI usage card for ProjectDrawer -> Overview.
type ProjectAIUsageSummary struct {
	ProjectPath     string  `json:"projectPath"`
	Conversations   int     `json:"conversations"`
	Turns           int     `json:"turns"`
	InputTokens     int64   `json:"inputTokens"`
	CacheReadTokens int64   `json:"cacheReadTokens"`
	OutputTokens    int64   `json:"outputTokens"`
	CacheHitPercent float64 `json:"cacheHitPercent"`
	EstCostUSD      float64 `json:"estCostUsd"`
	TopModel        string  `json:"topModel"`
	LastActive      string  `json:"lastActive"`
}
