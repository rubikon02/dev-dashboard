package config

import (
	"os"
	"path/filepath"
	"testing"

	"dev-dashboard/internal/types"
)

func TestLoadConfigPreservesAutoScanDefault(t *testing.T) {
	dir := t.TempDir()
	// Legacy config without autoScanOnStartup field should default to true
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"rootDirs":["C:\\dev"],"theme":"dark"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	st := NewStoreAt(dir)
	cfg, err := st.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.AutoScanOnStartup {
		t.Fatal("expected AutoScanOnStartup to default to true when omitted")
	}

	cfg.AutoScanOnStartup = false
	if err := st.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	reloaded, err := st.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.AutoScanOnStartup {
		t.Fatal("expected AutoScanOnStartup=false to persist")
	}
}

func TestConfigOrganizationRoundTrip(t *testing.T) {
	dir := t.TempDir()
	st := NewStoreAt(dir)

	cfg, err := st.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Categories) < 6 {
		t.Fatalf("expected default categories, got %d", len(cfg.Categories))
	}
	if cfg.UniversityLabel != "" || cfg.UniversityTag != "" || cfg.GitHubUsername != "" || cfg.PreferredAICLI != "auto" {
		t.Fatalf("unexpected neutral defaults: %+v", cfg)
	}

	cfg.ProjectMeta[`c:\dev\sample-course`] = types.ProjectMetadata{
		Category:       "studies",
		Semester:       3,
		Subject:        "Databases",
		SidebarCleaned: true,
	}
	cfg.RepoMeta["github.com/example/sample-course"] = types.ProjectMetadata{
		Category: "studies",
		Semester: 3,
		Subject:  "Databases",
	}
	if err := st.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}

	reloaded, err := st.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	pm, ok := reloaded.ProjectMeta[`c:\dev\sample-course`]
	if !ok || pm.Category != "studies" || pm.Semester != 3 || !pm.SidebarCleaned {
		t.Fatalf("unexpected ProjectMeta after reload: %+v", pm)
	}
	rm, ok := reloaded.RepoMeta["github.com/example/sample-course"]
	if !ok || rm.Subject == "" {
		t.Fatalf("unexpected RepoMeta after reload: %+v", rm)
	}
}

func TestNormalizeRemoteKey(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"https://github.com/ExampleUser/SampleRepo.git", "github.com/exampleuser/samplerepo"},
		{"git@github.com:ExampleUser/samplerepo.git", "github.com/exampleuser/samplerepo"},
		{"ssh://git@github.com/ExampleUser/samplerepo.git", "github.com/exampleuser/samplerepo"},
		{"exampleuser/databases", "github.com/exampleuser/databases"},
		{"github.com/ExampleUser/app/", "github.com/exampleuser/app"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := NormalizeRemoteKey(tc.in); got != tc.want {
			t.Errorf("NormalizeRemoteKey(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
