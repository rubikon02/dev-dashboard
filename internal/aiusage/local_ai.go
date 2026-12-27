package aiusage

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"dev-dashboard/internal/types"

	_ "modernc.org/sqlite"
)

// DefaultOpenCodeDBPath returns ~/.local/share/opencode/opencode.db.
func DefaultOpenCodeDBPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".local", "share", "opencode", "opencode.db")
}

// CollectLocalAI reads OpenCode (opencode.db) and optional local Claude Code JSONL logs.
// Never fails if stores are missing so it works cleanly on any machine.
func (c *Collector) collectLocalAI(
	ctx context.Context,
	localProjects []types.Project,
) ([]TurnEvent, int) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, 0
	}

	ocCandidates := []string{
		filepath.Join(home, ".local", "share", "opencode", "opencode.db"),
		filepath.Join(home, "Library", "Application Support", "opencode", "opencode.db"),
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdg != "" {
		ocCandidates = append([]string{filepath.Join(xdg, "opencode", "opencode.db")}, ocCandidates...)
	}
	var ocEvents []TurnEvent
	ocSessions := 0
	seenOC := map[string]bool{}
	for _, p := range ocCandidates {
		key := strings.ToLower(filepath.Clean(p))
		if seenOC[key] {
			continue
		}
		seenOC[key] = true
		evs, cnt := collectOpenCodeDB(ctx, p, localProjects)
		ocEvents = append(ocEvents, evs...)
		ocSessions += cnt
	}

	ccCandidates := []string{
		filepath.Join(home, ".claude", "projects"),
	}
	if ccEnv := strings.TrimSpace(os.Getenv("CLAUDE_CONFIG_DIR")); ccEnv != "" {
		ccCandidates = append([]string{filepath.Join(ccEnv, "projects")}, ccCandidates...)
	}
	var ccEvents []TurnEvent
	ccSessions := 0
	seenCC := map[string]bool{}
	for _, p := range ccCandidates {
		key := strings.ToLower(filepath.Clean(p))
		if seenCC[key] {
			continue
		}
		seenCC[key] = true
		evs, cnt := collectLocalClaudeProjects(ctx, p, localProjects)
		ccEvents = append(ccEvents, evs...)
		ccSessions += cnt
	}

	all := make([]TurnEvent, 0, len(ocEvents)+len(ccEvents))
	all = append(all, ocEvents...)
	all = append(all, ccEvents...)
	return all, ocSessions + ccSessions
}

func collectOpenCodeDB(ctx context.Context, dbPath string, localProjects []types.Project) ([]TurnEvent, int) {
	if _, err := os.Stat(dbPath); err != nil {
		return nil, 0
	}
	db, cleanup, err := openReadOnlySQLiteWithWALFallback(dbPath)
	if err != nil {
		return nil, 0
	}
	defer cleanup()

	type ocSession struct {
		id        string
		directory string
		title     string
		modelID   string
		provider  string
	}
	sessions := map[string]ocSession{}
	sRows, err := db.QueryContext(ctx, `SELECT id, directory, title, model FROM session_v2`)
	if err == nil {
		for sRows.Next() {
			var id, dir, title, modelJSON sql.NullString
			if scanErr := sRows.Scan(&id, &dir, &title, &modelJSON); scanErr != nil {
				continue
			}
			var m struct {
				ID         string `json:"id"`
				ProviderID string `json:"providerID"`
			}
			_ = json.Unmarshal([]byte(modelJSON.String), &m)
			sessions[id.String] = ocSession{
				id:        id.String,
				directory: dir.String,
				title:     strings.TrimSpace(title.String),
				modelID:   m.ID,
				provider:  m.ProviderID,
			}
		}
		_ = sRows.Close()
	}

	mRows, err := db.QueryContext(ctx, `SELECT session_id, time_created, data FROM session_message WHERE type = 'assistant'`)
	if err != nil {
		return nil, 0
	}
	defer mRows.Close()

	type msgPayload struct {
		Time struct {
			Created   int64 `json:"created"`
			Completed int64 `json:"completed"`
		} `json:"time"`
		Model struct {
			ID         string `json:"id"`
			ProviderID string `json:"providerID"`
		} `json:"model"`
		Tokens struct {
			Input     int64 `json:"input"`
			Output    int64 `json:"output"`
			Reasoning int64 `json:"reasoning"`
			Cache     struct {
				Read  int64 `json:"read"`
				Write int64 `json:"write"`
			} `json:"cache"`
		} `json:"tokens"`
	}

	var events []TurnEvent
	seenSessions := map[string]bool{}
	for mRows.Next() {
		if ctx.Err() != nil {
			break
		}
		var sessID string
		var timeCreated int64
		var rawData string
		if err := mRows.Scan(&sessID, &timeCreated, &rawData); err != nil {
			continue
		}
		var mp msgPayload
		if err := json.Unmarshal([]byte(rawData), &mp); err != nil {
			continue
		}
		inTok := mp.Tokens.Input
		cacheTok := mp.Tokens.Cache.Read
		outTok := mp.Tokens.Output + mp.Tokens.Reasoning
		if inTok == 0 && cacheTok == 0 && outTok == 0 {
			continue
		}

		sess := sessions[sessID]
		modelID := strings.TrimSpace(mp.Model.ID)
		if modelID == "" {
			modelID = sess.modelID
		}
		if modelID == "" {
			modelID = "qwen3-coder-30b"
		}
		provider := strings.TrimSpace(mp.Model.ProviderID)
		if provider == "" {
			provider = sess.provider
		}
		if provider == "" {
			provider = "opencode"
		}

		tsMs := mp.Time.Created
		if tsMs <= 0 {
			tsMs = timeCreated
		}
		ts := time.UnixMilli(tsMs)
		if tsMs < 1e12 && tsMs > 0 {
			ts = time.Unix(tsMs, 0)
		}

		projName := "OpenCode"
		projPath := ""
		mapped := false
		if sess.directory != "" {
			clean := filepath.Clean(filepath.FromSlash(sess.directory))
			if lp := matchLocalProjectPath(clean, localProjects); lp != nil {
				projName = lp.Name
				projPath = lp.Path
				mapped = true
			} else if base := filepath.Base(clean); base != "" && base != "." && base != `\` {
				projName = base
				projPath = clean
			}
		}

		title := sess.title
		if title == "" {
			title = "OpenCode " + shortID(sessID)
		}

		seenSessions[sessID] = true
		events = append(events, TurnEvent{
			Timestamp:       ts,
			ConversationID:  "oc:" + sessID,
			Title:           title,
			ProjectName:     projName,
			ProjectPath:     projPath,
			MappedToLocal:   mapped,
			Source:          "local-ai",
			LocalProvider:   provider,
			ModelID:         modelID,
			InputTokens:     inTok,
			CacheReadTokens: cacheTok,
			OutputTokens:    outTok,
			ThoughtTokens:   mp.Tokens.Reasoning,
		})
	}

	return events, len(seenSessions)
}

func collectLocalClaudeProjects(ctx context.Context, rootDir string, localProjects []types.Project) ([]TurnEvent, int) {
	if _, err := os.Stat(rootDir); err != nil {
		return nil, 0
	}
	var events []TurnEvent
	seen := map[string]bool{}

	_ = filepath.WalkDir(rootDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || ctx.Err() != nil {
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(d.Name()), ".jsonl") {
			return nil
		}
		f, err := os.Open(path)
		if err != nil {
			return nil
		}
		defer f.Close()

		sessID := strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		for sc.Scan() {
			line := sc.Text()
			if !strings.Contains(line, `"usage"`) {
				continue
			}
			var rec struct {
				Timestamp string `json:"timestamp"`
				CWD       string `json:"cwd"`
				Message   struct {
					Model string `json:"model"`
					Usage *struct {
						InputTokens          int64 `json:"input_tokens"`
						OutputTokens         int64 `json:"output_tokens"`
						CacheReadInputTokens int64 `json:"cache_read_input_tokens"`
					} `json:"usage"`
				} `json:"message"`
			}
			if json.Unmarshal([]byte(line), &rec) != nil || rec.Message.Usage == nil {
				continue
			}
			mLow := strings.ToLower(rec.Message.Model)
			// Only count local-ai-stack models routed through claude-local.ps1
			if !strings.Contains(mLow, "qwen") && !strings.Contains(mLow, "gemma") && !strings.Contains(mLow, "deepseek") && !strings.Contains(mLow, "llama") {
				continue
			}
			u := rec.Message.Usage
			if u.InputTokens == 0 && u.OutputTokens == 0 && u.CacheReadInputTokens == 0 {
				continue
			}
			ts, err := time.Parse(time.RFC3339, rec.Timestamp)
			if err != nil {
				continue
			}
			projName := "Claude Local"
			projPath := ""
			mapped := false
			if rec.CWD != "" {
				if lp := matchLocalProjectPath(filepath.Clean(rec.CWD), localProjects); lp != nil {
					projName = lp.Name
					projPath = lp.Path
					mapped = true
				} else {
					projName = filepath.Base(filepath.Clean(rec.CWD))
				}
			}
			seen[sessID] = true
			events = append(events, TurnEvent{
				Timestamp:       ts,
				ConversationID:  "cc-local:" + sessID,
				Title:           "Claude Local " + shortID(sessID),
				ProjectName:     projName,
				ProjectPath:     projPath,
				MappedToLocal:   mapped,
				Source:          "local-ai",
				LocalProvider:   "claude-local",
				ModelID:         rec.Message.Model,
				InputTokens:     u.InputTokens,
				CacheReadTokens: u.CacheReadInputTokens,
				OutputTokens:    u.OutputTokens,
			})
		}
		return nil
	})
	return events, len(seen)
}

func openReadOnlySQLiteWithWALFallback(dbPath string) (*sql.DB, func(), error) {
	dsn := "file:" + filepath.ToSlash(dbPath) + "?mode=ro&_pragma=busy_timeout(500)"
	db, err := sql.Open("sqlite", dsn)
	if err == nil {
		if pingErr := db.Ping(); pingErr == nil {
			return db, func() { _ = db.Close() }, nil
		}
		_ = db.Close()
	}

	tmpDir, tmpErr := os.MkdirTemp("", "devdash-ocdb-*")
	if tmpErr != nil {
		return nil, func() {}, err
	}
	dst := filepath.Join(tmpDir, "opencode.db")
	if cpErr := copyFile(dbPath, dst); cpErr != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, func() {}, cpErr
	}
	_ = copyFile(dbPath+"-wal", dst+"-wal")
	_ = copyFile(dbPath+"-shm", dst+"-shm")
	db2, err2 := sql.Open("sqlite", "file:"+filepath.ToSlash(dst)+"?mode=ro")
	if err2 != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, func() {}, err2
	}
	return db2, func() {
		_ = db2.Close()
		_ = os.RemoveAll(tmpDir)
	}, nil
}
