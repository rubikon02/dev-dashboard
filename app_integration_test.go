//go:build local_integration

package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"dev-dashboard/internal/config"
	"dev-dashboard/internal/launcher"
	"dev-dashboard/internal/scanner"
	"dev-dashboard/internal/types"
)

func TestRealCDevIntegrationReadOnly(t *testing.T) {
	if _, err := os.Stat(`C:\dev`); err != nil {
		t.Skip("C:\\dev not present")
	}

	tmpStore := config.NewStoreAt(t.TempDir())
	cfg := config.DefaultConfig()
	selfPath := scanner.DetectSelfProjectPath()
	app := &App{
		store:        tmpStore,
		selfPath:     selfPath,
		cfg:          cfg,
		deleter:      scanner.NewDeleter(cfg.RootDirs, selfPath, nil),
		detectedIDEs: launcher.DetectIDEs(cfg.CustomIDEPaths),
	}

	start := time.Now()
	snap, err := app.ScanAll()
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("ScanAll failed: %v", err)
	}

	t.Logf("Scanned C:\\dev: %d projects, %d loose files, %.2f GB (%.2f GB reclaimable), %d files in %v",
		len(snap.Projects), len(snap.LooseFiles),
		float64(snap.TotalBytes)/(1024*1024*1024),
		float64(snap.ReclaimableBytes)/(1024*1024*1024),
		snap.TotalFiles, elapsed)

	if elapsed > 8*time.Second {
		t.Fatalf("expected scan under 8s, took %v", elapsed)
	}
	if len(snap.Projects) < 50 {
		t.Fatalf("expected >=50 projects in C:\\dev, got %d", len(snap.Projects))
	}

	byName := map[string]types.Project{}
	for _, p := range snap.Projects {
		byName[p.Name] = p
	}

	if ms, ok := byName["magic-spells"]; !ok || ms.Git.StashCount < 2 || ms.Git.BackupStatus != types.BackupNeedsPush {
		t.Fatalf("magic-spells check failed: %+v", ms.Git)
	}
	if ai, ok := byName["AviationIncidents"]; !ok || ai.Git.StashCount < 2 || ai.Git.BackupStatus != types.BackupNeedsPush {
		t.Fatalf("AviationIncidents check failed: %+v", ai.Git)
	}
	if vl, ok := byName["VitaLink"]; !ok || !vl.Git.IsDetachedHead {
		t.Fatalf("VitaLink detached HEAD check failed: %+v", vl.Git)
	}
	if metro, ok := byName["metro-simulator"]; !ok || len(metro.DuplicateRemotePaths) == 0 {
		t.Fatalf("metro-simulator duplicate remote check failed: %+v", metro.DuplicateRemotePaths)
	}
	if plat, ok := byName["platformowka"]; !ok || plat.UnityVersion != "6000.3.28f1" || filepath.Base(plat.UnityProjectPath) != "My project" {
		t.Fatalf("platformowka Unity check failed: ver=%q path=%q", plat.UnityVersion, plat.UnityProjectPath)
	}
	if selfProj, ok := byName["dev-dashboard"]; !ok || !selfProj.IsSelf {
		t.Fatalf("dev-dashboard IsSelf check failed: %+v", selfProj.IsSelf)
	}

	foundMap := map[string]bool{}
	for _, ide := range app.detectedIDEs {
		if ide.Found {
			foundMap[ide.ID] = true
		}
	}
	for _, req := range []string{"antigravity-ide", "vscode", "rider", "unity:2022.3.50f1", "unity:6000.3.28f1"} {
		if !foundMap[req] {
			t.Fatalf("expected IDE %q to be detected, found=%v", req, foundMap)
		}
	}
}
