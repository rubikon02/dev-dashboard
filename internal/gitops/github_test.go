package gitops

import (
	"reflect"
	"testing"
)

func TestComputeRepoHealth(t *testing.T) {
	score, missing := ComputeRepoHealth(true, true, true, false, false)
	if score != 100 || len(missing) != 0 {
		t.Fatalf("expected 100 / empty, got %d / %v", score, missing)
	}

	score2, missing2 := ComputeRepoHealth(false, false, false, true, true)
	want := []string{"description", "topics", "readme", "clean_tabs"}
	if score2 != 0 || !reflect.DeepEqual(missing2, want) {
		t.Fatalf("expected 0 / %v, got %d / %v", want, score2, missing2)
	}

	score3, missing3 := ComputeRepoHealth(true, true, false, false, false)
	if score3 != 70 || !reflect.DeepEqual(missing3, []string{"readme"}) {
		t.Fatalf("expected 70 / [readme], got %d / %v", score3, missing3)
	}
}

func TestSanitizeTopics(t *testing.T) {
	got := sanitizeTopics([]string{" Studies ", "studies", "Next.js", "C_Sharp", "!!!", "valid-topic-1"})
	want := []string{"studies", "next-js", "c-sharp", "valid-topic-1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("sanitizeTopics = %v, want %v", got, want)
	}
}
