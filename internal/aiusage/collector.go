package aiusage

import (
	"bufio"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"dev-dashboard/internal/config"
	"dev-dashboard/internal/types"

	_ "modernc.org/sqlite"
)

// TurnEvent represents a single model turn parsed from Antigravity or Gemini CLI logs.
type TurnEvent struct {
	Timestamp       time.Time
	ConversationID  string
	Title           string
	ProjectName     string
	ProjectPath     string
	MappedToLocal   bool
	Source          string // "antigravity" | "gemini-cli"
	ModelID         string
	InputTokens     int64
	CacheReadTokens int64
	OutputTokens    int64
	ThoughtTokens   int64
	IsSubagent      bool
}

type cachedTranscript struct {
	modTimeUnix int64
	sizeBytes   int64
	turns       []rawTurn
}

type rawTurn struct {
	timestamp       time.Time
	modelID         string
	inputTokens     int64
	cacheReadTokens int64
	outputTokens    int64
	thoughtTokens   int64
}

type convMeta struct {
	id         string
	title      string
	workspaces []string
	projectID  string
	parentID   string
}

// Collector parses and caches Antigravity and Gemini CLI token logs cleanly in read-only mode.
type Collector struct {
	mu    sync.RWMutex
	cache map[string]cachedTranscript
}

// NewCollector creates a Collector with an in-memory file parse cache.
func NewCollector() *Collector {
	return &Collector{
		cache: map[string]cachedTranscript{},
	}
}

// DefaultGeminiHome returns ~/.gemini on the current user profile.
func DefaultGeminiHome() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".gemini")
}

// Collect reads all local Antigravity transcripts + SQLite metadata and Gemini CLI sessions.
func (c *Collector) Collect(
	ctx context.Context,
	geminiHome string,
	localProjects []types.Project,
) ([]TurnEvent, string, error) {
	if strings.TrimSpace(geminiHome) == "" {
		return []TurnEvent{}, "No ~/.gemini directory", nil
	}

	agEvents, agCount := c.collectAntigravity(ctx, filepath.Join(geminiHome, "antigravity"), localProjects)
	cliEvents, cliCount := c.collectGeminiCLI(ctx, geminiHome, localProjects)

	all := make([]TurnEvent, 0, len(agEvents)+len(cliEvents))
	all = append(all, agEvents...)
	all = append(all, cliEvents...)

	sort.Slice(all, func(i, j int) bool {
		return all[i].Timestamp.Before(all[j].Timestamp)
	})

	summary := fmt.Sprintf("Antigravity (%d transcripts) + Gemini CLI (%d sessions)", agCount, cliCount)
	return all, summary, nil
}

func (c *Collector) collectAntigravity(
	ctx context.Context,
	agDir string,
	localProjects []types.Project,
) ([]TurnEvent, int) {
	brainDir := filepath.Join(agDir, "brain")
	entries, err := os.ReadDir(brainDir)
	if err != nil {
		return nil, 0
	}

	metaMap := loadAntigravityMetadata(filepath.Join(agDir, "conversation_summaries.db"))

	// Build project_id -> workspace URI lookup so worktree or unannotated sibling conversations inherit workspace
	projectIDToPath := map[string]string{}
	for _, m := range metaMap {
		if m.projectID == "" {
			continue
		}
		for _, u := range m.workspaces {
			if p := decodeFileURI(u); p != "" && !isWorktreePath(p) {
				projectIDToPath[m.projectID] = p
				break
			}
		}
	}

	type job struct {
		convID string
		path   string
	}
	var jobs []job
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		tp := filepath.Join(brainDir, e.Name(), ".system_generated", "logs", "transcript.jsonl")
		if info, err := os.Stat(tp); err == nil && !info.IsDir() {
			jobs = append(jobs, job{convID: e.Name(), path: tp})
		}
	}

	perJob := make([][]TurnEvent, len(jobs))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup

	for i, j := range jobs {
		idx := i
		item := j
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() {
				<-sem
				wg.Done()
			}()
			if ctx.Err() != nil {
				return
			}
			turns := c.parseTranscriptCached(item.path)
			if len(turns) == 0 {
				return
			}
			meta := metaMap[item.convID]
			title := strings.TrimSpace(meta.title)
			isSubagent := strings.TrimSpace(meta.parentID) != ""
			if title == "" {
				if isSubagent {
					if parentMeta, ok := metaMap[meta.parentID]; ok && strings.TrimSpace(parentMeta.title) != "" {
						title = parentMeta.title + " (subagent)"
					} else {
						title = "Subagent " + shortID(item.convID)
					}
				} else {
					title = "Conversation " + shortID(item.convID)
				}
			}

			projName, projPath, mapped := resolveAntigravityProject(item.convID, metaMap, projectIDToPath, localProjects)
			evs := make([]TurnEvent, 0, len(turns))
			for _, t := range turns {
				evs = append(evs, TurnEvent{
					Timestamp:       t.timestamp,
					ConversationID:  item.convID,
					Title:           title,
					ProjectName:     projName,
					ProjectPath:     projPath,
					MappedToLocal:   mapped,
					Source:          "antigravity",
					ModelID:         t.modelID,
					InputTokens:     t.inputTokens,
					CacheReadTokens: t.cacheReadTokens,
					OutputTokens:    t.outputTokens,
					ThoughtTokens:   t.thoughtTokens,
					IsSubagent:      isSubagent,
				})
			}
			perJob[idx] = evs
		}()
	}
	wg.Wait()

	var all []TurnEvent
	transcriptsWithTokens := 0
	for _, list := range perJob {
		if len(list) > 0 {
			transcriptsWithTokens++
			all = append(all, list...)
		}
	}
	return all, transcriptsWithTokens
}

func (c *Collector) parseTranscriptCached(filePath string) []rawTurn {
	info, err := os.Stat(filePath)
	if err != nil {
		return nil
	}
	modUnix := info.ModTime().UnixNano()
	sz := info.Size()

	c.mu.RLock()
	cached, ok := c.cache[filePath]
	c.mu.RUnlock()
	if ok && cached.modTimeUnix == modUnix && cached.sizeBytes == sz {
		return cached.turns
	}

	f, err := os.Open(filePath)
	if err != nil {
		return nil
	}
	defer f.Close()

	var turns []rawTurn
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)

	type linePayload struct {
		Model           string `json:"model"`
		CreatedAt       string `json:"created_at"`
		InputTokens     int64  `json:"input_tokens"`
		CacheReadTokens int64  `json:"cache_read_tokens"`
		OutputTokens    int64  `json:"output_tokens"`
	}

	for sc.Scan() {
		line := sc.Text()
		if !strings.Contains(line, `"input_tokens"`) && !strings.Contains(line, `"output_tokens"`) {
			continue
		}
		var lp linePayload
		if err := json.Unmarshal([]byte(line), &lp); err != nil {
			continue
		}
		if lp.InputTokens == 0 && lp.CacheReadTokens == 0 && lp.OutputTokens == 0 {
			continue
		}
		ts, err := time.Parse(time.RFC3339, lp.CreatedAt)
		if err != nil {
			ts = info.ModTime()
		}
		turns = append(turns, rawTurn{
			timestamp:       ts,
			modelID:         lp.Model,
			inputTokens:     lp.InputTokens,
			cacheReadTokens: lp.CacheReadTokens,
			outputTokens:    lp.OutputTokens,
		})
	}

	c.mu.Lock()
	c.cache[filePath] = cachedTranscript{
		modTimeUnix: modUnix,
		sizeBytes:   sz,
		turns:       turns,
	}
	c.mu.Unlock()
	return turns
}

func loadAntigravityMetadata(dbPath string) map[string]convMeta {
	out := map[string]convMeta{}
	if _, err := os.Stat(dbPath); err != nil {
		return out
	}

	rows, cleanup, err := querySummariesRO(dbPath)
	if err != nil {
		// Copy to temp dir to avoid SQLite WAL lock contention with running Antigravity
		tmpDir, tmpErr := os.MkdirTemp("", "devdash-agdb-*")
		if tmpErr != nil {
			return out
		}
		defer os.RemoveAll(tmpDir)
		dst := filepath.Join(tmpDir, "summaries.db")
		if copyFile(dbPath, dst) != nil {
			return out
		}
		_ = copyFile(dbPath+"-wal", dst+"-wal")
		_ = copyFile(dbPath+"-shm", dst+"-shm")
		rows, cleanup, err = querySummariesRO(dst)
		if err != nil {
			return out
		}
	}
	defer cleanup()

	for rows.Next() {
		var id, title, wsJSON, projID, parentID string
		if err := rows.Scan(&id, &title, &wsJSON, &projID, &parentID); err != nil {
			continue
		}
		var ws []string
		_ = json.Unmarshal([]byte(wsJSON), &ws)
		out[id] = convMeta{
			id:         id,
			title:      title,
			workspaces: ws,
			projectID:  projID,
			parentID:   parentID,
		}
	}
	return out
}

func querySummariesRO(dbPath string) (*sql.Rows, func(), error) {
	dsn := "file:" + filepath.ToSlash(dbPath) + "?mode=ro&_pragma=busy_timeout(500)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, func() {}, err
	}
	rows, err := db.Query(`SELECT conversation_id, title, workspace_uris, project_id, parent_conversation_id FROM conversation_summaries`)
	if err != nil {
		_ = db.Close()
		return nil, func() {}, err
	}
	return rows, func() {
		_ = rows.Close()
		_ = db.Close()
	}, nil
}

func resolveAntigravityProject(
	convID string,
	metaMap map[string]convMeta,
	projectIDToPath map[string]string,
	localProjects []types.Project,
) (name, path string, mapped bool) {
	// Walk parent chain up to 5 hops for subagent inheritance
	curID := convID
	var candidatePaths []string
	var worktreeProjectHint string

	for hop := 0; hop < 5 && curID != ""; hop++ {
		m, ok := metaMap[curID]
		if !ok {
			break
		}
		for _, u := range m.workspaces {
			decoded := decodeFileURI(u)
			if decoded == "" {
				continue
			}
			if wtName := extractWorktreeProjectName(decoded); wtName != "" {
				if worktreeProjectHint == "" {
					worktreeProjectHint = wtName
				}
			} else {
				candidatePaths = append(candidatePaths, decoded)
			}
		}
		if m.projectID != "" {
			if mappedPath, ok := projectIDToPath[m.projectID]; ok {
				candidatePaths = append(candidatePaths, mappedPath)
			}
		}
		curID = m.parentID
	}

	// 1. Match decoded workspace paths against localProjects
	for _, cp := range candidatePaths {
		if lp := matchLocalProjectPath(cp, localProjects); lp != nil {
			return lp.Name, lp.Path, true
		}
	}

	// 2. Match worktree project name hint against localProjects
	if worktreeProjectHint != "" {
		for _, lp := range localProjects {
			if strings.EqualFold(lp.Name, worktreeProjectHint) {
				return lp.Name, lp.Path, true
			}
		}
		return worktreeProjectHint, "", false
	}

	// 3. Fallback to first decoded folder basename outside configured roots
	if len(candidatePaths) > 0 {
		clean := filepath.Clean(candidatePaths[0])
		base := filepath.Base(clean)
		if base != "" && base != "." && base != `\` {
			return base, clean, false
		}
	}

	return "Unmapped / General", "", false
}

func (c *Collector) collectGeminiCLI(
	ctx context.Context,
	geminiHome string,
	localProjects []types.Project,
) ([]TurnEvent, int) {
	tmpRoot := filepath.Join(geminiHome, "tmp")
	subDirs, err := os.ReadDir(tmpRoot)
	if err != nil {
		return nil, 0
	}

	// Load ~/.gemini/projects.json (path -> alias)
	aliasToPath := map[string]string{}
	hashToPath := map[string]string{}
	if data, err := os.ReadFile(filepath.Join(geminiHome, "projects.json")); err == nil {
		var pf struct {
			Projects map[string]string `json:"projects"`
		}
		if json.Unmarshal(data, &pf) == nil {
			for p, alias := range pf.Projects {
				cleanP := filepath.Clean(p)
				aliasToPath[strings.ToLower(alias)] = cleanP
				hashToPath[sha256Hex(strings.ToLower(cleanP))] = cleanP
				hashToPath[sha256Hex(cleanP)] = cleanP
			}
		}
	}
	for _, lp := range localProjects {
		cleanP := filepath.Clean(lp.Path)
		hashToPath[sha256Hex(strings.ToLower(cleanP))] = cleanP
		hashToPath[sha256Hex(cleanP)] = cleanP
	}

	var all []TurnEvent
	sessionCount := 0

	for _, sd := range subDirs {
		if !sd.IsDir() || ctx.Err() != nil {
			continue
		}
		folderDir := filepath.Join(tmpRoot, sd.Name())
		chatsDir := filepath.Join(folderDir, "chats")
		chatFiles, err := os.ReadDir(chatsDir)
		if err != nil {
			continue
		}

		// Resolve folder's project root
		resolvedPath := ""
		if b, err := os.ReadFile(filepath.Join(folderDir, ".project_root")); err == nil {
			resolvedPath = filepath.Clean(strings.TrimSpace(string(b)))
		} else if p, ok := aliasToPath[strings.ToLower(sd.Name())]; ok {
			resolvedPath = p
		} else if p, ok := hashToPath[strings.ToLower(sd.Name())]; ok {
			resolvedPath = p
		}

		projName := "Gemini CLI (Other)"
		projPath := resolvedPath
		mapped := false
		if resolvedPath != "" {
			if lp := matchLocalProjectPath(resolvedPath, localProjects); lp != nil {
				projName = lp.Name
				projPath = lp.Path
				mapped = true
			} else {
				projName = filepath.Base(resolvedPath)
			}
		}

		for _, cf := range chatFiles {
			if cf.IsDir() || !strings.HasSuffix(strings.ToLower(cf.Name()), ".json") {
				continue
			}
			full := filepath.Join(chatsDir, cf.Name())
			evs := parseGeminiCLISession(full, projName, projPath, mapped)
			if len(evs) > 0 {
				sessionCount++
				all = append(all, evs...)
			}
		}
	}

	return all, sessionCount
}

func parseGeminiCLISession(filePath, projName, projPath string, mapped bool) []TurnEvent {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil
	}
	var sess struct {
		SessionID   string `json:"sessionId"`
		StartTime   string `json:"startTime"`
		LastUpdated string `json:"lastUpdated"`
		Messages    []struct {
			Type      string `json:"type"`
			Timestamp string `json:"timestamp"`
			Content   any    `json:"content"`
			Model     string `json:"model"`
			Tokens    *struct {
				Input    int64 `json:"input"`
				Output   int64 `json:"output"`
				Cached   int64 `json:"cached"`
				Thoughts int64 `json:"thoughts"`
				Tool     int64 `json:"tool"`
				Total    int64 `json:"total"`
			} `json:"tokens"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(data, &sess); err != nil {
		return nil
	}

	title := "Gemini CLI " + shortID(sess.SessionID)
	for _, m := range sess.Messages {
		if strings.EqualFold(m.Type, "user") {
			if s, ok := m.Content.(string); ok && strings.TrimSpace(s) != "" {
				firstLine := strings.SplitN(strings.TrimSpace(s), "\n", 2)[0]
				if len(firstLine) > 60 {
					firstLine = firstLine[:60] + "..."
				}
				title = firstLine
				break
			}
		}
	}

	var out []TurnEvent
	for _, m := range sess.Messages {
		if m.Tokens == nil {
			continue
		}
		if m.Tokens.Input == 0 && m.Tokens.Output == 0 && m.Tokens.Cached == 0 && m.Tokens.Thoughts == 0 {
			continue
		}
		ts, err := time.Parse(time.RFC3339, m.Timestamp)
		if err != nil {
			ts, _ = time.Parse(time.RFC3339, sess.StartTime)
		}
		if ts.IsZero() {
			continue
		}
		// In Gemini CLI, `thoughts` + `output` are billed at output rate; `input` may include cached depending on version -> keep non-negative fresh input.
		freshIn := m.Tokens.Input
		if m.Tokens.Cached > 0 && freshIn >= m.Tokens.Cached {
			freshIn -= m.Tokens.Cached
		}
		totalOut := m.Tokens.Output + m.Tokens.Thoughts
		out = append(out, TurnEvent{
			Timestamp:       ts,
			ConversationID:  sess.SessionID,
			Title:           title,
			ProjectName:     projName,
			ProjectPath:     projPath,
			MappedToLocal:   mapped,
			Source:          "gemini-cli",
			ModelID:         m.Model,
			InputTokens:     freshIn,
			CacheReadTokens: m.Tokens.Cached,
			OutputTokens:    totalOut,
			ThoughtTokens:   m.Tokens.Thoughts,
		})
	}
	return out
}

func decodeFileURI(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(strings.ToLower(trimmed), "file://") {
		if strings.Contains(trimmed, `:\`) || strings.Contains(trimmed, `:/`) {
			return filepath.Clean(trimmed)
		}
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return ""
	}
	p, err := url.PathUnescape(u.Path)
	if err != nil {
		p = u.Path
	}
	// Strip leading slash before Windows drive letter: /c:/dev/foo -> c:\dev\foo
	if len(p) >= 3 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return filepath.Clean(filepath.FromSlash(p))
}

func isWorktreePath(p string) bool {
	lower := strings.ToLower(filepath.ToSlash(p))
	return strings.Contains(lower, "/.gemini/antigravity/worktrees/")
}

func extractWorktreeProjectName(p string) string {
	norm := filepath.ToSlash(p)
	lower := strings.ToLower(norm)
	marker := "/.gemini/antigravity/worktrees/"
	idx := strings.Index(lower, marker)
	if idx < 0 {
		return ""
	}
	rest := norm[idx+len(marker):]
	parts := strings.Split(rest, "/")
	if len(parts) > 0 {
		return parts[0]
	}
	return ""
}

func matchLocalProjectPath(candidate string, localProjects []types.Project) *types.Project {
	normCand := config.NormalizePath(candidate)
	var best *types.Project
	bestLen := -1
	for i := range localProjects {
		normProj := config.NormalizePath(localProjects[i].Path)
		if normCand == normProj || strings.HasPrefix(normCand, normProj+`\`) {
			if len(normProj) > bestLen {
				best = &localProjects[i]
				bestLen = len(normProj)
			}
		}
	}
	return best
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
