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

// DefaultConfig returns the initial configuration for C:\dev and rubikon02.
func DefaultConfig() types.AppConfig {
	return types.AppConfig{
		RootDirs:       []string{`C:\dev`},
		GitHubUsername: "rubikon02",
		ContainerDirs:  []string{},
		HiddenDirs:     []string{},
		PinnedDirs:     []string{},
		Notes:          map[string]string{},
		Tags:           map[string][]string{},
		CustomIDEPaths:    map[string]string{},
		Theme:             "dark",
		AutoScanOnStartup: true,
		Density:           "comfortable",
		SortBy:            "totalBytes",
		SortDesc:          true,
		ArchivedProjects:       []types.ArchivedProject{},
		CleanupHistory:         []types.CleanupRecord{},
		AIPlanPreset:           "pro",
		AIQuota5hBudgetUSD:     15.0,
		AIQuotaWeeklyBudgetUSD: 60.0,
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
		cfg.RootDirs = []string{`C:\dev`}
	}
	if strings.TrimSpace(cfg.GitHubUsername) == "" {
		cfg.GitHubUsername = "rubikon02"
	}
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
		cfg.AIQuota5hBudgetUSD = 15.0
	}
	if cfg.AIQuotaWeeklyBudgetUSD <= 0 {
		cfg.AIQuotaWeeklyBudgetUSD = 60.0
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
