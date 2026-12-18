package runner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectScriptsAndKillGuard(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pnpm-lock.yaml"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"scripts":{"dev":"next dev","build":"next build"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docker-compose.yml"), []byte("services:\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	scripts := DetectScripts(dir)
	if len(scripts) < 4 {
		t.Fatalf("expected >= 4 scripts, got %+v", scripts)
	}
	foundPnpmDev := false
	for _, s := range scripts {
		if s.ID == "node:dev" && s.Source == "pnpm" {
			foundPnpmDev = true
		}
	}
	if !foundPnpmDev {
		t.Fatalf("expected pnpm node:dev script, got %+v", scripts)
	}

	if err := KillPID(4); err == nil {
		t.Fatal("expected KillPID to refuse protected system PID <= 100")
	}
}
