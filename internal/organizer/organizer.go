package organizer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"dev-dashboard/internal/config"
	"dev-dashboard/internal/runner"
	"dev-dashboard/internal/sysproc"
	"dev-dashboard/internal/types"
)

// DefaultReadmePrompt guides an AI CLI to pick the best README structure for the given repository.
const DefaultReadmePrompt = `You are generating a clean, concise, accurate README.md for a Git repository.

Analyze the repository context below (file tree, category, semester/subject, description, detected tech stack, runnable scripts, and recent git commit messages) and choose the structure that fits THIS specific repository best:

1. University course / labs / exercises repo (multiple labs, task folders, labXX.md, numbered directories, lectures/project):
   - Use a clear title with the full subject name and semester (e.g. "# Multimedialne i responsywne strony WWW" + "AGH Semestr 9").
   - Add a brief 1–2 sentence overview.
   - Include an organized list or Markdown table of labs/exercises/project with working relative Markdown links to the actual folders/files (e.g. "[Lab 1 — ...](labs/lab1)" or "[lab01.md](lab01.md)"). Infer short descriptive labels from filenames and recent commit messages.
   - Briefly mention technologies used if clear.

2. Single application, tool, library, or game (no separate lab task folders):
   - Title + concise 1–2 sentence summary of what the project does.
   - Short Tech Stack / Architecture highlights.
   - Practical "Getting Started / How to Run" section using ONLY the actually detected scripts/manifests (do NOT invent commands or env vars).
   - Optional short project structure overview.

3. Hackathon / gamejam / recruitment task / config / scripts repo:
   - Short context (event/purpose), key highlights, and concise usage or run instructions.

Rules:
- Language: write in Polish if the subject/description/category is Polish (e.g. university courses in Polish), otherwise English.
- Accuracy: NEVER fabricate files, links, scripts, screenshots, badges, or features not present in the context.
- Keep it clean, scannable, and practical (no fluff).
- Output ONLY the final raw Markdown content for README.md (no surrounding commentary, no outer triple-backtick wrapper).`

var (
	semesterRe     = regexp.MustCompile(`(?i)\bsem(?:estr|\.)?\s*(\d{1,2})\b`)
	labFileRe      = regexp.MustCompile(`(?i)^(lab|zad|cw|exercise|task)[-_ ]?(\d+)`)
	numDirRe       = regexp.MustCompile(`^\d{1,2}$`)
	nonTopicChars  = regexp.MustCompile(`[^a-z0-9-]+`)
	multiDashChars = regexp.MustCompile(`-+`)
)

type subjectHint struct {
	semester int
	subject  string
	category string
	reason   string
}

type localHintsFile struct {
	Orgs     map[string]localHintJSON `json:"orgs"`
	Projects map[string]localHintJSON `json:"projects"`
}

type localHintJSON struct {
	Category string `json:"category"`
	Semester int    `json:"semester"`
	Subject  string `json:"subject"`
	Reason   string `json:"reason"`
}

// Generic AGH ISI core curriculum hints (activated only when UniversityTag == "agh").
// Personal org/project rules belong in %APPDATA%\dev-dashboard\hints.json (kept outside git).
var aghCoreHints = map[string]subjectHint{
	"narzedzia_informatyczne": {semester: 1, subject: "Narzędzia informatyczne", category: "studies"},
	"narzedzia-informatyczne": {semester: 1, subject: "Narzędzia informatyczne", category: "studies"},
	"podstawy-programowania":  {semester: 2, subject: "Podstawy programowania", category: "studies"},
	"aids":                    {semester: 2, subject: "Algorytmy i struktury danych", category: "studies"},
	"bazy-danych":             {semester: 3, subject: "Bazy danych", category: "studies"},
	"metody-numeryczne":       {semester: 3, subject: "Metody numeryczne", category: "studies"},
	"psi":                     {semester: 3, subject: "Podstawy sztucznej inteligencji", category: "studies"},
	"pz2":                     {semester: 4, subject: "Programowanie zaawansowane 2", category: "studies"},
	"tkik":                    {semester: 4, subject: "Teoria kompilacji i kompilatory", category: "studies"},
	"paw":                     {semester: 5, subject: "Programowanie aplikacji webowych", category: "studies"},
	"ggsn":                    {semester: 6, subject: "Głębokie i grafowe sieci neuronowe", category: "studies"},
	"zaw":                     {semester: 6, subject: "Zaawansowane algorytmy wizyjne", category: "studies"},
	"aiin":                    {semester: 7, subject: "Algorytmy inteligentne inspirowane naturą", category: "studies"},
	"sab":                     {semester: 7, subject: "Systemy analizy biznesowej", category: "studies"},
	"thesis":                  {semester: 7, subject: "Praca dyplomowa inżynierska", category: "studies"},
	"thesis-text":             {semester: 7, subject: "Praca dyplomowa inżynierska", category: "studies"},
	"thesis final":            {semester: 7, subject: "Praca dyplomowa inżynierska", category: "studies"},
	"aipgpu":                  {semester: 8, subject: "Architektura i programowanie GPU", category: "studies"},
	"pg3d":                    {semester: 8, subject: "Programowanie grafiki 3D", category: "studies"},
	"wbgi":                    {semester: 8, subject: "Wektorowa i bitmapowa grafika ilustracyjna", category: "studies"},
	"mirsw":                   {semester: 9, subject: "Multimedialne i responsywne strony WWW", category: "studies"},
	"ci":                      {semester: 9, subject: "Computational Intelligence", category: "studies"},
	"adm":                     {semester: 9, subject: "Advanced Data Mining", category: "studies"},
	"ux":                      {semester: 9, subject: "Projektowanie UX aplikacji mobilnych i internetowych", category: "studies"},
}

func loadLocalHints() localHintsFile {
	var out localHintsFile
	dir, err := config.AppDataDir()
	if err != nil {
		return out
	}
	data, err := os.ReadFile(filepath.Join(dir, "hints.json"))
	if err != nil {
		return out
	}
	_ = json.Unmarshal(data, &out)
	return out
}

var stackTopicMap = map[string]string{
	"unity":            "unity",
	"nextjs":           "nextjs",
	"react":            "react",
	"typescript":       "typescript",
	"node":             "nodejs",
	"python":           "python",
	"go":               "go",
	"rust":             "rust",
	"flutter":          "flutter",
	"dotnet":           "csharp",
	"java":             "java",
	"cpp":              "cpp",
	"docker":           "docker",
	"latex":            "latex",
	"wails":            "wails",
	"c":                "c",
	"c#":               "csharp",
	"c++":              "cpp",
	"cuda":             "cuda",
	"javascript":       "javascript",
	"html":             "html",
	"css":              "css",
	"kotlin":           "kotlin",
	"gdscript":         "godot",
	"jupyter notebook": "jupyter-notebook",
	"shaderlab":        "unity",
	"vim script":       "neovim",
}

// SanitizeTopic converts an arbitrary string into a valid GitHub topic slug.
func SanitizeTopic(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.NewReplacer("_", "-", " ", "-", "/", "-", ".", "-").Replace(s)
	s = nonTopicChars.ReplaceAllString(s, "")
	s = multiDashChars.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if len(s) > 50 {
		s = strings.TrimRight(s[:50], "-")
	}
	return s
}

// BuildSuggestedDescription generates a concise GitHub About description from project metadata.
func BuildSuggestedDescription(meta types.ProjectMetadata, cfg types.AppConfig) string {
	if meta.Category != "studies" {
		return ""
	}
	prefix := strings.TrimSpace(cfg.UniversityLabel)
	subj := strings.TrimSpace(meta.Subject)
	semWord := "Semester"
	if strings.EqualFold(cfg.UniversityTag, "agh") || strings.EqualFold(prefix, "AGH") {
		semWord = "Semestr"
	}
	switch {
	case prefix != "" && meta.Semester > 0 && subj != "":
		return fmt.Sprintf("%s %s %d — %s", prefix, semWord, meta.Semester, subj)
	case prefix != "" && meta.Semester > 0:
		return fmt.Sprintf("%s %s %d", prefix, semWord, meta.Semester)
	case prefix != "" && subj != "":
		return fmt.Sprintf("%s — %s", prefix, subj)
	case meta.Semester > 0 && subj != "":
		return fmt.Sprintf("%s %d — %s", semWord, meta.Semester, subj)
	case meta.Semester > 0:
		return fmt.Sprintf("%s %d", semWord, meta.Semester)
	case subj != "":
		return subj
	default:
		return prefix
	}
}

// BuildSuggestedTopics generates clean, deduplicated GitHub topics from category, semester, stacks, and language.
func BuildSuggestedTopics(meta types.ProjectMetadata, stacks []string, primaryLang string, cfg types.AppConfig) []string {
	out := make([]string, 0, 8)
	seen := map[string]bool{}
	add := func(raw string) {
		t := SanitizeTopic(raw)
		if t == "" || seen[t] || len(out) >= 20 {
			return
		}
		seen[t] = true
		out = append(out, t)
	}

	uniTag := SanitizeTopic(cfg.UniversityTag)
	if uniTag == "" {
		uniTag = "studies"
	}

	switch meta.Category {
	case "studies":
		add(uniTag)
		if meta.Semester >= 1 && meta.Semester <= 10 {
			add(fmt.Sprintf("%s-sem-%d", uniTag, meta.Semester))
		}
	case "hackathon":
		isGame := false
		for _, s := range stacks {
			if strings.EqualFold(s, "unity") || strings.EqualFold(s, "godot") {
				isGame = true
			}
		}
		if strings.EqualFold(primaryLang, "gdscript") || strings.EqualFold(primaryLang, "shaderlab") {
			isGame = true
		}
		if isGame {
			add("game-jam")
		} else {
			add("hackathon")
		}
	case "learning":
		add("learning")
	}

	for _, s := range stacks {
		low := strings.ToLower(strings.TrimSpace(s))
		if mapped, ok := stackTopicMap[low]; ok {
			add(mapped)
		} else {
			add(low)
		}
	}
	if primaryLang != "" {
		low := strings.ToLower(strings.TrimSpace(primaryLang))
		if mapped, ok := stackTopicMap[low]; ok {
			add(mapped)
		} else {
			add(low)
		}
	}
	return out
}

// ClassifyProject infers category, semester, subject, and explanation for a project/repo.
func ClassifyProject(name, owner, description string, suggestedTool bool, ghUser string, opts ...types.AppConfig) (types.ProjectMetadata, string) {
	var cfg types.AppConfig
	if len(opts) > 0 {
		cfg = opts[0]
	}
	return classifyWithHints(name, owner, description, suggestedTool, ghUser, cfg.UniversityTag, loadLocalHints())
}

func classifyWithHints(name, owner, description string, suggestedTool bool, ghUser, uniTag string, local localHintsFile) (types.ProjectMetadata, string) {
	nameLow := strings.ToLower(strings.TrimSpace(name))
	ownerLow := strings.ToLower(strings.TrimSpace(owner))

	// 1. User-local private rules (%APPDATA%\dev-dashboard\hints.json)
	if ownerLow != "" {
		if h, ok := local.Orgs[ownerLow]; ok && h.Category != "" {
			reason := h.Reason
			if reason == "" {
				reason = fmt.Sprintf("Matched local org rule (%s)", owner)
			}
			return types.ProjectMetadata{Category: h.Category, Semester: h.Semester, Subject: h.Subject}, reason
		}
	}
	if h, ok := local.Projects[nameLow]; ok && h.Category != "" {
		reason := h.Reason
		if reason == "" {
			reason = "Matched local project rule"
		}
		return types.ProjectMetadata{Category: h.Category, Semester: h.Semester, Subject: h.Subject}, reason
	}

	// 2. Built-in AGH ISI core curriculum hints (only when AGH profile is selected)
	if strings.EqualFold(strings.TrimSpace(uniTag), "agh") {
		if h, ok := aghCoreHints[nameLow]; ok {
			return types.ProjectMetadata{
				Category: h.category,
				Semester: h.semester,
				Subject:  h.subject,
			}, "Matched AGH ISI curriculum course"
		}
	}

	if m := semesterRe.FindStringSubmatch(description); len(m) > 1 {
		if sem, err := strconv.Atoi(m[1]); err == nil && sem >= 1 && sem <= 10 {
			return types.ProjectMetadata{
				Category: "studies",
				Semester: sem,
			}, fmt.Sprintf("Detected Semestr %d in GitHub description", sem)
		}
	}

	if strings.Contains(nameLow, "hackathon") || strings.Contains(nameLow, "gamejam") || strings.Contains(nameLow, "game-jam") {
		return types.ProjectMetadata{Category: "hackathon"}, "Name indicates hackathon/gamejam"
	}

	for _, kw := range []string{"recrutation", "recruitment", "coding-task", "interview", "advent-of-code", "rustlings", "workshop", "warsztaty", "tutorial", "algorithms"} {
		if strings.Contains(nameLow, kw) {
			return types.ProjectMetadata{Category: "learning"}, fmt.Sprintf("Matched learning/recruitment keyword %q", kw)
		}
	}

	if suggestedTool || nameLow == "nvim-config" || nameLow == "pc-setup" || nameLow == "scripts" ||
		nameLow == "test" || nameLow == "html test" || strings.Contains(nameLow, "dotfiles") ||
		strings.Contains(nameLow, "config") || strings.Contains(nameLow, "template") {
		return types.ProjectMetadata{Category: "tools"}, "Detected tooling/config/template folder"
	}

	if ownerLow != "" && ghUser != "" && !strings.EqualFold(ownerLow, strings.TrimSpace(ghUser)) {
		return types.ProjectMetadata{Category: "team"}, fmt.Sprintf("External owner/organization (%s)", owner)
	}

	return types.ProjectMetadata{Category: "personal"}, "Default personal project"
}

// SuggestForProjects generates reviewable auto-organization suggestions for local projects and cloud repos.
func SuggestForProjects(local []types.Project, cloud []types.GitHubRepo, cfg types.AppConfig) []types.ProjectSuggestion {
	out := make([]types.ProjectSuggestion, 0)
	cloudByRemote := map[string]types.GitHubRepo{}
	for _, r := range cloud {
		cloudByRemote[config.NormalizeRemoteKey(r.FullName)] = r
	}

	seenRemote := map[string]bool{}
	for _, p := range local {
		if p.IsHidden || p.IsSelf {
			continue
		}
		remoteKey := config.NormalizeRemoteKey(p.Git.NormalizedRemote)
		var ghRepo types.GitHubRepo
		hasGH := false
		if remoteKey != "" {
			seenRemote[remoteKey] = true
			if r, ok := cloudByRemote[remoteKey]; ok {
				ghRepo = r
				hasGH = true
			}
		}

		existingCat := strings.TrimSpace(p.Category)
		needCloudFill := hasGH && p.Git.IsOwnedByUser && (strings.TrimSpace(ghRepo.Description) == "" || len(ghRepo.Topics) == 0)
		if existingCat != "" && !needCloudFill {
			continue
		}

		meta, reason := ClassifyProject(p.Name, p.Git.Owner, ghRepo.Description, p.SuggestedTool, cfg.GitHubUsername, cfg)
		if existingCat != "" {
			meta.Category = p.Category
			meta.Semester = p.Semester
			meta.Subject = p.Subject
			reason = "Missing GitHub description or topics"
		}

		primaryLang := ""
		if hasGH {
			primaryLang = ghRepo.PrimaryLanguage
		}
		sDesc := ""
		if !hasGH || strings.TrimSpace(ghRepo.Description) == "" {
			sDesc = BuildSuggestedDescription(meta, cfg)
		}
		sTopics := BuildSuggestedTopics(meta, p.Stacks, primaryLang, cfg)

		ghFull := ""
		if hasGH && p.Git.IsOwnedByUser {
			ghFull = ghRepo.FullName
		}

		out = append(out, types.ProjectSuggestion{
			Key:                  "local:" + config.NormalizePath(p.Path),
			Name:                 p.Name,
			LocalPath:            p.Path,
			GitHubFullName:       ghFull,
			SuggestedCategory:    meta.Category,
			SuggestedSemester:    meta.Semester,
			SuggestedSubject:     meta.Subject,
			SuggestedDescription: sDesc,
			SuggestedTopics:      sTopics,
			Reason:               reason,
		})
	}

	for _, r := range cloud {
		rk := config.NormalizeRemoteKey(r.FullName)
		if seenRemote[rk] {
			continue
		}
		existingCat := strings.TrimSpace(r.Category)
		needFill := strings.TrimSpace(r.Description) == "" || len(r.Topics) == 0
		if existingCat != "" && !needFill {
			continue
		}
		owner := ""
		if parts := strings.SplitN(r.FullName, "/", 2); len(parts) == 2 {
			owner = parts[0]
		}
		meta, reason := ClassifyProject(r.Name, owner, r.Description, false, cfg.GitHubUsername, cfg)
		if existingCat != "" {
			meta.Category = r.Category
			meta.Semester = r.Semester
			meta.Subject = r.Subject
			reason = "Missing GitHub description or topics"
		}
		sDesc := ""
		if strings.TrimSpace(r.Description) == "" {
			sDesc = BuildSuggestedDescription(meta, cfg)
		}
		sTopics := BuildSuggestedTopics(meta, nil, r.PrimaryLanguage, cfg)

		out = append(out, types.ProjectSuggestion{
			Key:                  "cloud:" + rk,
			Name:                 r.Name,
			GitHubFullName:       r.FullName,
			SuggestedCategory:    meta.Category,
			SuggestedSemester:    meta.Semester,
			SuggestedSubject:     meta.Subject,
			SuggestedDescription: sDesc,
			SuggestedTopics:      sTopics,
			Reason:               reason,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].SuggestedCategory != out[j].SuggestedCategory {
			return out[i].SuggestedCategory < out[j].SuggestedCategory
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// LabEntry represents a detected lab/exercise/module file or directory inside a project.
type LabEntry struct {
	Label   string
	RelPath string
}

// ProjectReadmeContext holds collected repository info for template or AI README generation.
type ProjectReadmeContext struct {
	Name           string
	Category       string
	Semester       int
	Subject        string
	Description    string
	University     string
	ExistingReadme string
	TreePaths      []string
	LabEntries     []LabEntry
	Scripts        []types.RunnableScript
	PackageDesc    string
	RecentCommits  []string
}

var skipDirs = map[string]bool{
	"node_modules": true, ".git": true, "library": true, ".venv": true, "venv": true,
	"dist": true, "build": true, "target": true, "__pycache__": true, ".next": true,
	"bin": true, "obj": true, ".idea": true, ".vscode": true, ".agents": true,
	"temp": true, "logs": true, "packages": true,
}

// CollectLocalContext gathers tree entries, existing README, scripts, package.json metadata, and git commits.
func CollectLocalContext(ctx context.Context, projectPath string, req types.ReadmeGenerateRequest, cfg types.AppConfig) ProjectReadmeContext {
	clean := filepath.Clean(projectPath)
	rctx := ProjectReadmeContext{
		Name:          filepath.Base(clean),
		Category:      req.Category,
		Semester:      req.Semester,
		Subject:       req.Subject,
		Description:   req.Description,
		University:    strings.TrimSpace(cfg.UniversityLabel),
		TreePaths:     []string{},
		LabEntries:    []LabEntry{},
		Scripts:       runner.DetectScripts(clean),
		RecentCommits: []string{},
	}

	// Walk depth <= 2
	walkTree(clean, "", 0, 2, &rctx.TreePaths)
	sort.Strings(rctx.TreePaths)
	if len(rctx.TreePaths) > 120 {
		rctx.TreePaths = rctx.TreePaths[:120]
	}

	// Existing README
	for _, cand := range []string{"README.md", "readme.md", "README.MD", "Readme.md"} {
		fp := filepath.Join(clean, cand)
		if data, err := os.ReadFile(fp); err == nil {
			if len(data) > 8192 {
				data = data[:8192]
			}
			rctx.ExistingReadme = string(data)
			break
		}
	}

	// package.json description
	if pkgData, err := os.ReadFile(filepath.Join(clean, "package.json")); err == nil {
		var pkg struct {
			Description string `json:"description"`
		}
		if json.Unmarshal(pkgData, &pkg) == nil && strings.TrimSpace(pkg.Description) != "" {
			rctx.PackageDesc = strings.TrimSpace(pkg.Description)
		}
	}

	// Recent git commits (up to 20)
	if _, err := os.Stat(filepath.Join(clean, ".git")); err == nil {
		cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		cmd := exec.CommandContext(cctx, "git", "-c", "core.quotepath=false", "log", "-n", "20", "--pretty=format:%s")
		cmd.Dir = clean
		sysproc.HideWindow(cmd)
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never")
		var out bytes.Buffer
		cmd.Stdout = &out
		if cmd.Run() == nil {
			for _, line := range strings.Split(out.String(), "\n") {
				if t := strings.TrimSpace(line); t != "" {
					rctx.RecentCommits = append(rctx.RecentCommits, t)
				}
			}
		}
	}

	rctx.LabEntries = detectLabEntries(rctx.TreePaths)
	return rctx
}

// BuildCloudContext builds a ProjectReadmeContext from GitHub API tree paths and README content.
func BuildCloudContext(fullName string, treePaths []string, existingReadme string, req types.ReadmeGenerateRequest, cfg types.AppConfig) ProjectReadmeContext {
	name := fullName
	if parts := strings.SplitN(fullName, "/", 2); len(parts) == 2 {
		name = parts[1]
	}
	trimmed := make([]string, 0, len(treePaths))
	for _, p := range treePaths {
		top := strings.ToLower(strings.SplitN(p, "/", 2)[0])
		if skipDirs[top] {
			continue
		}
		trimmed = append(trimmed, p)
		if len(trimmed) >= 120 {
			break
		}
	}
	return ProjectReadmeContext{
		Name:           name,
		Category:       req.Category,
		Semester:       req.Semester,
		Subject:        req.Subject,
		Description:    req.Description,
		University:     strings.TrimSpace(cfg.UniversityLabel),
		ExistingReadme: existingReadme,
		TreePaths:      trimmed,
		LabEntries:     detectLabEntries(trimmed),
		Scripts:        []types.RunnableScript{},
		RecentCommits:  []string{},
	}
}

func walkTree(base, rel string, depth, maxDepth int, out *[]string) {
	if depth >= maxDepth || len(*out) >= 140 {
		return
	}
	dir := base
	if rel != "" {
		dir = filepath.Join(base, rel)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() {
			if skipDirs[strings.ToLower(name)] {
				continue
			}
			childRel := name
			if rel != "" {
				childRel = rel + "/" + name
			}
			*out = append(*out, childRel+"/")
			walkTree(base, childRel, depth+1, maxDepth, out)
		} else {
			if strings.HasPrefix(strings.ToLower(name), ".env") && !strings.HasSuffix(strings.ToLower(name), ".example") {
				continue
			}
			childRel := name
			if rel != "" {
				childRel = rel + "/" + name
			}
			*out = append(*out, childRel)
		}
		if len(*out) >= 140 {
			return
		}
	}
}

func detectLabEntries(paths []string) []LabEntry {
	out := make([]LabEntry, 0)
	seen := map[string]bool{}
	add := func(label, rel string) {
		rel = strings.TrimPrefix(rel, "./")
		if seen[rel] {
			return
		}
		seen[rel] = true
		out = append(out, LabEntry{Label: label, RelPath: rel})
	}

	for _, p := range paths {
		clean := strings.TrimSuffix(p, "/")
		base := clean
		parent := ""
		if idx := strings.LastIndex(clean, "/"); idx >= 0 {
			parent = strings.ToLower(clean[:idx])
			base = clean[idx+1:]
		}
		baseLow := strings.ToLower(base)

		// Top-level labXX.md or labs/labX
		if parent == "" && (labFileRe.MatchString(baseLow) || numDirRe.MatchString(baseLow)) {
			add(humanizeEntry(base), p)
			continue
		}
		if parent == "labs" || parent == "lab" || parent == "zadania" || parent == "exercises" {
			add(humanizeEntry(base), p)
			continue
		}
		if parent == "" && (baseLow == "project" || baseLow == "projekt" || baseLow == "lectures" || baseLow == "wyklady") {
			add(humanizeEntry(base), p)
		}
	}
	if len(out) > 40 {
		out = out[:40]
	}
	return out
}

func humanizeEntry(name string) string {
	s := strings.TrimSuffix(name, filepath.Ext(name))
	s = strings.NewReplacer("_", " ", "-", " ").Replace(s)
	if numDirRe.MatchString(s) {
		return "Lab " + s
	}
	if s == "" {
		return name
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// BuildTemplateReadme builds an immediate, deterministic Markdown README from context.
func BuildTemplateReadme(rctx ProjectReadmeContext) string {
	var b strings.Builder
	title := rctx.Name
	if rctx.Category == "studies" && strings.TrimSpace(rctx.Subject) != "" {
		title = strings.TrimSpace(rctx.Subject)
	}
	b.WriteString("# " + title + "\n\n")

	if rctx.Category == "studies" {
		if rctx.Semester > 0 {
			b.WriteString(fmt.Sprintf("%s Semestr %d", rctx.University, rctx.Semester))
			if strings.TrimSpace(rctx.Description) != "" && !strings.Contains(rctx.Description, rctx.Subject) {
				b.WriteString(" — " + strings.TrimSpace(rctx.Description))
			}
			b.WriteString("\n\n")
		} else if strings.TrimSpace(rctx.Description) != "" {
			b.WriteString(strings.TrimSpace(rctx.Description) + "\n\n")
		}
	} else if strings.TrimSpace(rctx.Description) != "" {
		b.WriteString(strings.TrimSpace(rctx.Description) + "\n\n")
	} else if rctx.PackageDesc != "" {
		b.WriteString(rctx.PackageDesc + "\n\n")
	}

	if len(rctx.LabEntries) > 0 {
		heading := "## Contents"
		if rctx.Category == "studies" {
			heading = "## Laboratoria i zadania"
		}
		b.WriteString(heading + "\n\n")
		for _, le := range rctx.LabEntries {
			b.WriteString(fmt.Sprintf("- [%s](%s)\n", le.Label, le.RelPath))
		}
		b.WriteString("\n")
	}

	if len(rctx.Scripts) > 0 {
		b.WriteString("## Getting Started\n\n```sh\n")
		maxScripts := len(rctx.Scripts)
		if maxScripts > 5 {
			maxScripts = 5
		}
		for i := 0; i < maxScripts; i++ {
			b.WriteString(fmt.Sprintf("# %s\n%s\n", rctx.Scripts[i].Name, rctx.Scripts[i].Command))
		}
		b.WriteString("```\n")
	}

	return strings.TrimRight(b.String(), "\n") + "\n"
}

// BuildFullAIPrompt combines the prompt instructions with structured repository context.
func BuildFullAIPrompt(rctx ProjectReadmeContext, customPrompt string) string {
	base := strings.TrimSpace(customPrompt)
	if base == "" {
		base = DefaultReadmePrompt
	}
	var b strings.Builder
	b.WriteString(base)
	b.WriteString("\n\n---\n## Repository Context\n\n")
	b.WriteString(fmt.Sprintf("- Name: %s\n", rctx.Name))
	if rctx.Category != "" {
		b.WriteString(fmt.Sprintf("- Category: %s\n", rctx.Category))
	}
	if rctx.Semester > 0 {
		b.WriteString(fmt.Sprintf("- Semester: %s Semestr %d\n", rctx.University, rctx.Semester))
	}
	if rctx.Subject != "" {
		b.WriteString(fmt.Sprintf("- Subject / Full Name: %s\n", rctx.Subject))
	}
	if rctx.Description != "" {
		b.WriteString(fmt.Sprintf("- Description: %s\n", rctx.Description))
	}
	if rctx.PackageDesc != "" {
		b.WriteString(fmt.Sprintf("- package.json description: %s\n", rctx.PackageDesc))
	}
	if len(rctx.Scripts) > 0 {
		b.WriteString("\n### Detected Runnable Scripts\n")
		for _, s := range rctx.Scripts {
			b.WriteString(fmt.Sprintf("- %s: `%s` (%s)\n", s.Name, s.Command, s.Source))
		}
	}
	if len(rctx.TreePaths) > 0 {
		b.WriteString("\n### File Tree (depth <= 2, heavy artifacts excluded)\n```\n")
		for _, p := range rctx.TreePaths {
			b.WriteString(p + "\n")
		}
		b.WriteString("```\n")
	}
	if len(rctx.RecentCommits) > 0 {
		b.WriteString("\n### Recent Commit Messages\n")
		for _, c := range rctx.RecentCommits {
			b.WriteString("- " + c + "\n")
		}
	}
	if strings.TrimSpace(rctx.ExistingReadme) != "" {
		b.WriteString("\n### Existing README.md (for reference / improvement)\n```markdown\n")
		b.WriteString(strings.TrimSpace(rctx.ExistingReadme))
		b.WriteString("\n```\n")
	}
	return b.String()
}

// BuildSmartGitignore generates a safe .gitignore for the project's detected stacks.
func BuildSmartGitignore(stacks []string) string {
	var b strings.Builder
	b.WriteString("# Secrets & environment\n.env\n.env.*\n!.env.example\n\n# OS & editor files\n.DS_Store\nThumbs.db\ndesktop.ini\n.vscode/*\n!.vscode/extensions.json\n.idea/\n")

	set := map[string]bool{}
	for _, s := range stacks {
		set[strings.ToLower(strings.TrimSpace(s))] = true
	}

	if set["node"] || set["nextjs"] || set["react"] || set["typescript"] {
		b.WriteString("\n# Node / Web\nnode_modules/\ndist/\n.next/\nout/\n*.log\n")
	}
	if set["python"] {
		b.WriteString("\n# Python\n.venv/\nvenv/\n__pycache__/\n*.py[cod]\n.ipynb_checkpoints/\n.pytest_cache/\n")
	}
	if set["unity"] {
		b.WriteString("\n# Unity\n[Ll]ibrary/\n[Tt]emp/\n[Oo]bj/\n[Bb]uild/\n[Bb]uilds/\n[Ll]ogs/\n[Uu]ser[Ss]ettings/\n*.csproj\n*.sln\n")
	}
	if set["dotnet"] && !set["unity"] {
		b.WriteString("\n# .NET\nbin/\nobj/\n*.user\n")
	}
	if set["go"] {
		b.WriteString("\n# Go\nbin/\n*.exe\n*.test\n*.out\n")
	}
	if set["rust"] {
		b.WriteString("\n# Rust\ntarget/\n")
	}
	if set["cpp"] {
		b.WriteString("\n# C/C++\nbuild/\ncmake-build-*/\n*.o\n*.obj\n*.exe\n")
	}
	if set["java"] {
		b.WriteString("\n# Java\ntarget/\n*.class\n.gradle/\n")
	}
	if set["latex"] {
		b.WriteString("\n# LaTeX\n*.aux\n*.log\n*.out\n*.toc\n*.bbl\n*.blg\n*.fls\n*.fdb_latexmk\n*.synctex.gz\n")
	}
	return b.String()
}
