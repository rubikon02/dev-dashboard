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

func runCommitWithDate(t *testing.T, dir, authorName, authorEmail, msg string, when time.Time) {
	t.Helper()
	iso := when.Format(time.RFC3339)
	cmd := exec.Command("git", "-c", "core.quotepath=false", "-C", dir, "commit", "--allow-empty", "-m", msg)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME="+authorName,
		"GIT_AUTHOR_EMAIL="+authorEmail,
		"GIT_COMMITTER_NAME="+authorName,
		"GIT_COMMITTER_EMAIL="+authorEmail,
		"GIT_AUTHOR_DATE="+iso,
		"GIT_COMMITTER_DATE="+iso,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("commit failed: %v\n%s", err, string(out))
	}
}

func TestBuildActivityReportFilteringAndStreaks(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()

	repoA := filepath.Join(tmp, "alpha")
	repoB := filepath.Join(tmp, "beta")
	if err := os.MkdirAll(repoA, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(repoB, 0o755); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, repoA, "init", "-b", "main")
	runTestGit(t, repoB, "init", "-b", "main")

	now := time.Now().Truncate(time.Second)
	yesterday := now.AddDate(0, 0, -1)
	twoDaysAgo := now.AddDate(0, 0, -2)

	// User commits across 3 consecutive days (2 on today, 1 yesterday, 1 two days ago)
	runCommitWithDate(t, repoA, "Krzysztof Wrona", "rubikon02@gmail.com", "a1", twoDaysAgo)
	runCommitWithDate(t, repoA, "Krzysztof Wrona", "rubikon02@gmail.com", "a2", yesterday)
	runCommitWithDate(t, repoA, "Krzysztof Wrona", "rubikon02@gmail.com", "a3", now)
	runCommitWithDate(t, repoB, "Krzysztof Wrona", "rubikon02@gmail.com", "b1", now)

	// External contributor commit that should be excluded when onlyMine=true
	runCommitWithDate(t, repoB, "Other Dev", "other@example.com", "ext", now)

	projects := []types.Project{
		{Name: "alpha", Path: repoA, Git: types.GitInfo{HasGit: true}},
		{Name: "beta", Path: repoB, Git: types.GitInfo{HasGit: true}},
	}
	id := UserIdentity{Name: "Krzysztof Wrona", Email: "rubikon02@gmail.com", GitHubUsername: "rubikon02"}

	mine := BuildActivityReportAt(ctx, projects, 30, true, id, now)
	if mine.TotalCommits != 4 || mine.ActiveDays != 3 {
		t.Fatalf("unexpected mine totals: commits=%d activeDays=%d", mine.TotalCommits, mine.ActiveDays)
	}
	if mine.CurrentStreak != 3 || mine.LongestStreak != 3 {
		t.Fatalf("unexpected streaks: current=%d longest=%d", mine.CurrentStreak, mine.LongestStreak)
	}
	if len(mine.TopProjects) != 2 || mine.TopProjects[0].ProjectName != "alpha" || mine.TopProjects[0].Commits != 3 {
		t.Fatalf("unexpected topProjects: %+v", mine.TopProjects)
	}

	all := BuildActivityReportAt(ctx, projects, 30, false, id, now)
	if all.TotalCommits != 5 {
		t.Fatalf("expected 5 total commits when onlyMine=false, got %d", all.TotalCommits)
	}

	// Empty project list must serialize slices as [] not null
	empty := BuildActivityReportAt(ctx, nil, 7, true, id, now)
	raw, err := json.Marshal(empty)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) == "" || empty.TopProjects == nil || empty.RecentCommits == nil || empty.Daily == nil {
		t.Fatalf("expected non-nil slices on empty report")
	}
}
