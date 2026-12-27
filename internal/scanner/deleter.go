//go:build windows

package scanner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"dev-dashboard/internal/config"
	"dev-dashboard/internal/types"
	"github.com/google/uuid"
	"golang.org/x/sys/windows"
)

var (
	shell32DLL         = windows.NewLazySystemDLL("shell32.dll")
	procSHFileOpW      = shell32DLL.NewProc("SHFileOperationW")
)

const (
	foDelete          = 0x0003
	fofSilent         = 0x0004
	fofNoConfirmation = 0x0010
	fofAllowUndo      = 0x0040
	fofNoErrorUI      = 0x0400
)

type shFileOpStructW struct {
	hwnd                  uintptr
	wFunc                 uint32
	pFrom                 *uint16
	pTo                   *uint16
	fFlags                uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

// Deleter enforces path safety guards and runs atomic-rename + fast parallel Win32 background deletion.
type Deleter struct {
	rootDirs []string
	selfPath string
	mu       sync.Mutex
	emitFn   func(types.DeleteProgressEvent)
}

// NewDeleter creates a Deleter guarded by configured root directories and self-protection path.
func NewDeleter(rootDirs []string, selfPath string, emitFn func(types.DeleteProgressEvent)) *Deleter {
	return &Deleter{
		rootDirs: rootDirs,
		selfPath: selfPath,
		emitFn:   emitFn,
	}
}

// UpdateRoots updates allowed workspace roots safely.
func (d *Deleter) UpdateRoots(rootDirs []string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.rootDirs = append([]string(nil), rootDirs...)
}

// ValidateTarget ensures targetPath is strictly inside a configured RootDir and never touches SelfProjectPath or a RootDir itself.
func (d *Deleter) ValidateTarget(targetPath string) error {
	cleanTarget := filepath.Clean(targetPath)
	normTarget := config.NormalizePath(cleanTarget)
	if normTarget == "" || len(normTarget) <= 3 {
		return errors.New("refusing to delete drive root or empty path")
	}

	d.mu.Lock()
	roots := append([]string(nil), d.rootDirs...)
	self := d.selfPath
	d.mu.Unlock()

	if self != "" {
		normSelf := config.NormalizePath(self)
		if normTarget == normSelf || isSubpath(normSelf, normTarget) || isSubpath(normTarget, normSelf) {
			return errors.New("protected: refusing to delete dev-dashboard itself or its parent/child directory")
		}
	}

	allowed := false
	for _, r := range roots {
		normRoot := config.NormalizePath(r)
		if normTarget == normRoot {
			return errors.New("protected: refusing to delete workspace root directory")
		}
		if isSubpath(normTarget, normRoot) {
			allowed = true
			break
		}
	}
	if !allowed {
		return fmt.Errorf("protected: path %q is outside configured workspace roots", cleanTarget)
	}
	return nil
}

func isSubpath(childNorm, parentNorm string) bool {
	if !strings.HasSuffix(parentNorm, `\`) {
		parentNorm += `\`
	}
	return strings.HasPrefix(childNorm, parentNorm)
}

// DeleteFast moves targetPath to a sibling .devdash-trash-<id> atomically in ~1ms, then deletes it concurrently in background.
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
		go d.runRecycleBinJob(jobID, label, cleanTarget)
		return jobID, nil
	}

	if !info.IsDir() {
		if err := deleteSingleFile(cleanTarget); err != nil {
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
		return "", fmt.Errorf("atomic rename failed (close open files/IDEs holding locks): %w", err)
	}

	go d.runParallelDeleteJob(ctx, jobID, label, trashPath)
	return jobID, nil
}

// SweepLeftoverTrash removes any leftover .devdash-trash-* folders in configured root dirs on startup.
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
				trashPath := filepath.Join(r, e.Name())
				go d.runParallelDeleteJob(ctx, "sweep", e.Name(), trashPath)
			}
		}
	}
}

func (d *Deleter) runRecycleBinJob(jobID, label, targetPath string) {
	err := moveToRecycleBin(targetPath)
	if d.emitFn != nil {
		ev := types.DeleteProgressEvent{
			JobID: jobID,
			Label: label,
			Done:  true,
		}
		if err != nil {
			ev.Error = err.Error()
		}
		d.emitFn(ev)
	}
}

func (d *Deleter) runParallelDeleteJob(ctx context.Context, jobID, label, trashPath string) {
	var filesDeleted atomic.Int64
	var bytesFreed atomic.Int64

	doneTicker := make(chan struct{})
	if d.emitFn != nil {
		go func() {
			t := time.NewTicker(150 * time.Millisecond)
			defer t.Stop()
			for {
				select {
				case <-doneTicker:
					return
				case <-t.C:
					d.emitFn(types.DeleteProgressEvent{
						JobID:        jobID,
						Label:        label,
						FilesDeleted: filesDeleted.Load(),
						BytesFreed:   bytesFreed.Load(),
						Done:         false,
					})
				}
			}
		}()
	}

	sem := make(chan struct{}, 16)
	err := deleteDirRecursive(ctx, trashPath, sem, &filesDeleted, &bytesFreed)
	close(doneTicker)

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

func deleteDirRecursive(ctx context.Context, dirPath string, sem chan struct{}, filesDeleted *atomic.Int64, bytesFreed *atomic.Int64) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	pattern := ToExtendedPath(dirPath) + `\*`
	patternPtr, err := syscall.UTF16PtrFromString(pattern)
	if err != nil {
		return err
	}

	var fd win32FindDataW
	h, _, _ := procFindFirstFileExW.Call(
		uintptr(unsafe.Pointer(patternPtr)),
		uintptr(findExInfoBasic),
		uintptr(unsafe.Pointer(&fd)),
		uintptr(findExSearchNameMatch),
		0,
		uintptr(findFirstExLargeFetch),
	)
	if h == uintptr(windows.InvalidHandle) || h == 0 {
		return removeEmptyDir(dirPath)
	}

	var subDirs []string
	var fileNames []string
	var fileSizes []int64

	for {
		name := windows.UTF16ToString(fd.FileName[:])
		if name != "." && name != ".." {
			full := dirPath + `\` + name
			if fd.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
				// Remove junction/symlink entry directly without recursing into its target!
				if fd.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
					_ = removeEmptyDir(full)
				} else {
					_ = deleteSingleFile(full)
				}
			} else if fd.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
				subDirs = append(subDirs, full)
			} else {
				fileNames = append(fileNames, full)
				fileSizes = append(fileSizes, (int64(fd.FileSizeHigh)<<32)|int64(fd.FileSizeLow))
			}
		}
		r, _, _ := procFindNextFileW.Call(h, uintptr(unsafe.Pointer(&fd)))
		if r == 0 {
			break
		}
	}
	procFindClose.Call(h)

	var firstErr error
	var errMu sync.Mutex
	setErr := func(e error) {
		if e == nil {
			return
		}
		errMu.Lock()
		if firstErr == nil {
			firstErr = e
		}
		errMu.Unlock()
	}

	// Delete files in this directory
	for i, fp := range fileNames {
		if err := deleteSingleFile(fp); err != nil {
			setErr(err)
		} else {
			filesDeleted.Add(1)
			bytesFreed.Add(fileSizes[i])
		}
	}

	// Delete subdirectories concurrently using non-blocking semaphore acquire
	var wg sync.WaitGroup
	for _, sub := range subDirs {
		s := sub
		if len(subDirs) > 1 {
			select {
			case sem <- struct{}{}:
				wg.Add(1)
				go func() {
					defer func() {
						<-sem
						wg.Done()
					}()
					setErr(deleteDirRecursive(ctx, s, sem, filesDeleted, bytesFreed))
				}()
			default:
				setErr(deleteDirRecursive(ctx, s, sem, filesDeleted, bytesFreed))
			}
		} else {
			setErr(deleteDirRecursive(ctx, s, sem, filesDeleted, bytesFreed))
		}
	}
	wg.Wait()

	if err := removeEmptyDir(dirPath); err != nil {
		setErr(err)
	}
	return firstErr
}

func deleteSingleFile(filePath string) error {
	ext := ToExtendedPath(filePath)
	p, err := syscall.UTF16PtrFromString(ext)
	if err != nil {
		return err
	}
	if err := windows.DeleteFile(p); err != nil {
		// Clear readonly/hidden/system attributes (common in .git/objects/pack/*) and retry
		_ = windows.SetFileAttributes(p, windows.FILE_ATTRIBUTE_NORMAL)
		return windows.DeleteFile(p)
	}
	return nil
}

func removeEmptyDir(dirPath string) error {
	ext := ToExtendedPath(dirPath)
	p, err := syscall.UTF16PtrFromString(ext)
	if err != nil {
		return err
	}
	if err := windows.RemoveDirectory(p); err != nil {
		_ = windows.SetFileAttributes(p, windows.FILE_ATTRIBUTE_NORMAL)
		return windows.RemoveDirectory(p)
	}
	return nil
}

func moveToRecycleBin(targetPath string) error {
	// SHFileOperationW expects double-null-terminated UTF-16 string
	u16, err := syscall.UTF16FromString(filepath.Clean(targetPath))
	if err != nil {
		return err
	}
	u16 = append(u16, 0)
	op := shFileOpStructW{
		wFunc:  foDelete,
		pFrom:  &u16[0],
		fFlags: fofAllowUndo | fofNoConfirmation | fofSilent | fofNoErrorUI,
	}
	ret, _, callErr := procSHFileOpW.Call(uintptr(unsafe.Pointer(&op)))
	if ret != 0 {
		return fmt.Errorf("recycle bin operation failed (code %d: %v)", ret, callErr)
	}
	if op.fAnyOperationsAborted != 0 {
		return errors.New("recycle bin operation aborted")
	}
	return nil
}
