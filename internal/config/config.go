package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"dev-dashboard/internal/types"
)

const appDirName = "dev-dashboard"

// NormalizePath returns a canonical lowercase cleaned Windows path for map keys and comparisons.
func NormalizePath(p string) string {
	cleaned := filepath.Clean(strings.TrimSpace(p))
	return strings.ToLower(cleaned)
}

// NormalizeRemoteKey normalizes a GitHub remote URL, "github.com/owner/repo", or "owner/repo"
// into canonical lowercase "github.com/owner/repo".
func NormalizeRemoteKey(remoteOrFullName string) string {
	s := strings.TrimSpace(remoteOrFullName)
	if s == "" {
		return ""
	}
	s = strings.TrimSuffix(s, "/")
	s = strings.TrimSuffix(s, ".git")
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	if strings.HasPrefix(strings.ToLower(s), "git@github.com:") {
		s = "github.com/" + s[len("git@github.com:"):]
	} else if strings.HasPrefix(strings.ToLower(s), "ssh://git@github.com/") {
		s = "github.com/" + s[len("ssh://git@github.com/"):]
	}
	s = strings.TrimSuffix(s, ".git")
	if !strings.Contains(s, ".") && strings.Count(s, "/") == 1 {
		s = "github.com/" + s
	}
	return strings.ToLower(s)
}

// DefaultRootDir picks a sensible workspace root directory for the current machine.
func DefaultRootDir() string {
	if info, err := os.Stat(`C:\dev`); err == nil && info.IsDir() {
		return `C:\dev`
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		dev := filepath.Join(home, "dev")
		if info, err := os.Stat(dev); err == nil && info.IsDir() {
			return dev
		}
		projects := filepath.Join(home, "Projects")
		if info, err := os.Stat(projects); err == nil && info.IsDir() {
			return projects
		}
		return dev
	}
	return `.`
}

// DefaultCategories returns the built-in neutral project categories.
func DefaultCategories() []types.CategoryDef {
	return []types.CategoryDef{
		{ID: "studies", Label: "Studies", Color: "sky", Icon: "graduation-cap"},
		{ID: "personal", Label: "Personal", Color: "emerald", Icon: "rocket"},
		{ID: "hackathon", Label: "Hackathon / Gamejam", Color: "violet", Icon: "trophy"},
		{ID: "team", Label: "Team / Org", Color: "amber", Icon: "users"},
		{ID: "learning", Label: "Learning", Color: "rose", Icon: "book-open"},
		{ID: "tools", Label: "Tools / Config", Color: "neutral", Icon: "wrench"},
	}
}

// DefaultConfig returns a portable, neutral initial configuration.
// GitHubUsername is intentionally left empty so it auto-detects from `gh auth status`.
func DefaultConfig() types.AppConfig {
	return types.AppConfig{
		RootDirs:               []string{DefaultRootDir()},
		GitHubUsername:         "",
		ContainerDirs:          []string{},
		HiddenDirs:             []string{},
		PinnedDirs:             []string{},
		Notes:                  map[string]string{},
		Tags:                   map[string][]string{},
		CustomIDEPaths:         map[string]string{},
		Theme:                  "dark",
		AutoScanOnStartup:      true,
		Density:                "comfortable",
		SortBy:                 "totalBytes",
		SortDesc:               true,
		ArchivedProjects:       []types.ArchivedProject{},
		CleanupHistory:         []types.CleanupRecord{},
		AIPlanPreset:           "pro",
		AIQuota5hBudgetUSD:     25.0,
		AIQuotaWeeklyBudgetUSD: 160.0,
		AISubscriptionLabel:    "Google AI Pro",
		AISubscriptionPrice:    20.0,
		AISubscriptionCurrency: "USD",
		AIExchangeRateToUSD:    1.0,
		Categories:             DefaultCategories(),
		ProjectMeta:            map[string]types.ProjectMetadata{},
		RepoMeta:               map[string]types.ProjectMetadata{},
		UniversityLabel:        "",
		UniversityTag:          "",
		PreferredAICLI:         "auto",
		CustomAICLICommand:     "",
		ReadmePromptTemplate:   "",
	}
}

// AppDataDir returns %APPDATA%\dev-dashboard, creating it if needed.
func AppDataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, appDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// Store manages reading and writing config and cache files.
type Store struct {
	dir string
}

// NewStore creates a Store backed by the default AppData directory.
func NewStore() (*Store, error) {
	dir, err := AppDataDir()
	if err != nil {
		return nil, err
	}
	return &Store{dir: dir}, nil
}

// NewStoreAt creates a Store backed by a custom directory (useful for tests).
func NewStoreAt(dir string) *Store {
	return &Store{dir: dir}
}

func (s *Store) configPath() string { return filepath.Join(s.dir, "config.json") }
func (s *Store) cachePath() string  { return filepath.Join(s.dir, "cache.json") }

// LoadConfig reads config.json, falling back to defaults for missing file or empty maps.
func (s *Store) LoadConfig() (types.AppConfig, error) {
	cfg := DefaultConfig()
	data, err := os.ReadFile(s.configPath())
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return DefaultConfig(), err
	}
	if len(cfg.RootDirs) == 0 {
		cfg.RootDirs = []string{DefaultRootDir()}
	}
	cfg.GitHubUsername = strings.TrimSpace(cfg.GitHubUsername)
	if cfg.Notes == nil {
		cfg.Notes = map[string]string{}
	}
	if cfg.Tags == nil {
		cfg.Tags = map[string][]string{}
	}
	if cfg.CustomIDEPaths == nil {
		cfg.CustomIDEPaths = map[string]string{}
	}
	if cfg.Theme != "light" && cfg.Theme != "dark" {
		cfg.Theme = "dark"
	}
	if cfg.Density != "compact" && cfg.Density != "comfortable" {
		cfg.Density = "comfortable"
	}
	if strings.TrimSpace(cfg.SortBy) == "" {
		cfg.SortBy = "totalBytes"
	}
	if cfg.ArchivedProjects == nil {
		cfg.ArchivedProjects = []types.ArchivedProject{}
	}
	if cfg.CleanupHistory == nil {
		cfg.CleanupHistory = []types.CleanupRecord{}
	}
	if cfg.AIPlanPreset != "pro" && cfg.AIPlanPreset != "ultra" && cfg.AIPlanPreset != "custom" {
		cfg.AIPlanPreset = "pro"
	}
	if cfg.AIQuota5hBudgetUSD <= 0 {
		cfg.AIQuota5hBudgetUSD = 25.0
	}
	if cfg.AIQuotaWeeklyBudgetUSD <= 0 {
		cfg.AIQuotaWeeklyBudgetUSD = 160.0
	}
	// Auto-migrate legacy pro defaults (15/60) to empirically calibrated values (25/160)
	if cfg.AIPlanPreset == "pro" && cfg.AIQuota5hBudgetUSD == 15.0 && cfg.AIQuotaWeeklyBudgetUSD == 60.0 {
		cfg.AIQuota5hBudgetUSD = 25.0
		cfg.AIQuotaWeeklyBudgetUSD = 160.0
	}
	if strings.TrimSpace(cfg.AISubscriptionLabel) == "" {
		cfg.AISubscriptionLabel = "Google AI Pro"
	}
	if cfg.AISubscriptionPrice <= 0 {
		cfg.AISubscriptionPrice = 20.0
	}
	if cfg.AISubscriptionCurrency != "PLN" && cfg.AISubscriptionCurrency != "USD" && cfg.AISubscriptionCurrency != "EUR" {
		cfg.AISubscriptionCurrency = "USD"
	}
	if cfg.AIExchangeRateToUSD <= 0 {
		if cfg.AISubscriptionCurrency == "USD" {
			cfg.AIExchangeRateToUSD = 1.0
		} else if cfg.AISubscriptionCurrency == "EUR" {
			cfg.AIExchangeRateToUSD = 0.92
		} else {
			cfg.AIExchangeRateToUSD = 4.0
		}
	}
	if len(cfg.Categories) == 0 {
		cfg.Categories = DefaultCategories()
	}
	if cfg.ProjectMeta == nil {
		cfg.ProjectMeta = map[string]types.ProjectMetadata{}
	}
	if cfg.RepoMeta == nil {
		cfg.RepoMeta = map[string]types.ProjectMetadata{}
	}
	cfg.UniversityLabel = strings.TrimSpace(cfg.UniversityLabel)
	cfg.UniversityTag = strings.TrimSpace(cfg.UniversityTag)
	if cfg.PreferredAICLI != "auto" && cfg.PreferredAICLI != "gemini" && cfg.PreferredAICLI != "claude" && cfg.PreferredAICLI != "codex" && cfg.PreferredAICLI != "custom" {
		cfg.PreferredAICLI = "auto"
	}
	return cfg, nil
}

// SaveConfig atomically writes config.json.
func (s *Store) SaveConfig(cfg types.AppConfig) error {
	if cfg.Notes == nil {
		cfg.Notes = map[string]string{}
	}
	if cfg.Tags == nil {
		cfg.Tags = map[string][]string{}
	}
	if cfg.CustomIDEPaths == nil {
		cfg.CustomIDEPaths = map[string]string{}
	}
	if cfg.ArchivedProjects == nil {
		cfg.ArchivedProjects = []types.ArchivedProject{}
	}
	if cfg.CleanupHistory == nil {
		cfg.CleanupHistory = []types.CleanupRecord{}
	}
	if len(cfg.Categories) == 0 {
		cfg.Categories = DefaultCategories()
	}
	if cfg.ProjectMeta == nil {
		cfg.ProjectMeta = map[string]types.ProjectMetadata{}
	}
	if cfg.RepoMeta == nil {
		cfg.RepoMeta = map[string]types.ProjectMetadata{}
	}
	return writeJSONAtomic(s.configPath(), cfg)
}

// LoadCache loads the persisted DashboardSnapshot if present.
func (s *Store) LoadCache() (types.DashboardSnapshot, bool) {
	var snap types.DashboardSnapshot
	data, err := os.ReadFile(s.cachePath())
	if err != nil {
		return snap, false
	}
	if err := json.Unmarshal(data, &snap); err != nil {
		return types.DashboardSnapshot{}, false
	}
	snap.FromCache = true
	return snap, true
}

// SaveCache atomically persists the DashboardSnapshot (stripping deep DiskTree to keep cache tiny and fast).
func (s *Store) SaveCache(snap types.DashboardSnapshot) error {
	slim := snap
	slim.FromCache = false
	slim.Projects = make([]types.Project, len(snap.Projects))
	copy(slim.Projects, snap.Projects)
	for i := range slim.Projects {
		slim.Projects[i].DiskTree = nil
	}
	return writeJSONAtomic(s.cachePath(), slim)
}

func writeJSONAtomic(target string, v any) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}
