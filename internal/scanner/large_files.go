//go:build windows

package scanner

import (
	"context"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"dev-dashboard/internal/sysproc"
	"dev-dashboard/internal/types"
	"golang.org/x/sys/windows"
)

// ScanLargeFiles walks rootDirs via FindFirstFileExW and returns the largest files >= minBytes.
func ScanLargeFiles(
	ctx context.Context,
	rootDirs []string,
	projects []types.Project,
	minBytes int64,
	limit int,
) []types.LargeFileEntry {
	if minBytes <= 0 {
		minBytes = 50 * 1024 * 1024 // 50 MB default
	}
	if limit <= 0 {
		limit = 100
	}

	var mu sync.Mutex
	results := make([]types.LargeFileEntry, 0)
	sem := make(chan struct{}, 12)

	for _, root := range rootDirs {
		cleaned := filepath.Clean(root)
		walkLargeFiles(ctx, cleaned, minBytes, sem, &mu, &results)
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].Bytes > results[j].Bytes
	})
	if len(results) > limit {
		results = results[:limit]
	}

	// Map each file to its owning project + check git tracking/LFS suitability
	for i := range results {
		p := matchOwningProject(results[i].Path, projects)
		if p != nil {
			results[i].ProjectName = p.Name
			results[i].ProjectPath = p.Path
			results[i].InGitRepo = p.Git.HasGit
			if p.Git.HasGit && !isInsideDirName(results[i].Path, ".git") && !isInsideIgnoredArtifact(results[i].Path) {
				tracked := isFileGitTracked(ctx, p.Path, results[i].Path)
				results[i].IsGitTracked = tracked
				if tracked || results[i].Bytes >= 50*1024*1024 {
					results[i].SuggestLFS = true
				}
			}
		}
	}
	return results
}

func walkLargeFiles(
	ctx context.Context,
	dirPath string,
	minBytes int64,
	sem chan struct{},
	mu *sync.Mutex,
	out *[]types.LargeFileEntry,
) {
	if ctx.Err() != nil {
		return
	}
	pattern := ToExtendedPath(dirPath) + `\*`
	patternPtr, err := syscall.UTF16PtrFromString(pattern)
	if err != nil {
		return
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
		return
	}

	var subDirs []string
	for {
		name := windows.UTF16ToString(fd.FileName[:])
		if name != "." && name != ".." && fd.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT == 0 {
			full := dirPath + `\` + name
			if fd.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
				if !strings.HasPrefix(name, ".devdash-trash-") {
					subDirs = append(subDirs, full)
				}
			} else {
				sz := (int64(fd.FileSizeHigh) << 32) | int64(fd.FileSizeLow)
				if sz >= minBytes {
					mu.Lock()
					*out = append(*out, types.LargeFileEntry{
						Name:    name,
						Path:    full,
						Bytes:   sz,
						ModTime: filetimeToTime(fd.LastWriteTime),
					})
					mu.Unlock()
				}
			}
		}
		r, _, _ := procFindNextFileW.Call(h, uintptr(unsafe.Pointer(&fd)))
		if r == 0 {
			break
		}
	}
	procFindClose.Call(h)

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
					walkLargeFiles(ctx, s, minBytes, sem, mu, out)
				}()
			default:
				walkLargeFiles(ctx, s, minBytes, sem, mu, out)
			}
		} else {
			walkLargeFiles(ctx, s, minBytes, sem, mu, out)
		}
	}
	wg.Wait()
}

func matchOwningProject(filePath string, projects []types.Project) *types.Project {
	lowerFile := strings.ToLower(filepath.Clean(filePath))
	var best *types.Project
	bestLen := -1
	for i := range projects {
		pp := strings.ToLower(filepath.Clean(projects[i].Path))
		if strings.HasPrefix(lowerFile, pp+`\`) && len(pp) > bestLen {
			best = &projects[i]
			bestLen = len(pp)
		}
	}
	return best
}

func isInsideDirName(fullPath, dirName string) bool {
	sep := `\` + strings.ToLower(dirName) + `\`
	return strings.Contains(strings.ToLower(fullPath), sep)
}

func isInsideIgnoredArtifact(fullPath string) bool {
	lower := strings.ToLower(fullPath)
	for _, d := range []string{`\node_modules\`, `\.venv\`, `\venv\`, `\library\`, `\.next\`, `\target\`} {
		if strings.Contains(lower, d) {
			return true
		}
	}
	return false
}

func isFileGitTracked(ctx context.Context, repoPath, fullFilePath string) bool {
	rel, err := filepath.Rel(repoPath, fullFilePath)
	if err != nil {
		return false
	}
	cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "git", "-C", repoPath, "ls-files", "--error-unmatch", filepath.ToSlash(rel))
	sysproc.HideWindow(cmd)
	return cmd.Run() == nil
}
