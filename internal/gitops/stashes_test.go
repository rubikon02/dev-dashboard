package gitops

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStashesMergedBranchesPullSafeAndWorkingDiff(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	bare := filepath.Join(tmp, "remote.git")
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, bare, "init", "--bare")

	work := filepath.Join(tmp, "work")
	runTestGit(t, tmp, "clone", bare, work)
	runTestGit(t, work, "checkout", "-b", "main")
	if err := os.WriteFile(filepath.Join(work, "file.txt"), []byte("line1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, work, "add", "-A")
	runTestGit(t, work, "commit", "-m", "initial")
	runTestGit(t, work, "push", "-u", "origin", "main")

	// Merged feature branch detection & safe delete
	runTestGit(t, work, "checkout", "-b", "feature/merged")
	if err := os.WriteFile(filepath.Join(work, "feat.txt"), []byte("ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, work, "add", "-A")
	runTestGit(t, work, "commit", "-m", "feat")
	runTestGit(t, work, "checkout", "main")
	runTestGit(t, work, "merge", "--no-ff", "feature/merged", "-m", "merge feat")
	runTestGit(t, work, "push")

	merged, err := ListMergedBranches(ctx, work)
	if err != nil || len(merged) != 1 || merged[0] != "feature/merged" {
		t.Fatalf("unexpected merged branches: %+v err=%v", merged, err)
	}
	if _, err := DeleteLocalBranch(ctx, work, "feature/merged", "rubikon02"); err != nil {
		t.Fatalf("DeleteLocalBranch failed: %v", err)
	}

	// Working diff + Stash lifecycle
	if err := os.WriteFile(filepath.Join(work, "file.txt"), []byte("line1\nline2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	diff, err := GetWorkingDiff(ctx, work, "file.txt")
	if err != nil || !strings.Contains(diff, "+line2") {
		t.Fatalf("unexpected GetWorkingDiff: %q err=%v", diff, err)
	}

	runTestGit(t, work, "stash", "push", "-m", "save line2")
	stashes, err := ListStashes(ctx, work)
	if err != nil || len(stashes) != 1 || stashes[0].Message != "save line2" {
		t.Fatalf("unexpected ListStashes: %+v err=%v", stashes, err)
	}
	sDiff, err := GetStashDiff(ctx, work, stashes[0].Ref)
	if err != nil || !strings.Contains(sDiff, "+line2") {
		t.Fatalf("unexpected GetStashDiff: %q err=%v", sDiff, err)
	}
	if _, err := ApplyStash(ctx, work, stashes[0].Ref, true, "rubikon02"); err != nil {
		t.Fatalf("ApplyStash pop failed: %v", err)
	}
	runTestGit(t, work, "checkout", "--", "file.txt")

	// PullSafe from second clone
	work2 := filepath.Join(tmp, "work2")
	runTestGit(t, tmp, "clone", bare, work2)
	if err := os.WriteFile(filepath.Join(work2, "remote.txt"), []byte("from remote"), 0o644); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, work2, "add", "-A")
	runTestGit(t, work2, "commit", "-m", "remote commit")
	runTestGit(t, work2, "push")

	pulled, err := PullSafe(ctx, work, "rubikon02")
	if err != nil || pulled.BehindCount != 0 {
		t.Fatalf("PullSafe failed: %v behind=%d", err, pulled.BehindCount)
	}
}
