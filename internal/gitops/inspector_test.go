package gitops

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"dev-dashboard/internal/types"
)

func runTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "core.quotepath=false", "-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Tester",
		"GIT_AUTHOR_EMAIL=tester@example.com",
		"GIT_COMMITTER_NAME=Tester",
		"GIT_COMMITTER_EMAIL=tester@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return string(out)
}

func TestParseRemoteURL(t *testing.T) {
	_, web, host, owner, repo, owned := ParseRemoteURL("git@github.com:rubikon02/dev-dashboard.git", "rubikon02")
	if host != "github" || owner != "rubikon02" || repo != "dev-dashboard" || !owned || web != "https://github.com/rubikon02/dev-dashboard" {
		t.Fatalf("unexpected github ssh parse: %s %s %s %s %v", web, host, owner, repo, owned)
	}
	_, web2, host2, _, _, owned2 := ParseRemoteURL("https://git@git.overleaf.com/6934899aee17e7a7a9093209", "rubikon02")
	if host2 != "overleaf" || owned2 || web2 != "https://www.overleaf.com/project/6934899aee17e7a7a9093209" {
		t.Fatalf("unexpected overleaf parse: %s %s %v", web2, host2, owned2)
	}
}

func TestInspectRepoCases(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()

	// 1. No git
	noGit := filepath.Join(tmp, "plain")
	if err := os.MkdirAll(noGit, 0o755); err != nil {
		t.Fatal(err)
	}
	if info := InspectRepo(ctx, noGit, "rubikon02"); info.BackupStatus != types.BackupNoGit {
		t.Fatalf("expected BackupNoGit, got %s", info.BackupStatus)
	}

	// 2. Local only (no remote)
	localOnly := filepath.Join(tmp, "local-only")
	if err := os.MkdirAll(localOnly, 0o755); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, localOnly, "init", "-b", "main")
	if err := os.WriteFile(filepath.Join(localOnly, "a.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, localOnly, "add", "-A")
	runTestGit(t, localOnly, "commit", "-m", "init")
	if info := InspectRepo(ctx, localOnly, "rubikon02"); info.BackupStatus != types.BackupLocalOnly {
		t.Fatalf("expected BackupLocalOnly, got %s", info.BackupStatus)
	}

	// 3. Bare remote + cloned working repo
	bare := filepath.Join(tmp, "remote.git")
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, bare, "init", "--bare")

	work := filepath.Join(tmp, "work")
	runTestGit(t, tmp, "clone", bare, work)
	runTestGit(t, work, "checkout", "-b", "1-możliwość-rejestracji-na-wydarzenia")
	if err := os.WriteFile(filepath.Join(work, "readme.md"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, work, "add", "-A")
	runTestGit(t, work, "commit", "-m", "first")
	runTestGit(t, work, "push", "-u", "origin", "1-możliwość-rejestracji-na-wydarzenia")

	// Should be fully backed up and preserve UTF-8 Polish branch name
	info := InspectRepo(ctx, work, "rubikon02")
	if info.BackupStatus != types.BackupBackedUp {
		t.Fatalf("expected BackupBackedUp, got %s (issues=%v)", info.BackupStatus, info.BackupIssues)
	}
	if info.CurrentBranch != "1-możliwość-rejestracji-na-wydarzenia" {
		t.Fatalf("Polish branch name corrupted: %q", info.CurrentBranch)
	}

	// Hidden stash must fail backup check even when working tree is clean!
	if err := os.WriteFile(filepath.Join(work, "readme.md"), []byte("wip"), 0o644); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, work, "stash", "push", "-m", "wip")
	info = InspectRepo(ctx, work, "rubikon02")
	if info.BackupStatus != types.BackupNeedsPush || info.StashCount != 1 {
		t.Fatalf("expected BackupNeedsPush with 1 stash, got %s stashes=%d", info.BackupStatus, info.StashCount)
	}
	runTestGit(t, work, "stash", "drop")

	// Unpushed commit on a DIFFERENT branch must still flag BackupNeedsPush!
	runTestGit(t, work, "checkout", "-b", "side-branch")
	if err := os.WriteFile(filepath.Join(work, "side.txt"), []byte("side"), 0o644); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, work, "add", "-A")
	runTestGit(t, work, "commit", "-m", "side unpushed")
	runTestGit(t, work, "checkout", "1-możliwość-rejestracji-na-wydarzenia")
	info = InspectRepo(ctx, work, "rubikon02")
	if info.BackupStatus != types.BackupNeedsPush || info.TotalUnpushedCommits != 1 {
		t.Fatalf("expected BackupNeedsPush with 1 unpushed on side-branch, got %s unpushed=%d", info.BackupStatus, info.TotalUnpushedCommits)
	}

	// Remote newer commit on another branch (simulated via a second clone pushing to origin/master)
	work2 := filepath.Join(tmp, "work2")
	runTestGit(t, tmp, "clone", bare, work2)
	runTestGit(t, work2, "checkout", "-b", "master")
	if err := os.WriteFile(filepath.Join(work2, "other.txt"), []byte("newer"), 0o644); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond) // ensure strictly newer RFC3339 second timestamp
	runTestGit(t, work2, "add", "-A")
	runTestGit(t, work2, "commit", "-m", "remote newer commit")
	runTestGit(t, work2, "push", "-u", "origin", "master")

	fetched, err := FetchSingle(ctx, work, "rubikon02")
	if err != nil {
		t.Fatalf("FetchSingle failed: %v", err)
	}
	if fetched.ActivityState != types.ActivityRemoteNewer {
		t.Fatalf("expected ActivityRemoteNewer, got %s (local=%s remote=%s)", fetched.ActivityState, fetched.LocalLastDate, fetched.RemoteLatestDate)
	}

	// Clean repo GetWorkingChanges must return non-nil slice so JSON serializes as [] instead of null
	changes, err := GetWorkingChanges(ctx, work)
	if err != nil {
		t.Fatalf("GetWorkingChanges failed: %v", err)
	}
	if changes == nil || len(changes) != 0 {
		t.Fatalf("expected non-nil empty changes slice, got %#v", changes)
	}
	rawJSON, err := json.Marshal(changes)
	if err != nil || string(rawJSON) != "[]" {
		t.Fatalf("expected JSON [], got %q err=%v", string(rawJSON), err)
	}
}
