package aiusage

import (
	"bufio"
	"context"
	"database/sql"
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

// TurnEvent represents a single model turn parsed from Antigravity or Local AI logs.
type TurnEvent struct {
	Timestamp        time.Time
	ConversationID   string
	Title            string
	ProjectName      string
	ProjectPath      string
	MappedToLocal    bool
	Source           string // "antigravity" | "local-ai"
	LocalProvider    string // e.g. "local-ai", "opencode", "claude-local"
	ModelID          string
	InputTokens      int64
	CacheReadTokens  int64
	OutputTokens     int64
	ThoughtTokens    int64
	IsSubagent       bool
	IsOrchestrator   bool
	OrchestratorRole string // "" | "planner" | "executor"
}

type cachedTranscript struct {
	modTimeUnix    int64
	sizeBytes      int64
	isOrchestrator bool
	turns          []rawTurn
}

type rawTurn struct {
	timestamp        time.Time
	modelID          string
	inputTokens      int64
	cacheReadTokens  int64
	outputTokens     int64
	thoughtTokens    int64
	orchestratorRole string
}

type cachedInference struct {
	modTimeUnix int64
	sizeBytes   int64
	projectHash string
	name        string
	path        string
	mapped      bool
}

type convMeta struct {
	id         string
	title      string
	workspaces []string
	projectID  string
	parentID   string
	spawnerID  string
}

// Collector parses and caches Antigravity and Local AI token logs cleanly in read-only mode.
type Collector struct {
	mu            sync.RWMutex
	cache         map[string]cachedTranscript
	inferredCache map[string]cachedInference
}

// NewCollector creates a Collector with an in-memory file parse cache.
func NewCollector() *Collector {
	return &Collector{
		cache:         map[string]cachedTranscript{},
		inferredCache: map[string]cachedInference{},
	}
}

// DefaultGeminiHome returns the primary Antigravity/Gemini data directory on Windows, macOS, or Linux.
func DefaultGeminiHome() string {
	if env := strings.TrimSpace(os.Getenv("GEMINI_HOME")); env != "" {
		return filepath.Clean(env)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	candidates := []string{
		filepath.Join(home, ".gemini"),
		filepath.Join(home, ".config", "gemini"),
		filepath.Join(home, "Library", "Application Support", "gemini"),
	}
	for _, c := range candidates {
		if info, err := os.Stat(filepath.Join(c, "antigravity")); err == nil && info.IsDir() {
			return c
		}
	}
	return filepath.Join(home, ".gemini")
}

func antigravityDirs(geminiHome string) []string {
	seen := map[string]bool{}
	var dirs []string
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		clean := filepath.Clean(p)
		key := strings.ToLower(clean)
		if seen[key] {
			return
		}
		if info, err := os.Stat(clean); err == nil && info.IsDir() {
			seen[key] = true
			dirs = append(dirs, clean)
		}
	}
	add(os.Getenv("ANTIGRAVITY_HOME"))
	if strings.TrimSpace(geminiHome) != "" {
		add(filepath.Join(geminiHome, "antigravity"))
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		add(filepath.Join(home, ".gemini", "antigravity"))
		add(filepath.Join(home, ".config", "antigravity"))
		add(filepath.Join(home, "Library", "Application Support", "Antigravity"))
		add(filepath.Join(home, "Library", "Application Support", "Antigravity", "antigravity"))
		if xdg := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdg != "" {
			add(filepath.Join(xdg, "antigravity"))
		}
	}
	return dirs
}

// Collect reads all local Antigravity transcripts + SQLite metadata and Local AI logs (OpenCode / local Claude).
func (c *Collector) Collect(
	ctx context.Context,
	geminiHome string,
	localProjects []types.Project,
) ([]TurnEvent, string, error) {
	var agEvents []TurnEvent
	agCount := 0
	seenConv := map[string]bool{}
	for _, dir := range antigravityDirs(geminiHome) {
		evs, _ := c.collectAntigravity(ctx, dir, localProjects)
		for _, ev := range evs {
			agEvents = append(agEvents, ev)
			if !seenConv[ev.ConversationID] {
				seenConv[ev.ConversationID] = true
				agCount++
			}
		}
	}

	localEvents, localCount := c.collectLocalAI(ctx, localProjects)

	all := make([]TurnEvent, 0, len(agEvents)+len(localEvents))
	all = append(all, agEvents...)
	all = append(all, localEvents...)

	sort.Slice(all, func(i, j int) bool {
		return all[i].Timestamp.Before(all[j].Timestamp)
	})

	summary := fmt.Sprintf("Antigravity (%d chats)", agCount)
	if localCount > 0 {
		summary += fmt.Sprintf(" · Local AI (%d sessions)", localCount)
	}
	return all, summary, nil
}

// CollectAntigravityOnly reads only from the provided geminiHome (ideal for deterministic unit tests).
func (c *Collector) CollectAntigravityOnly(
	ctx context.Context,
	geminiHome string,
	localProjects []types.Project,
) ([]TurnEvent, string, error) {
	if strings.TrimSpace(geminiHome) == "" {
		return []TurnEvent{}, "No ~/.gemini directory", nil
	}
	agEvents, agCount := c.collectAntigravity(ctx, filepath.Join(geminiHome, "antigravity"), localProjects)
	sort.Slice(agEvents, func(i, j int) bool {
		return agEvents[i].Timestamp.Before(agEvents[j].Timestamp)
	})
	return agEvents, fmt.Sprintf("Antigravity (%d chats)", agCount), nil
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

	projectIDToPath := map[string]string{}
	for _, m := range metaMap {
		if m.projectID == "" || strings.EqualFold(m.projectID, "outside-of-project") {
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
			turns, isOrch := c.parseTranscriptCached(item.path)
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
			if !mapped && projPath == "" {
				if infName, infPath, ok := c.inferProjectFromTranscriptCached(item.path, localProjects); ok {
					projName = infName
					projPath = infPath
					mapped = true
				}
			}
			evs := make([]TurnEvent, 0, len(turns))
			for _, t := range turns {
				evs = append(evs, TurnEvent{
					Timestamp:        t.timestamp,
					ConversationID:   item.convID,
					Title:            title,
					ProjectName:      projName,
					ProjectPath:      projPath,
					MappedToLocal:    mapped,
					Source:           "antigravity",
					ModelID:          t.modelID,
					InputTokens:      t.inputTokens,
					CacheReadTokens:  t.cacheReadTokens,
					OutputTokens:     t.outputTokens,
					ThoughtTokens:    t.thoughtTokens,
					IsSubagent:       isSubagent,
					IsOrchestrator:   isOrch,
					OrchestratorRole: t.orchestratorRole,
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

func (c *Collector) parseTranscriptCached(filePath string) ([]rawTurn, bool) {
	info, err := os.Stat(filePath)
	if err != nil {
		return nil, false
	}
	modUnix := info.ModTime().UnixNano()
	sz := info.Size()

	c.mu.RLock()
	cached, ok := c.cache[filePath]
	c.mu.RUnlock()
	if ok && cached.modTimeUnix == modUnix && cached.sizeBytes == sz {
		return cached.turns, cached.isOrchestrator
	}

	f, err := os.Open(filePath)
	if err != nil {
		return nil, false
	}
	defer f.Close()

	var turns []rawTurn
	isOrch := false
	hasPlanner := false
	hasExecutor := false
	lastKnownModel := ""

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)

	type linePayload struct {
		Type            string `json:"type"`
		Model           string `json:"model"`
		CreatedAt       string `json:"created_at"`
		InputTokens     int64  `json:"input_tokens"`
		CacheReadTokens int64  `json:"cache_read_tokens"`
		OutputTokens    int64  `json:"output_tokens"`
	}

	for sc.Scan() {
		line := sc.Text()
		if !isOrch && (strings.Contains(line, `"exit_plan_mode"`) || strings.Contains(line, `Orchestrator (`)) {
			isOrch = true
		}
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

		modelID := strings.TrimSpace(lp.Model)
		if modelID == "" {
			if strings.EqualFold(lp.Type, "CHECKPOINT") {
				modelID = "system-compaction"
			} else if lastKnownModel != "" {
				modelID = lastKnownModel
			} else {
				modelID = "antigravity-legacy"
			}
		} else {
			lastKnownModel = modelID
		}

		mLow := strings.ToLower(modelID)
		if strings.Contains(mLow, "neon") || strings.Contains(mLow, "carbon") || strings.Contains(mLow, "argon") || strings.Contains(mLow, "opus") {
			hasPlanner = true
		}
		if strings.Contains(mLow, "helium") || strings.Contains(mLow, "hydrogen") || strings.Contains(mLow, "flash") {
			hasExecutor = true
		}

		turns = append(turns, rawTurn{
			timestamp:       ts,
			modelID:         modelID,
			inputTokens:     lp.InputTokens,
			cacheReadTokens: lp.CacheReadTokens,
			outputTokens:    lp.OutputTokens,
		})
	}

	if hasPlanner && hasExecutor {
		isOrch = true
	}
	if isOrch {
		for i := range turns {
			mLow := strings.ToLower(turns[i].modelID)
			switch {
			case strings.Contains(mLow, "neon") || strings.Contains(mLow, "carbon") || strings.Contains(mLow, "argon") || strings.Contains(mLow, "opus"):
				turns[i].orchestratorRole = "planner"
			case strings.Contains(mLow, "helium") || strings.Contains(mLow, "hydrogen") || strings.Contains(mLow, "flash"):
				turns[i].orchestratorRole = "executor"
			}
		}
	}

	c.mu.Lock()
	c.cache[filePath] = cachedTranscript{
		modTimeUnix:    modUnix,
		sizeBytes:      sz,
		isOrchestrator: isOrch,
		turns:          turns,
	}
	c.mu.Unlock()
	return turns, isOrch
}

func loadAntigravityMetadata(dbPath string) map[string]convMeta {
	out := map[string]convMeta{}
	if _, err := os.Stat(dbPath); err != nil {
		return out
	}

	rows, cleanup, err := querySummariesRO(dbPath)
	if err != nil {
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
		var id, title, wsJSON, projID, parentID, spawnerID sql.NullString
		cols, _ := rows.Columns()
		if len(cols) >= 6 {
			if err := rows.Scan(&id, &title, &wsJSON, &projID, &parentID, &spawnerID); err != nil {
				continue
			}
		} else {
			if err := rows.Scan(&id, &title, &wsJSON, &projID, &parentID); err != nil {
				continue
			}
		}
		var ws []string
		_ = json.Unmarshal([]byte(wsJSON.String), &ws)
		out[id.String] = convMeta{
			id:         id.String,
			title:      title.String,
			workspaces: ws,
			projectID:  projID.String,
			parentID:   parentID.String,
			spawnerID:  spawnerID.String,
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
	rows, err := db.Query(`SELECT conversation_id, title, workspace_uris, project_id, parent_conversation_id, spawner_conversation_id FROM conversation_summaries`)
	if err != nil {
		rows, err = db.Query(`SELECT conversation_id, title, workspace_uris, project_id, parent_conversation_id FROM conversation_summaries`)
		if err != nil {
			_ = db.Close()
			return nil, func() {}, err
		}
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
		if m.projectID != "" && !strings.EqualFold(m.projectID, "outside-of-project") {
			if mappedPath, ok := projectIDToPath[m.projectID]; ok {
				candidatePaths = append(candidatePaths, mappedPath)
			}
		}
		if m.parentID != "" {
			curID = m.parentID
		} else {
			curID = m.spawnerID
		}
	}

	for _, cp := range candidatePaths {
		if lp := matchLocalProjectPath(cp, localProjects); lp != nil {
			return lp.Name, lp.Path, true
		}
	}

	if worktreeProjectHint != "" {
		for _, lp := range localProjects {
			if strings.EqualFold(lp.Name, worktreeProjectHint) {
				return lp.Name, lp.Path, true
			}
		}
		return worktreeProjectHint, "", false
	}

	if len(candidatePaths) > 0 {
		clean := filepath.Clean(candidatePaths[0])
		base := filepath.Base(clean)
		if base != "" && base != "." && base != `\` {
			return base, clean, false
		}
	}

	return "General Chat", "", false
}

func (c *Collector) inferProjectFromTranscriptCached(filePath string, localProjects []types.Project) (string, string, bool) {
	if len(localProjects) == 0 {
		return "", "", false
	}
	info, err := os.Stat(filePath)
	if err != nil {
		return "", "", false
	}
	modUnix := info.ModTime().UnixNano()
	sz := info.Size()

	// Fingerprint localProjects list so cache invalidates if workspace roots/projects change.
	var fpBuilder strings.Builder
	for _, p := range localProjects {
		fpBuilder.WriteString(strings.ToLower(p.Path))
		fpBuilder.WriteByte('|')
	}
	projHash := fpBuilder.String()

	c.mu.RLock()
	cached, ok := c.inferredCache[filePath]
	c.mu.RUnlock()
	if ok && cached.modTimeUnix == modUnix && cached.sizeBytes == sz && cached.projectHash == projHash {
		return cached.name, cached.path, cached.mapped
	}

	name, path, mapped := inferProjectFromTranscript(filePath, localProjects)
	c.mu.Lock()
	if c.inferredCache == nil {
		c.inferredCache = map[string]cachedInference{}
	}
	c.inferredCache[filePath] = cachedInference{
		modTimeUnix: modUnix,
		sizeBytes:   sz,
		projectHash: projHash,
		name:        name,
		path:        path,
		mapped:      mapped,
	}
	c.mu.Unlock()
	return name, path, mapped
}

func inferProjectFromTranscript(filePath string, localProjects []types.Project) (string, string, bool) {
	if len(localProjects) == 0 {
		return "", "", false
	}
	type normProj struct {
		name string
		path string
		norm string
	}
	sortedProjects := make([]normProj, 0, len(localProjects))
	for _, p := range localProjects {
		if strings.TrimSpace(p.Path) == "" {
			continue
		}
		clean := filepath.Clean(p.Path)
		norm := strings.TrimRight(strings.ToLower(strings.ReplaceAll(clean, "/", `\`)), `\`)
		if len(norm) < 4 {
			continue
		}
		sortedProjects = append(sortedProjects, normProj{
			name: p.Name,
			path: clean,
			norm: norm,
		})
	}
	if len(sortedProjects) == 0 {
		return "", "", false
	}
	sort.Slice(sortedProjects, func(i, j int) bool {
		return len(sortedProjects[i].norm) > len(sortedProjects[j].norm)
	})

	f, err := os.Open(filePath)
	if err != nil {
		return "", "", false
	}
	defer f.Close()

	counts := map[int]int{}
	totalHits := 0

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for sc.Scan() {
		raw := sc.Text()
		if !strings.Contains(raw, `:\`) && !strings.Contains(raw, `:/`) && !strings.Contains(raw, "/Users/") && !strings.Contains(raw, "/home/") {
			continue
		}
		normLine := strings.ToLower(raw)
		normLine = strings.ReplaceAll(normLine, `\\`, `\`)
		normLine = strings.ReplaceAll(normLine, `\\`, `\`)
		normLine = strings.ReplaceAll(normLine, `/`, `\`)

		// Strip Antigravity brain/artifact log paths so they don't interfere
		if strings.Contains(normLine, `\.gemini\antigravity\brain\`) {
			// Still inspect the line, only ignore segments matching brain paths via boundary filtering
		}

		// Track matched spans on this line so shorter prefix projects don't double-count
		type span struct{ start, end int }
		var matchedSpans []span
		overlaps := func(s, e int) bool {
			for _, ms := range matchedSpans {
				if s < ms.end && e > ms.start {
					return true
				}
			}
			return false
		}

		for i, sp := range sortedProjects {
			idx := 0
			hitOnLine := false
			for {
				pos := strings.Index(normLine[idx:], sp.norm)
				if pos < 0 {
					break
				}
				start := idx + pos
				end := start + len(sp.norm)
				idx = start + 1
				if !hasPathBoundary(normLine, start, end) {
					continue
				}
				if overlaps(start, end) {
					continue
				}
				// Ensure match is not inside \.gemini\antigravity\brain\
				if start > 0 {
					prefix := normLine[:start]
					if bi := strings.LastIndex(prefix, `\.gemini\antigravity\brain\`); bi >= 0 {
						// Ignore only if no whitespace/quote separated the brain path from this match
						between := prefix[bi:]
						if !strings.ContainsAny(between, `" '`+"\t,;") {
							continue
						}
					}
				}
				matchedSpans = append(matchedSpans, span{start: start, end: end})
				if !hitOnLine {
					counts[i]++
					totalHits++
					hitOnLine = true
				}
			}
		}
	}

	if totalHits == 0 {
		return "", "", false
	}
	bestIdx := -1
	bestHits := 0
	for idx, cnt := range counts {
		if cnt > bestHits {
			bestHits = cnt
			bestIdx = idx
		}
	}
	if bestIdx < 0 || bestHits < 2 {
		return "", "", false
	}
	if float64(bestHits)/float64(totalHits) < 0.6 {
		return "", "", false
	}
	return sortedProjects[bestIdx].name, sortedProjects[bestIdx].path, true
}

func hasPathBoundary(s string, start, end int) bool {
	if start > 0 {
		prev := s[start-1]
		if (prev >= 'a' && prev <= 'z') || (prev >= '0' && prev <= '9') || prev == '_' || prev == '-' {
			return false
		}
	}
	if end < len(s) {
		ch := s[end]
		if ch != '\\' && ch != '"' && ch != '\'' && ch != ' ' && ch != '\t' && ch != ',' && ch != ';' && ch != ')' && ch != ']' && ch != '}' && ch != '\r' && ch != '\n' {
			return false
		}
	}
	return true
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
	normCand := strings.ReplaceAll(config.NormalizePath(candidate), "/", `\`)
	var best *types.Project
	bestLen := -1
	for i := range localProjects {
		normProj := strings.TrimRight(strings.ReplaceAll(config.NormalizePath(localProjects[i].Path), "/", `\`), `\`)
		if normProj == "" {
			continue
		}
		if normCand == normProj || strings.HasPrefix(normCand, normProj+`\`) {
			if len(normProj) > bestLen {
				best = &localProjects[i]
				bestLen = len(normProj)
			}
		}
	}
	return best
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
