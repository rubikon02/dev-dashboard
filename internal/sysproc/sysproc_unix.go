//go:build !windows

package sysproc

import "os/exec"

// HideWindow is a no-op on macOS and Linux.
func HideWindow(_ *exec.Cmd) {}

// SetDetached is a no-op on macOS and Linux.
func SetDetached(_ *exec.Cmd) {}
