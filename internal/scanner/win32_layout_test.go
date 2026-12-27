//go:build windows

package scanner

import (
	"testing"
	"unsafe"
)

func TestWin32FindDataLayout(t *testing.T) {
	if got := unsafe.Sizeof(win32FindDataW{}); got != 592 {
		t.Fatalf("expected WIN32_FIND_DATAW size 592, got %d", got)
	}
}
