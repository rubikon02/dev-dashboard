package config

import (
	"os"
	"path/filepath"
	"testing"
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
