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
		{"gemini-4-hydrogen-tiered-high", "Gemini 4 Hydrogen", "high", 1.5, 0.075, 7.5},
		{"gemini-4-helium-low", "Gemini 4 Helium", "low", 1.0, 0.05, 5.0},
		{"gemini-3.8-flash-high", "Gemini 3.8 Flash", "high", 0.75, 0.075, 3.75},
		{"gemini-2.5-pro", "Gemini 2.5 Pro", "default", 1.25, 0.125, 10.0},
		{"system-compaction", "Context Compaction", "default", 0.75, 0.075, 3.75},
		{"qwen4-35b", "Qwen4 35B (Local)", "default", 0.80, 0.08, 3.20},
		{"qwen3-coder-30b", "Qwen3 Coder 30B (Local)", "default", 0.60, 0.06, 2.40},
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
		Budget5hUSD:     25,
		BudgetWeeklyUSD: 160,
	})
	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatalf("marshal empty report: %v", err)
	}
	s := string(raw)
	for _, field := range []string{
		`"projects":null`,
		`"models":null`,
		`"modelFamilies":null`,
		`"plannerModels":null`,
		`"executorModels":null`,
		`"plannerBreakdown":null`,
		`"executorBreakdown":null`,
		`"sources":null`,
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

	_, err = db.Exec(`
		INSERT INTO conversation_summaries (conversation_id, title, workspace_uris, project_id, parent_conversation_id) VALUES
		('conv-orch', 'Plan Feature', '["file:///c%3A/dev/alpha"]', 'proj-a', ''),
		('conv-sub',  '',             '[]',                         '',       'conv-orch'),
		('conv-beta', 'Heavy Burst',  '["file:///c%3A/users/test/.gemini/antigravity/worktrees/beta/feat-1"]', 'proj-b', '');
	`)
	if err != nil {
		t.Fatalf("insert summaries: %v", err)
	}
	_ = db.Close()

	now := time.Date(2026, 12, 27, 1, 0, 0, 0, time.UTC)

	writeTranscript := func(convID string, lines []string) {
		p := filepath.Join(agDir, "brain", convID, ".system_generated", "logs", "transcript.jsonl")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Orchestrator conversation: Neon High planner + Helium High executor + CHECKPOINT compaction
	var orchLines []string
	orchLines = append(orchLines, `{"type":"PLANNER_RESPONSE","model":"gemini-4-neon-high","created_at":"`+now.Add(-20*time.Minute).Format(time.RFC3339)+`","input_tokens":100000,"cache_read_tokens":200000,"output_tokens":5000,"tool_calls":[{"name":"exit_plan_mode"}]}`)
	for i := 0; i < 10; i++ {
		ts := now.Add(-15*time.Minute + time.Duration(i)*time.Minute).Format(time.RFC3339)
		orchLines = append(orchLines, `{"type":"PLANNER_RESPONSE","model":"gemini-helium-high","created_at":"`+ts+`","input_tokens":80000,"cache_read_tokens":400000,"output_tokens":6000}`)
	}
	orchLines = append(orchLines, `{"type":"CHECKPOINT","model":"","created_at":"`+now.Add(-2*time.Minute).Format(time.RFC3339)+`","input_tokens":500000,"cache_read_tokens":0,"output_tokens":4000}`)
	writeTranscript("conv-orch", orchLines)

	// Subagent turn inheriting alpha
	writeTranscript("conv-sub", []string{
		`{"type":"PLANNER_RESPONSE","model":"gemini-4-hydrogen-tiered-high","created_at":"` + now.Add(-10*time.Minute).Format(time.RFC3339) + `","input_tokens":100000,"cache_read_tokens":200000,"output_tokens":10000}`,
	})

	// Expired cycle 7 hours ago on beta (should NOT be counted in active 5h cycle!)
	writeTranscript("conv-beta", []string{
		`{"type":"PLANNER_RESPONSE","model":"gemini-4-neon-xhigh","created_at":"` + now.Add(-7*time.Hour).Format(time.RFC3339) + `","input_tokens":150000,"cache_read_tokens":400000,"output_tokens":30000}`,
	})

	localProjects := []types.Project{
		{Name: "alpha", Path: alphaPath},
		{Name: "beta", Path: betaPath},
	}

	c := NewCollector()
	events, _, err := c.CollectAntigravityOnly(context.Background(), tmpHome, localProjects)
	if err != nil {
		t.Fatalf("Collect error: %v", err)
	}
	if len(events) != 14 {
		t.Fatalf("expected 14 events, got %d", len(events))
	}

	// Verify CHECKPOINT resolved to system-compaction (no empty model)
	foundCompaction := false
	for _, ev := range events {
		if ev.ModelID == "" {
			t.Errorf("unexpected empty ModelID: %+v", ev)
		}
		if ev.ModelID == "system-compaction" {
			foundCompaction = true
		}
	}
	if !foundCompaction {
		t.Error("expected CHECKPOINT turn to map to system-compaction")
	}

	// Synthetic OpenCode local AI turn
	ocDB := filepath.Join(t.TempDir(), "opencode.db")
	odb, err := sql.Open("sqlite", "file:"+filepath.ToSlash(ocDB))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = odb.Exec(`CREATE TABLE session_v2 (id TEXT, directory TEXT, title TEXT, model TEXT);`)
	_, _ = odb.Exec(`CREATE TABLE session_message (session_id TEXT, type TEXT, time_created INTEGER, data TEXT);`)
	_, _ = odb.Exec(`INSERT INTO session_v2 VALUES ('ses-1', 'C:/dev/alpha', 'Local Review', '{"id":"qwen4-35b","providerID":"local-ai"}');`)
	msgJSON := `{"time":{"created":` + strings.TrimSpace(`1798329000000`) + `},"model":{"id":"qwen4-35b","providerID":"local-ai"},"tokens":{"input":100000,"output":10000,"reasoning":0,"cache":{"read":500000,"write":0}}}`
	_, _ = odb.Exec(`INSERT INTO session_message VALUES ('ses-1', 'assistant', 1798329000000, ?);`, msgJSON)
	_ = odb.Close()

	ocEvents, ocCount := collectOpenCodeDB(context.Background(), ocDB, localProjects)
	if ocCount != 1 || len(ocEvents) != 1 {
		t.Fatalf("expected 1 opencode event, got count=%d len=%d", ocCount, len(ocEvents))
	}
	ocEvents[0].Timestamp = now.Add(-5 * time.Minute)
	all := append(events, ocEvents...)

	rep := BuildReport(all, ReportOptions{
		Days:              30,
		SourceFilter:      "all",
		PlanPreset:        "pro",
		Budget5hUSD:       25.0,
		BudgetWeeklyUSD:   160.0,
		SubLabel:          "Google AI Pro (Student)",
		SubPrice:          23.99,
		SubCurrency:       "PLN",
		ExchangeRateToUSD: 4.0,
		Now:               now,
	})

	// Active 5h cycle should ONLY include the 13 recent cloud turns (NOT the expired 7h-ago beta turn, NOT local AI)
	if rep.Current5h.Turns != 13 {
		t.Errorf("Current5h.Turns = %d, want 13", rep.Current5h.Turns)
	}
	if rep.Current5h.ResetInMinutes <= 0 {
		t.Errorf("expected positive ResetInMinutes, got %d", rep.Current5h.ResetInMinutes)
	}

	// Orchestrator stats populated with positive savings
	if rep.Orchestrator.Conversations != 1 || rep.Orchestrator.PlannerTurns != 1 || rep.Orchestrator.ExecutorTurns != 10 {
		t.Errorf("unexpected Orchestrator stats: %+v", rep.Orchestrator)
	}
	if rep.Orchestrator.EstimatedSavedUSD <= 0 {
		t.Errorf("expected positive Orchestrator savings, got %.2f", rep.Orchestrator.EstimatedSavedUSD)
	}
	if len(rep.Orchestrator.PlannerBreakdown) == 0 || len(rep.Orchestrator.ExecutorBreakdown) == 0 {
		t.Errorf("expected non-empty Orchestrator breakdowns: planner=%v executor=%v",
			rep.Orchestrator.PlannerBreakdown, rep.Orchestrator.ExecutorBreakdown)
	}

	// Local AI summary populated & separate from cloud quota
	if rep.LocalAI.Turns != 1 || rep.LocalAI.CloudEquivalentUSD <= 0 {
		t.Errorf("unexpected LocalAI summary: %+v", rep.LocalAI)
	}

	// ModelFamilies groups Neon XHigh + Neon High under "Gemini 4 Neon"
	foundNeon := false
	for _, f := range rep.ModelFamilies {
		if f.Family == "Gemini 4 Neon" {
			foundNeon = true
			if len(f.Efforts) != 2 {
				t.Errorf("expected 2 Neon efforts (xhigh, high), got %d: %+v", len(f.Efforts), f.Efforts)
			}
		}
	}
	if !foundNeon {
		t.Error("expected Gemini 4 Neon family group")
	}

	// ROI multiplier > 0
	if rep.ROI.ValueMultiplier <= 0 || rep.ROI.CombinedMultiplier < rep.ROI.ValueMultiplier {
		t.Errorf("unexpected ROI: %+v", rep.ROI)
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
		Days:              30,
		SourceFilter:      "all",
		PlanPreset:        "pro",
		Budget5hUSD:       25.0,
		BudgetWeeklyUSD:   160.0,
		SubLabel:          "Google AI Pro (Student)",
		SubPrice:          23.99,
		SubCurrency:       "PLN",
		ExchangeRateToUSD: 4.0,
	})
	t.Logf("Parsed %s in %v -> %d turns, 5h=$%.2f/$%.2f (reset %dm), wk=$%.2f/$%.2f, orch=%d convs ($%.2f saved), local=%d turns ($%.2f saved), ROI=%.1fx",
		summary, elapsed, rep.TotalTurns, rep.Current5h.EstCostUSD, rep.Budget5hUSD, rep.Current5h.ResetInMinutes,
		rep.CurrentWeek.EstCostUSD, rep.BudgetWeeklyUSD, rep.Orchestrator.Conversations, rep.Orchestrator.EstimatedSavedUSD,
		rep.LocalAI.Turns, rep.LocalAI.CloudEquivalentUSD, rep.ROI.ValueMultiplier)
}

func TestTranscriptProjectInferenceAndGeneralChat(t *testing.T) {
	tmpHome := t.TempDir()
	agDir := filepath.Join(tmpHome, "antigravity")
	if err := os.MkdirAll(filepath.Join(agDir, "brain"), 0o755); err != nil {
		t.Fatal(err)
	}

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
			parent_conversation_id TEXT,
			spawner_conversation_id TEXT
		);
	`)
	if err != nil {
		t.Fatalf("create table: %v", err)
	}

	// Ensure outside-of-project NEVER cross-contaminates via projectIDToPath
	_, err = db.Exec(`INSERT INTO conversation_summaries VALUES ('c-ws', 'Has WS', '["file:///C:/dev/alpha"]', 'outside-of-project', '', '')`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO conversation_summaries VALUES ('c-inf', 'Local AI Setup', '', 'outside-of-project', '', '')`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO conversation_summaries VALUES ('c-gen', 'GPU Advice', '', 'outside-of-project', '', '')`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO conversation_summaries VALUES ('c-tie', 'Mention Two', '', 'outside-of-project', '', '')`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO conversation_summaries VALUES ('c-bnd', 'Boundary Check', '', 'outside-of-project', '', '')`)
	if err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	writeTranscript := func(id, content string) {
		dir := filepath.Join(agDir, "brain", id, ".system_generated", "logs")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "transcript.jsonl"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	turnLine := `{"type":"ASSISTANT","model":"gemini-4-helium-high","created_at":"2026-12-27T10:00:00Z","input_tokens":1000,"cache_read_tokens":500,"output_tokens":200}` + "\n"
	writeTranscript("c-ws", turnLine)
	writeTranscript("c-inf",
		`{"type":"TOOL","text":"reading C:\\dev\\local-ai-stack\\docker-compose.yml"}`+"\n"+
			`{"type":"TOOL","text":"editing C:/dev/local-ai-stack/config/llama-swap.yaml"}`+"\n"+
			turnLine)
	writeTranscript("c-gen",
		`{"type":"USER","text":"What GPU should I buy for 1080p gaming?"}`+"\n"+
			turnLine)
	writeTranscript("c-tie",
		`{"type":"TOOL","text":"checked C:\\dev\\alpha\\README.md"}`+"\n"+
			`{"type":"TOOL","text":"checked C:\\dev\\local-ai-stack\\README.md"}`+"\n"+
			turnLine)
	writeTranscript("c-bnd",
		`{"type":"TOOL","text":"reading C:\\dev\\alpha-other\\main.go"}`+"\n"+
			`{"type":"TOOL","text":"editing C:\\dev\\alpha-other\\util.go"}`+"\n"+
			turnLine)

	localProjects := []types.Project{
		{Name: "alpha", Path: `C:\dev\alpha`},
		{Name: "local-ai-stack", Path: `C:\dev\local-ai-stack`},
	}

	col := NewCollector()
	events, _, err := col.CollectAntigravityOnly(context.Background(), tmpHome, localProjects)
	if err != nil {
		t.Fatalf("CollectAntigravityOnly failed: %v", err)
	}

	got := map[string]TurnEvent{}
	for _, ev := range events {
		got[ev.ConversationID] = ev
	}

	if ev := got["c-inf"]; ev.ProjectName != "local-ai-stack" || !ev.MappedToLocal {
		t.Errorf("c-inf expected local-ai-stack (mapped=true), got %q (path=%q, mapped=%v)", ev.ProjectName, ev.ProjectPath, ev.MappedToLocal)
	}
	if ev := got["c-gen"]; ev.ProjectName != "General Chat" || ev.MappedToLocal || ev.ProjectPath != "" {
		t.Errorf("c-gen expected General Chat (mapped=false), got %q (path=%q, mapped=%v)", ev.ProjectName, ev.ProjectPath, ev.MappedToLocal)
	}
	if ev := got["c-tie"]; ev.ProjectName != "General Chat" || ev.MappedToLocal {
		t.Errorf("c-tie expected General Chat (tie), got %q (mapped=%v)", ev.ProjectName, ev.MappedToLocal)
	}
	if ev := got["c-bnd"]; ev.ProjectName != "General Chat" || ev.MappedToLocal {
		t.Errorf("c-bnd expected General Chat (boundary check), got %q (mapped=%v)", ev.ProjectName, ev.MappedToLocal)
	}
}
