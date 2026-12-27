package tools

import (
	"reflect"
	"testing"

	"dev-dashboard/internal/types"
)

func TestParseGHAuthStatus(t *testing.T) {
	sample := `github.com
  ✓ Logged in to github.com account octocat (keyring)
  - Active account: true
  - Token scopes: 'gist', 'read:org', 'repo', 'workflow'
`
	acct, scopes := ParseGHAuthStatus(sample)
	if acct != "octocat" {
		t.Fatalf("expected account octocat, got %q", acct)
	}
	want := []string{"gist", "read:org", "repo", "workflow"}
	if !reflect.DeepEqual(scopes, want) {
		t.Fatalf("scopes = %v, want %v", scopes, want)
	}
}

func TestCleanMarkdownOutput(t *testing.T) {
	in := "```markdown\n# Hello\n\nWorld\n```\n"
	want := "# Hello\n\nWorld\n"
	if got := CleanMarkdownOutput(in); got != want {
		t.Fatalf("CleanMarkdownOutput = %q, want %q", got, want)
	}

	plain := "  # Title\nBody  "
	if got := CleanMarkdownOutput(plain); got != "# Title\nBody\n" {
		t.Fatalf("unexpected plain result: %q", got)
	}
}

func TestSelectActiveAICLI(t *testing.T) {
	list := []types.ToolStatus{
		{ID: "gemini", Kind: "ai", Installed: false},
		{ID: "claude", Kind: "ai", Installed: true},
		{ID: "codex", Kind: "ai", Installed: true},
	}
	if got := SelectActiveAICLI("auto", "", list); got != "claude" {
		t.Fatalf("expected claude, got %q", got)
	}
	if got := SelectActiveAICLI("codex", "", list); got != "codex" {
		t.Fatalf("expected codex, got %q", got)
	}
	if got := SelectActiveAICLI("gemini", "", list); got != "claude" {
		t.Fatalf("expected fallback to claude, got %q", got)
	}
	if got := SelectActiveAICLI("custom", "my-ai --stdin", list); got != "custom" {
		t.Fatalf("expected custom, got %q", got)
	}
}
