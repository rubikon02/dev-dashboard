package launcher

import (
	"runtime"
	"testing"

	"dev-dashboard/internal/types"
)

func TestDetectIDEsAndJetBrainsSelection(t *testing.T) {
	ides := DetectIDEs(nil)
	if len(ides) == 0 {
		t.Fatal("expected detected IDEs slice")
	}

	var seenExplorer, seenTerminal bool
	var hasExplorer, hasTerminal bool
	for _, ide := range ides {
		if ide.ID == "explorer" {
			seenExplorer = true
			hasExplorer = ide.Found
		}
		if ide.ID == "terminal" {
			seenTerminal = true
			hasTerminal = ide.Found
		}
	}
	if !seenExplorer || !seenTerminal {
		t.Fatalf("expected explorer (seen=%v) and terminal (seen=%v) entries", seenExplorer, seenTerminal)
	}
	if (runtime.GOOS == "windows" || runtime.GOOS == "darwin") && (!hasExplorer || !hasTerminal) {
		t.Fatalf("expected explorer=%v and terminal=%v to be detected", hasExplorer, hasTerminal)
	}

	mock := []types.DetectedIDE{
		{ID: "rider", Kind: "jetbrains", Found: true, Path: "Rider.cmd"},
		{ID: "webstorm", Kind: "jetbrains", Found: true, Path: "webstorm.cmd"},
		{ID: "pycharm", Kind: "jetbrains", Found: true, Path: "pycharm.cmd"},
	}
	if jb, ok := PickJetBrainsForStacks([]string{"unity", "dotnet"}, mock); !ok || jb.ID != "rider" {
		t.Fatalf("expected rider for unity/dotnet, got %+v ok=%v", jb, ok)
	}
	if jb, ok := PickJetBrainsForStacks([]string{"node", "react"}, mock); !ok || jb.ID != "webstorm" {
		t.Fatalf("expected webstorm for node/react, got %+v ok=%v", jb, ok)
	}
	if jb, ok := PickJetBrainsForStacks([]string{"python"}, mock); !ok || jb.ID != "pycharm" {
		t.Fatalf("expected pycharm for python, got %+v ok=%v", jb, ok)
	}
}
