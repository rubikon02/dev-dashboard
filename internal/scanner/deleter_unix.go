//go:build !windows

package scanner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"dev-dashboard/internal/config"
	"dev-dashboard/internal/types"
	"github.com/google/uuid"
)

// Deleter enforces path safety guards and runs atomic-rename + background deletion on macOS/Linux.
type Deleter struct {
	rootDirs []string
	selfPath string
	mu       sync.Mutex
	emitFn   func(types.DeleteProgressEvent)
}

func NewDeleter(rootDirs []string, selfPath string, emitFn func(types.DeleteProgressEvent)) *Deleter {
	return &Deleter{
		rootDirs: rootDirs,
		selfPath: selfPath,
		emitFn:   emitFn,
	}
}

func (d *Deleter) UpdateRoots(rootDirs []string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.rootDirs = append([]string(nil), rootDirs...)
}

func (d *Deleter) ValidateTarget(targetPath string) error {
	cleanTarget := filepath.Clean(targetPath)
	normTarget := config.NormalizePath(cleanTarget)
	if normTarget == "" || normTarget == "/" {
		return errors.New("refusing to delete root or empty path")
	}

	d.mu.Lock()
	roots := append([]string(nil), d.rootDirs...)
	self := d.selfPath
	d.mu.Unlock()

	if self != "" {
		normSelf := config.NormalizePath(self)
		if normTarget == normSelf || isSubpathUnix(normSelf, normTarget) || isSubpathUnix(normTarget, normSelf) {
			return errors.New("protected: refusing to delete dev-dashboard itself or its parent/child directory")
		}
	}

	allowed := false
	for _, r := range roots {
		normRoot := config.NormalizePath(r)
		if normTarget == normRoot {
			return errors.New("protected: refusing to delete workspace root directory")
		}
		if isSubpathUnix(normTarget, normRoot) {
			allowed = true
			break
		}
	}
	if !allowed {
		return fmt.Errorf("protected: path %q is outside configured workspace roots", cleanTarget)
	}
	return nil
}

func isSubpathUnix(childNorm, parentNorm string) bool {
	sep := string(os.PathSeparator)
	if !strings.HasSuffix(parentNorm, sep) {
		parentNorm += sep
	}
	return strings.HasPrefix(childNorm, parentNorm)
}

func (d *Deleter) DeleteFast(ctx context.Context, targetPath string, label string, useRecycleBin bool) (string, error) {
	if err := d.ValidateTarget(targetPath); err != nil {
		return "", err
	}
	cleanTarget := filepath.Clean(targetPath)
	info, err := os.Lstat(cleanTarget)
	if err != nil {
		return "", err
	}

	jobID := uuid.NewString()[:8]
	if label == "" {
		label = filepath.Base(cleanTarget)
	}

	if useRecycleBin {
		go func() {
			err := moveToUnixTrash(cleanTarget)
			if d.emitFn != nil {
				ev := types.DeleteProgressEvent{JobID: jobID, Label: label, Done: true}
				if err != nil {
					ev.Error = err.Error()
				}
				d.emitFn(ev)
			}
		}()
		return jobID, nil
	}

	if !info.IsDir() {
		if err := os.Remove(cleanTarget); err != nil {
			return "", err
		}
		if d.emitFn != nil {
			d.emitFn(types.DeleteProgressEvent{
				JobID:        jobID,
				Label:        label,
				FilesDeleted: 1,
				BytesFreed:   info.Size(),
				Done:         true,
			})
		}
		return jobID, nil
	}

	parent := filepath.Dir(cleanTarget)
	trashPath := filepath.Join(parent, ".devdash-trash-"+jobID)
	if err := os.Rename(cleanTarget, trashPath); err != nil {
		return "", fmt.Errorf("atomic rename failed: %w", err)
	}
	go d.runRemoveJob(ctx, jobID, label, trashPath)
	return jobID, nil
}

func (d *Deleter) SweepLeftoverTrash(ctx context.Context) {
	d.mu.Lock()
	roots := append([]string(nil), d.rootDirs...)
	d.mu.Unlock()
	for _, r := range roots {
		entries, err := os.ReadDir(r)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() && strings.HasPrefix(e.Name(), ".devdash-trash-") {
				go d.runRemoveJob(ctx, "sweep", e.Name(), filepath.Join(r, e.Name()))
			}
		}
	}
}

func (d *Deleter) runRemoveJob(ctx context.Context, jobID, label, trashPath string) {
	var filesDeleted, bytesFreed atomic.Int64
	_ = filepath.WalkDir(trashPath, func(_ string, entry os.DirEntry, err error) error {
		if err != nil || ctx.Err() != nil {
			return nil
		}
		if !entry.IsDir() {
			if info, ierr := entry.Info(); ierr == nil {
				filesDeleted.Add(1)
				bytesFreed.Add(info.Size())
			}
		}
		return nil
	})
	err := os.RemoveAll(trashPath)
	if d.emitFn != nil {
		ev := types.DeleteProgressEvent{
			JobID:        jobID,
			Label:        label,
			FilesDeleted: filesDeleted.Load(),
			BytesFreed:   bytesFreed.Load(),
			Done:         true,
		}
		if err != nil {
			ev.Error = err.Error()
		}
		d.emitFn(ev)
	}
}

func moveToUnixTrash(targetPath string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	var trashDir string
	if runtime.GOOS == "darwin" {
		trashDir = filepath.Join(home, ".Trash")
	} else {
		xdg := os.Getenv("XDG_DATA_HOME")
		if xdg == "" {
			xdg = filepath.Join(home, ".local", "share")
		}
		trashDir = filepath.Join(xdg, "Trash", "files")
	}
	if err := os.MkdirAll(trashDir, 0o755); err != nil {
		return fmt.Errorf("trash directory unavailable: %w", err)
	}
	base := filepath.Base(targetPath)
	dest := filepath.Join(trashDir, base)
	if _, err := os.Lstat(dest); err == nil {
		dest = filepath.Join(trashDir, fmt.Sprintf("%s-%d", base, time.Now().Unix()))
	}
	return os.Rename(targetPath, dest)
}
