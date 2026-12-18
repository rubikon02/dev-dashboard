package scanner

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
	"unsafe"

	"dev-dashboard/internal/types"
)

func TestWin32FindDataLayout(t *testing.T) {
	if got := unsafe.Sizeof(win32FindDataW{}); got != 592 {
		t.Fatalf("expected WIN32_FIND_DATAW size 592, got %d", got)
	}
}

func TestScanProjectFastAndArtifacts(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "my-app")
	if err := os.MkdirAll(filepath.Join(proj, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(proj, "node_modules", "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj, "package.json"), []byte(`{"name":"x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj, "src", "index.ts"), make([]byte, 120), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj, "node_modules", "pkg", "index.js"), make([]byte, 500), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := ScanProjectFast(context.Background(), proj, 4, true, 8)
	if err != nil {
		t.Fatal(err)
	}
	wantBytes := int64(len(`{"name":"x"}`) + 120 + 500)
	if res.Bytes != wantBytes {
		t.Fatalf("bytes = %d, want %d", res.Bytes, wantBytes)
	}
	if res.Files != 3 {
		t.Fatalf("files = %d, want 3", res.Files)
	}
	if len(res.Artifacts) != 1 || res.Artifacts[0].Name != "node_modules" || res.Artifacts[0].Bytes != 500 {
		t.Fatalf("unexpected artifacts: %+v", res.Artifacts)
	}
}

func TestDiscoverProjectsUnityAndSelfProtection(t *testing.T) {
	root := t.TempDir()
	unityProj := filepath.Join(root, "platformowka")
	if err := os.MkdirAll(filepath.Join(unityProj, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(unityProj, "My project", "ProjectSettings"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(unityProj, "My project", "ProjectSettings", "ProjectVersion.txt"), []byte("m_EditorVersion: 6000.3.28f1\nm_EditorVersionWithRevision: 6000.3.28f1 (abc)\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	selfProj := filepath.Join(root, "dev-dashboard")
	if err := os.MkdirAll(filepath.Join(selfProj, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(selfProj, "go.mod"), []byte("module dev-dashboard\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := types.AppConfig{RootDirs: []string{root}}
	items, _, err := DiscoverProjects(cfg, selfProj)
	if err != nil {
		t.Fatal(err)
	}

	var foundUnity, foundSelf bool
	for _, it := range items {
		if it.Name == "platformowka" {
			foundUnity = true
			if it.UnityVersion != "6000.3.28f1" {
				t.Fatalf("unity version = %q, want 6000.3.28f1", it.UnityVersion)
			}
			if it.UnityProjectPath != filepath.Join(unityProj, "My project") {
				t.Fatalf("unity path = %q", it.UnityProjectPath)
			}
		}
		if it.Name == "dev-dashboard" {
			foundSelf = true
			if !it.IsSelf {
				t.Fatal("expected IsSelf = true")
			}
		}
	}
	if !foundUnity || !foundSelf {
		t.Fatalf("missing discovered items: unity=%v self=%v", foundUnity, foundSelf)
	}
}

func TestDeleterGuardsAndReadOnlyParallelDelete(t *testing.T) {
	root := t.TempDir()
	selfProj := filepath.Join(root, "dev-dashboard")
	targetProj := filepath.Join(root, "old-proj")
	roDir := filepath.Join(targetProj, ".git", "objects", "pack")
	if err := os.MkdirAll(selfProj, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(roDir, 0o755); err != nil {
		t.Fatal(err)
	}
	roFile := filepath.Join(roDir, "pack-123.idx")
	if err := os.WriteFile(roFile, make([]byte, 256), 0o444); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var doneEvent *types.DeleteProgressEvent
	doneCh := make(chan struct{})
	del := NewDeleter([]string{root}, selfProj, func(ev types.DeleteProgressEvent) {
		if ev.Done {
			mu.Lock()
			c := ev
			doneEvent = &c
			mu.Unlock()
			select {
			case <-doneCh:
			default:
				close(doneCh)
			}
		}
	})

	// Must reject self, root, and outside paths
	if err := del.ValidateTarget(selfProj); err == nil {
		t.Fatal("expected error validating self project")
	}
	if err := del.ValidateTarget(root); err == nil {
		t.Fatal("expected error validating root dir")
	}
	if err := del.ValidateTarget(`C:\Windows\System32`); err == nil {
		t.Fatal("expected error validating outside path")
	}

	if _, err := del.DeleteFast(context.Background(), targetProj, "old-proj", false); err != nil {
		t.Fatalf("DeleteFast failed: %v", err)
	}
	// Target must already be gone immediately due to atomic rename
	if _, err := os.Stat(targetProj); !os.IsNotExist(err) {
		t.Fatalf("expected targetProj to be atomically moved immediately")
	}

	select {
	case <-doneCh:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for background parallel deletion")
	}
	mu.Lock()
	defer mu.Unlock()
	if doneEvent == nil || doneEvent.Error != "" {
		t.Fatalf("unexpected delete completion event: %+v", doneEvent)
	}
	if doneEvent.FilesDeleted != 1 || doneEvent.BytesFreed != 256 {
		t.Fatalf("unexpected stats: %+v", doneEvent)
	}
}
