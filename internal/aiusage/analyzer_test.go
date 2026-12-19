package aiusage

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dev-dashboard/internal/types"

	_ "modernc.org/sqlite"
)

func TestParseModelAndCost(t *testing.T) {
	cases := []struct {
		raw       string
		family    string
		effort    string
		inRate    float64
		cacheRate float64
		outRate   float64
	}{
		{"gemini-4-carbon-high", "Gemini 4 Carbon", "high", 4.0, 0.20, 20.0},
		{"gemini-4-neon-xhigh", "Gemini 4 Neon", "xhigh", 3.0, 0.15, 15.0},
		{"gemini-4-hydrogen-medium", "Gemini 4 Hydrogen", "medium", 1.5, 0.075, 7.5},
		{"gemini-4-helium-low", "Gemini 4 Helium", "low", 1.0, 0.05, 5.0},
		{"gemini-3.8-flash-high", "Gemini 3.8 Flash", "high", 0.5, 0.025, 3.0},
		{"gemini-2.5-pro", "Gemini 2.5 Pro", "default", 1.25, 0.125, 10.0},
	}

	for _, tc := range cases {
		r := ParseModel(tc.raw)
		if r.Family != tc.family || r.Effort != tc.effort {
			t.Errorf("ParseModel(%q) got (%q, %q), want (%q, %q)", tc.raw, r.Family, r.Effort, tc.family, tc.effort)
		}
		if r.InputRatePerM != tc.inRate || r.CacheRatePerM != tc.cacheRate || r.OutputRatePerM != tc.outRate {
			t.Errorf("ParseModel(%q) rates = (%v,%v,%v), want (%v,%v,%v)",
				tc.raw, r.InputRatePerM, r.CacheRatePerM, r.OutputRatePerM, tc.inRate, tc.cacheRate, tc.outRate)
		}
	}

	// 1M fresh input + 10M cache + 100k output on Neon -> 3.0 + 1.5 + 1.5 = $6.00
	cost := EstimateCostUSD("gemini-4-neon-high", 1_000_000, 10_000_000, 100_000)
	if math.Abs(cost-6.0) > 1e-6 {
		t.Fatalf("EstimateCostUSD got %.6f, want 6.0", cost)
	}
}

func TestEmptyReportHasNoNilSlices(t *testing.T) {
	rep := BuildReport(nil, ReportOptions{
		Days:            30,
		SourceFilter:    "all",
		PlanPreset:      "pro",
		Budget5hUSD:     15,
		BudgetWeeklyUSD: 60,
	})
	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatalf("marshal empty report: %v", err)
	}
	s := string(raw)
	for _, field := range []string{
		`"projects":null`,
		`"models":null`,
		`"daily":null`,
		`"windows5h":null`,
		`"weeks":null`,
		`"topConversations":null`,
		`"recommendations":null`,
		`"modelOptions":null`,
		`"topDrivers":null`,
	} {
		if strings.Contains(s, field) {
			t.Errorf("empty AIUsageReport serialized nil slice: %s", field)
		}
	}
}

func TestCollectAndAnalyzeSynthetic(t *testing.T) {
	tmpHome := t.TempDir()
	agDir := filepath.Join(tmpHome, "antigravity")
	if err := os.MkdirAll(filepath.Join(agDir, "brain"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Create real SQLite conversation_summaries.db inside t.TempDir()
	dbPath := filepath.Join(agDir, "conversation_summaries.db")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	_, err = db.Exec(`
		CREATE TABLE conversation_summaries (
			conversation_id TEXT PRIMARY KEY,
			title TEXT,
			workspace_uris TEXT,
			project_id TEXT,
			parent_conversation_id TEXT
		);
	`)
	if err != nil {
		t.Fatalf("create table: %v", err)
	}

	alphaPath := `C:\dev\alpha`
	betaPath := `C:\dev\beta`
	gammaPath := `C:\dev\gamma`

	// 1. Direct file URI for alpha
	// 2. Subagent with empty workspace_uris inheriting alpha via parent_conversation_id
	// 3. Worktree URI referencing beta
	_, err = db.Exec(`
		INSERT INTO conversation_summaries (conversation_id, title, workspace_uris, project_id, parent_conversation_id) VALUES
		('conv-alpha', 'Refactor Auth', '["file:///c%3A/dev/alpha"]', 'proj-a', ''),
		('conv-sub',   '',              '[]',                         '',       'conv-alpha'),
		('conv-beta',  'Heavy Burst',   '["file:///c%3A/users/test/.gemini/antigravity/worktrees/beta/feat-1"]', 'proj-b', '');
	`)
	if err != nil {
		t.Fatalf("insert summaries: %v", err)
	}
	_ = db.Close()

	now := time.Date(2026, 12, 19, 15, 0, 0, 0, time.UTC)

	// Write synthetic Antigravity transcripts
	writeTranscript := func(convID string, lines []string) {
		p := filepath.Join(agDir, "brain", convID, ".system_generated", "logs", "transcript.jsonl")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Active 5h window turns on alpha (Hydrogen Medium, 25 turns -> triggers upgrade opportunity)
	var alphaLines []string
	for i := 0; i < 25; i++ {
		ts := now.Add(-4*time.Hour + time.Duration(i*5)*time.Minute).Format(time.RFC3339)
		alphaLines = append(alphaLines, `{"model":"gemini-4-hydrogen-medium","created_at":"`+ts+`","input_tokens":80000,"cache_read_tokens":500000,"output_tokens":6000}`)
	}
	writeTranscript("conv-alpha", alphaLines)

	// Subagent turn 1 hour ago -> should attribute to alpha!
	writeTranscript("conv-sub", []string{
		`{"model":"gemini-4-hydrogen-high","created_at":"` + now.Add(-1*time.Hour).Format(time.RFC3339) + `","input_tokens":100000,"cache_read_tokens":200000,"output_tokens":10000}`,
	})

	// Historical 5h cap burst 30 hours ago on beta (Neon XHigh -> > $15 in one 5h window)
	var betaLines []string
	for i := 0; i < 20; i++ {
		ts := now.Add(-30*time.Hour + time.Duration(i*4)*time.Minute).Format(time.RFC3339)
		betaLines = append(betaLines, `{"model":"gemini-4-neon-xhigh","created_at":"`+ts+`","input_tokens":150000,"cache_read_tokens":400000,"output_tokens":30000}`)
	}
	writeTranscript("conv-beta", betaLines)

	// Write synthetic Gemini CLI session for gamma
	cliDir := filepath.Join(tmpHome, "tmp", "gamma-alias")
	if err := os.MkdirAll(filepath.Join(cliDir, "chats"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cliDir, ".project_root"), []byte(gammaPath+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cliJSON := `{
		"sessionId": "cli-sess-1",
		"startTime": "` + now.Add(-10*24*time.Hour).Format(time.RFC3339) + `",
		"messages": [
			{"type":"user","timestamp":"` + now.Add(-10*24*time.Hour).Format(time.RFC3339) + `","content":"Fix shader compilation"},
			{"type":"gemini","timestamp":"` + now.Add(-10*24*time.Hour+time.Minute).Format(time.RFC3339) + `","model":"gemini-2.5-pro","tokens":{"input":200000,"cached":150000,"output":20000,"thoughts":10000,"tool":0,"total":230000}}
		]
	}`
	if err := os.WriteFile(filepath.Join(cliDir, "chats", "session-1.json"), []byte(cliJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	localProjects := []types.Project{
		{Name: "alpha", Path: alphaPath},
		{Name: "beta", Path: betaPath},
		{Name: "gamma", Path: gammaPath},
	}

	c := NewCollector()
	events, summary, err := c.Collect(context.Background(), tmpHome, localProjects)
	if err != nil {
		t.Fatalf("Collect error: %v", err)
	}
	if len(events) != 47 { // 25 + 1 + 20 + 1
		t.Fatalf("expected 47 events, got %d (%s)", len(events), summary)
	}

	// Verify subagent inherited alpha
	foundSub := false
	for _, ev := range events {
		if ev.ConversationID == "conv-sub" {
			foundSub = true
			if !ev.IsSubagent || ev.ProjectName != "alpha" || !ev.MappedToLocal {
				t.Errorf("subagent attribution wrong: %+v", ev)
			}
		}
	}
	if !foundSub {
		t.Fatal("missing conv-sub event")
	}

	// Verify BuildReport (30 days, all sources)
	rep := BuildReport(events, ReportOptions{
		Days:            30,
		SourceFilter:    "all",
		PlanPreset:      "pro",
		Budget5hUSD:     15.0,
		BudgetWeeklyUSD: 60.0,
		SourcesSummary:  summary,
		Now:             now,
	})

	if rep.TotalConversations != 4 {
		t.Errorf("TotalConversations = %d, want 4", rep.TotalConversations)
	}
	if len(rep.Projects) != 3 {
		t.Errorf("len(Projects) = %d, want 3", len(rep.Projects))
	}
	// Live 5h window should include alpha (25 turns) + subagent (1 turn) = 26 turns
	if rep.Current5h.Turns != 26 {
		t.Errorf("Current5h.Turns = %d, want 26", rep.Current5h.Turns)
	}
	if rep.Current5h.NextDropInMinutes <= 0 || rep.Current5h.NextDropUSD <= 0 {
		t.Errorf("expected positive NextDropInMinutes/NextDropUSD, got %d / %.2f",
			rep.Current5h.NextDropInMinutes, rep.Current5h.NextDropUSD)
	}
	if len(rep.Current5h.TopDrivers) == 0 {
		t.Error("expected Current5h.TopDrivers to be populated")
	}
	// Historical beta burst exceeds $15 cap
	if rep.Capped5hWindows < 1 || rep.Heavy5hWindows < 1 {
		t.Errorf("expected >=1 capped & heavy 5h window, got capped=%d heavy=%d peak5h=%.2f",
			rep.Capped5hWindows, rep.Heavy5hWindows, rep.Peak5hUSD)
	}
	if len(rep.Recommendations) == 0 {
		t.Error("expected at least 1 recommendation")
	}

	// Verify source filter "gemini-cli"
	cliRep := BuildReport(events, ReportOptions{
		Days:         30,
		SourceFilter: "gemini-cli",
		Now:          now,
	})
	if cliRep.TotalTurns != 1 || len(cliRep.Projects) != 1 || cliRep.Projects[0].ProjectName != "gamma" {
		t.Errorf("gemini-cli source filter mismatch: turns=%d projects=%+v", cliRep.TotalTurns, cliRep.Projects)
	}

	// Verify single project summary
	alphaSum := BuildProjectSummary(events, alphaPath)
	if alphaSum.Conversations != 2 || alphaSum.Turns != 26 {
		t.Errorf("BuildProjectSummary(alpha) = %+v, want 2 convs & 26 turns", alphaSum)
	}

	// Verify cache hit on second Collect call returns identical event count
	events2, _, err := c.Collect(context.Background(), tmpHome, localProjects)
	if err != nil || len(events2) != len(events) {
		t.Errorf("second Collect mismatch: err=%v len=%d", err, len(events2))
	}
}

func TestSmokeRealLocalGeminiHome(t *testing.T) {
	home := DefaultGeminiHome()
	if home == "" {
		t.Skip("no user home dir")
	}
	if _, err := os.Stat(filepath.Join(home, "antigravity", "brain")); err != nil {
		t.Skip("~/.gemini/antigravity/brain not present")
	}

	start := time.Now()
	c := NewCollector()
	events, summary, err := c.Collect(context.Background(), home, nil)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Collect real home failed: %v", err)
	}
	if elapsed > 5*time.Second {
		t.Errorf("Collect took too long: %v", elapsed)
	}
	rep := BuildReport(events, ReportOptions{
		Days:            0,
		SourceFilter:    "all",
		PlanPreset:      "pro",
		Budget5hUSD:     15.0,
		BudgetWeeklyUSD: 60.0,
		SourcesSummary:  summary,
	})
	t.Logf("Parsed %s in %v -> %d turns, %d convs, %d 5h windows, est $%.2f, %d recs",
		summary, elapsed, rep.TotalTurns, rep.TotalConversations, rep.Total5hWindows, rep.EstTotalCostUSD, len(rep.Recommendations))
}
