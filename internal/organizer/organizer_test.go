package organizer

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"dev-dashboard/internal/config"
	"dev-dashboard/internal/types"
)

func TestClassifyProjectHints(t *testing.T) {
	aghCfg := types.AppConfig{UniversityLabel: "AGH", UniversityTag: "agh"}
	neutralCfg := types.AppConfig{}
	cases := []struct {
		name  string
		owner string
		desc  string
		cfg   types.AppConfig
		cat   string
		sem   int
		subj  string
	}{
		{"mirsw", "student", "", aghCfg, "studies", 9, "Multimedialne i responsywne strony WWW"},
		{"mirsw", "student", "", neutralCfg, "personal", 0, ""},
		{"custom-subject", "student", "AGH Semestr 4", aghCfg, "studies", 4, ""},
		{"acme-coding-task", "student", "", neutralCfg, "learning", 0, ""},
		{"nvim-config", "student", "", neutralCfg, "tools", 0, ""},
		{"my-cool-app", "student", "", neutralCfg, "personal", 0, ""},
		{"shared-proj", "example-org", "", neutralCfg, "team", 0, ""},
	}
	for _, tc := range cases {
		meta, _ := classifyWithHints(tc.name, tc.owner, tc.desc, false, "student", tc.cfg.UniversityTag, localHintsFile{})
		if meta.Category != tc.cat || meta.Semester != tc.sem || meta.Subject != tc.subj {
			t.Errorf("classifyWithHints(%q, %q, tag=%q) = %+v, want cat=%q sem=%d subj=%q", tc.name, tc.owner, tc.cfg.UniversityTag, meta, tc.cat, tc.sem, tc.subj)
		}
	}

	// Verify local hints file overrides cleanly
	local := localHintsFile{
		Orgs: map[string]localHintJSON{
			"my-hackathon-org": {Category: "hackathon"},
		},
		Projects: map[string]localHintJSON{
			"special-course": {Category: "studies", Semester: 5, Subject: "Embedded Systems"},
		},
	}
	if m, _ := classifyWithHints("cool-game", "my-hackathon-org", "", false, "student", "", local); m.Category != "hackathon" {
		t.Errorf("expected local org hint hackathon, got %+v", m)
	}
	if m, _ := classifyWithHints("special-course", "student", "", false, "student", "", local); m.Category != "studies" || m.Semester != 5 {
		t.Errorf("expected local project hint studies sem 5, got %+v", m)
	}
}

func TestBuildSuggestedDescriptionAndTopics(t *testing.T) {
	aghCfg := config.DefaultConfig()
	aghCfg.UniversityLabel = "AGH"
	aghCfg.UniversityTag = "agh"
	meta := types.ProjectMetadata{
		Category: "studies",
		Semester: 9,
		Subject:  "Multimedialne i responsywne strony WWW",
	}
	gotDesc := BuildSuggestedDescription(meta, aghCfg)
	wantDesc := "AGH Semestr 9 — Multimedialne i responsywne strony WWW"
	if gotDesc != wantDesc {
		t.Fatalf("desc = %q, want %q", gotDesc, wantDesc)
	}
	topics := BuildSuggestedTopics(meta, []string{"typescript", "nextjs"}, "HTML", aghCfg)
	wantTopics := []string{"agh", "agh-sem-9", "typescript", "nextjs", "html"}
	if !reflect.DeepEqual(topics, wantTopics) {
		t.Fatalf("topics = %v, want %v", topics, wantTopics)
	}

	// Neutral config should not inject AGH
	neutralCfg := config.DefaultConfig()
	gotNeutralDesc := BuildSuggestedDescription(types.ProjectMetadata{Category: "studies", Semester: 3, Subject: "Databases"}, neutralCfg)
	if gotNeutralDesc != "Semester 3 — Databases" {
		t.Fatalf("neutral desc = %q, want %q", gotNeutralDesc, "Semester 3 — Databases")
	}
}

func TestTemplateReadmeDetectsLabs(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "labs", "lab1"), 0o755)
	_ = os.MkdirAll(filepath.Join(dir, "labs", "lab2"), 0o755)
	_ = os.MkdirAll(filepath.Join(dir, "project"), 0o755)

	cfg := config.DefaultConfig()
	cfg.UniversityLabel = "AGH"
	cfg.UniversityTag = "agh"
	rctx := CollectLocalContext(context.Background(), dir, types.ReadmeGenerateRequest{
		ProjectPath: dir,
		Category:    "studies",
		Semester:    9,
		Subject:     "Multimedialne i responsywne strony WWW",
	}, cfg)

	md := BuildTemplateReadme(rctx)
	if !strings.Contains(md, "# Multimedialne i responsywne strony WWW") {
		t.Fatalf("missing heading in README:\n%s", md)
	}
	if !strings.Contains(md, "AGH Semestr 9") {
		t.Fatalf("missing semester line:\n%s", md)
	}
	if !strings.Contains(md, "labs/lab1/") || !strings.Contains(md, "project/") {
		t.Fatalf("missing lab/project links:\n%s", md)
	}
}

func TestBuildSmartGitignore(t *testing.T) {
	gi := BuildSmartGitignore([]string{"node", "python", "unity"})
	for _, needle := range []string{".env", "node_modules/", ".venv/", "[Ll]ibrary/"} {
		if !strings.Contains(gi, needle) {
			t.Errorf("expected %q in .gitignore:\n%s", needle, gi)
		}
	}
}
