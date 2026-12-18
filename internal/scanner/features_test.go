package scanner

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"dev-dashboard/internal/types"
)

func TestEnvInspectorAndExport(t *testing.T) {
	proj := t.TempDir()
	if err := os.WriteFile(filepath.Join(proj, ".env.example"), []byte("PORT=3000\nDB_URL=\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj, ".env"), []byte("PORT=8080\nEXTRA_KEY=secret123\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	summaries, err := InspectEnvFiles(proj)
	if err != nil {
		t.Fatal(err)
	}
	if len(summaries) != 2 {
		t.Fatalf("expected 2 env files, got %d", len(summaries))
	}

	var mainEnv *types.EnvFileSummary
	for i := range summaries {
		if summaries[i].RelPath == ".env" {
			mainEnv = &summaries[i]
		}
	}
	if mainEnv == nil {
		t.Fatal("missing .env summary")
	}
	if len(mainEnv.MissingFromExample) != 1 || mainEnv.MissingFromExample[0] != "DB_URL" {
		t.Fatalf("unexpected MissingFromExample: %+v", mainEnv.MissingFromExample)
	}
	if len(mainEnv.ExtraNotInExample) != 1 || mainEnv.ExtraNotInExample[0] != "EXTRA_KEY" {
		t.Fatalf("unexpected ExtraNotInExample: %+v", mainEnv.ExtraNotInExample)
	}

	dest := t.TempDir()
	outDir, count, err := ExportEnvBackup(proj, dest)
	if err != nil || count != 2 {
		t.Fatalf("ExportEnvBackup failed: err=%v count=%d", err, count)
	}
	if !fileExists(filepath.Join(outDir, ".env")) {
		t.Fatalf("expected exported .env in %s", outDir)
	}
}

func TestProjectHealthAndLargeFiles(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "sample")
	if err := os.MkdirAll(filepath.Join(proj, ".venv"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj, ".venv", "pyvenv.cfg"), []byte("home = C:\\nonexistent_python_dir\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj, "package.json"), []byte(`{"dependencies":{"next":"15.1.0","react":"19.0.0"}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	health := InspectProjectHealth(proj, "2022.3.50f1", []types.DetectedIDE{})
	if health.PythonVenvStatus != "broken" {
		t.Fatalf("expected broken venv status, got %s (%s)", health.PythonVenvStatus, health.PythonVenvDetail)
	}
	if health.UnityEditorInstalled {
		t.Fatal("expected UnityEditorInstalled=false with empty detectedIDEs")
	}
	if len(health.Warnings) < 2 {
		t.Fatalf("expected multiple health warnings, got %+v", health.Warnings)
	}

	bigPath := filepath.Join(proj, "weights.bin")
	if err := os.WriteFile(bigPath, make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}
	large := ScanLargeFiles(context.Background(), []string{root}, []types.Project{{Name: "sample", Path: proj}}, 1024, 10)
	if len(large) != 1 || large[0].Name != "weights.bin" || large[0].ProjectName != "sample" {
		t.Fatalf("unexpected ScanLargeFiles result: %+v", large)
	}
}
