package types

import "time"

// AppConfig stores persistent user preferences and workspace metadata.
type AppConfig struct {
	RootDirs       []string          `json:"rootDirs"`
	GitHubUsername string            `json:"githubUsername"`
	ContainerDirs  []string          `json:"containerDirs"`
	HiddenDirs     []string          `json:"hiddenDirs"`
	PinnedDirs     []string          `json:"pinnedDirs"`
	Notes          map[string]string `json:"notes"`
	Tags           map[string][]string `json:"tags"`
	CustomIDEPaths    map[string]string   `json:"customIdePaths"`
	Theme             string              `json:"theme"` // "dark" | "light"
	AutoScanOnStartup bool                `json:"autoScanOnStartup"`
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
	RecommendedIDE       string          `json:"recommendedIde"`
	DiskTree             *DirNode        `json:"diskTree,omitempty"`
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
	Date        string            `json:"date"`
	Count       int               `json:"count"`
	TopProjects []ProjectDayCount `json:"topProjects"`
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
	Days          int                      `json:"days"`
	OnlyMine      bool                     `json:"onlyMine"`
	UserIdentity  string                   `json:"userIdentity"`
	TotalCommits  int                      `json:"totalCommits"`
	ActiveDays    int                      `json:"activeDays"`
	CurrentStreak int                      `json:"currentStreak"`
	LongestStreak int                      `json:"longestStreak"`
	WeekdayCounts []int                    `json:"weekdayCounts"`
	Daily         []ActivityDay            `json:"daily"`
	TopProjects   []ProjectActivitySummary `json:"topProjects"`
	RecentCommits []RecentCommitEntry      `json:"recentCommits"`
}
