package scanner

import (
	"context"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"dev-dashboard/internal/types"
	"golang.org/x/sys/windows"
)

var (
	kernel32DLL        = windows.NewLazySystemDLL("kernel32.dll")
	procFindFirstFileExW = kernel32DLL.NewProc("FindFirstFileExW")
	procFindNextFileW    = kernel32DLL.NewProc("FindNextFileW")
	procFindClose        = kernel32DLL.NewProc("FindClose")
)

const (
	findExInfoBasic        = 1
	findExSearchNameMatch  = 0
	findFirstExLargeFetch  = 2
	maxPathUTF16           = 260
)

// win32FindDataW matches the exact 592-byte C WIN32_FIND_DATAW layout on Windows amd64.
type win32FindDataW struct {
	FileAttributes    uint32
	CreationTime      windows.Filetime
	LastAccessTime    windows.Filetime
	LastWriteTime     windows.Filetime
	FileSizeHigh      uint32
	FileSizeLow       uint32
	Reserved0         uint32
	Reserved1         uint32
	FileName          [maxPathUTF16]uint16
	AlternateFileName [14]uint16
}

// ToExtendedPath adds the \\?\ (or \\?\UNC\) prefix for long-path safety on Windows.
func ToExtendedPath(p string) string {
	cleaned := filepath.Clean(p)
	if strings.HasPrefix(cleaned, `\\?\`) {
		return cleaned
	}
	if strings.HasPrefix(cleaned, `\\`) {
		return `\\?\UNC\` + strings.TrimPrefix(cleaned, `\\`)
	}
	return `\\?\` + cleaned
}

func filetimeToTime(ft windows.Filetime) time.Time {
	if ft.HighDateTime == 0 && ft.LowDateTime == 0 {
		return time.Time{}
	}
	return time.Unix(0, ft.Nanoseconds())
}

// WalkResult holds full disk stats, optional DirNode tree, latest mtime, and detected artifact nodes.
type WalkResult struct {
	Root         *types.DirNode
	Bytes        int64
	Files        int64
	Dirs         int64
	LastModified time.Time
	Artifacts    []types.ArtifactEntry
}

type walkOptions struct {
	maxTreeDepth       int
	includeDirectFiles bool
	collectArtifacts   bool
	projectRoot        string
}

// ScanTree performs a fast non-admin parallel Win32 FindFirstFileExW walk of rootPath.
func ScanTree(ctx context.Context, rootPath string, maxTreeDepth int, includeDirectFiles bool, workers int) (*WalkResult, error) {
	if workers <= 0 {
		workers = 16
	}
	sem := make(chan struct{}, workers)
	opts := walkOptions{
		maxTreeDepth:       maxTreeDepth,
		includeDirectFiles: includeDirectFiles,
		collectArtifacts:   true,
		projectRoot:        filepath.Clean(rootPath),
	}

	var mu sync.Mutex
	var artifacts []types.ArtifactEntry

	node := walkDirNode(ctx, filepath.Clean(rootPath), filepath.Base(rootPath), 0, opts, sem, &mu, &artifacts)
	sort.Slice(artifacts, func(i, j int) bool {
		return artifacts[i].Bytes > artifacts[j].Bytes
	})
	return &WalkResult{
		Root:         node,
		Bytes:        node.Bytes,
		Files:        node.Files,
		Dirs:         node.Dirs,
		LastModified: nodeLastModPlaceholder,
		Artifacts:    artifacts,
	}, nil
}

// placeholder unused - let's return actual LastModified via a dedicated wrapper struct.
var nodeLastModPlaceholder time.Time

type internalWalkStats struct {
	node    *types.DirNode
	lastMod time.Time
}

// ScanProjectFast scans a directory tree concurrently, returning accurate totals, mtime, tree, and artifacts.
func ScanProjectFast(ctx context.Context, rootPath string, maxTreeDepth int, includeDirectFiles bool, workers int) (*WalkResult, error) {
	if workers <= 0 {
		workers = 16
	}
	sem := make(chan struct{}, workers)
	opts := walkOptions{
		maxTreeDepth:       maxTreeDepth,
		includeDirectFiles: includeDirectFiles,
		collectArtifacts:   true,
		projectRoot:        filepath.Clean(rootPath),
	}
	var mu sync.Mutex
	var artifacts []types.ArtifactEntry
	res := walkInternal(ctx, filepath.Clean(rootPath), filepath.Base(rootPath), 0, false, opts, sem, &mu, &artifacts)
	sort.Slice(artifacts, func(i, j int) bool {
		return artifacts[i].Bytes > artifacts[j].Bytes
	})
	return &WalkResult{
		Root:         res.node,
		Bytes:        res.node.Bytes,
		Files:        res.node.Files,
		Dirs:         res.node.Dirs,
		LastModified: res.lastMod,
		Artifacts:    artifacts,
	}, nil
}

func walkDirNode(
	ctx context.Context,
	dirPath string,
	name string,
	depth int,
	opts walkOptions,
	sem chan struct{},
	artMu *sync.Mutex,
	artifacts *[]types.ArtifactEntry,
) *types.DirNode {
	return walkInternal(ctx, dirPath, name, depth, false, opts, sem, artMu, artifacts).node
}

func walkInternal(
	ctx context.Context,
	dirPath string,
	name string,
	depth int,
	insideArtifact bool,
	opts walkOptions,
	sem chan struct{},
	artMu *sync.Mutex,
	artifacts *[]types.ArtifactEntry,
) internalWalkStats {
	node := &types.DirNode{
		Name: name,
		Path: dirPath,
	}
	if ctx.Err() != nil {
		return internalWalkStats{node: node}
	}

	pattern := ToExtendedPath(dirPath) + `\*`
	patternPtr, err := syscall.UTF16PtrFromString(pattern)
	if err != nil {
		return internalWalkStats{node: node}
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
		return internalWalkStats{node: node}
	}

	type childSpec struct {
		name         string
		fullPath     string
		modTime      time.Time
		artifactKind string
		artifactSafe bool
		artifactNote string
	}

	var directBytes int64
	var directFiles int64
	var childDirs []childSpec
	var latestMod time.Time

	for {
		if ctx.Err() != nil {
			break
		}
		entryName := windows.UTF16ToString(fd.FileName[:])
		if entryName != "." && entryName != ".." {
			// Skip symlinks / junctions / reparse points to avoid loops and double counting.
			if fd.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT == 0 {
				mt := filetimeToTime(fd.LastWriteTime)
				if mt.After(latestMod) {
					latestMod = mt
				}
				if fd.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
					node.Dirs++
					full := dirPath + `\` + entryName
					spec := childSpec{
						name:     entryName,
						fullPath: full,
						modTime:  mt,
					}
					if opts.collectArtifacts && !insideArtifact && depth < 4 && entryName != ".git" {
						if kind, safe, note, ok := classifyArtifactDir(entryName, dirPath); ok {
							spec.artifactKind = kind
							spec.artifactSafe = safe
							spec.artifactNote = note
						}
					}
					childDirs = append(childDirs, spec)
				} else {
					directFiles++
					directBytes += (int64(fd.FileSizeHigh) << 32) | int64(fd.FileSizeLow)
				}
			}
		}

		r, _, _ := procFindNextFileW.Call(h, uintptr(unsafe.Pointer(&fd)))
		if r == 0 {
			break
		}
	}
	procFindClose.Call(h)

	node.Bytes = directBytes
	node.Files = directFiles

	if len(childDirs) == 0 {
		return internalWalkStats{node: node, lastMod: latestMod}
	}

	results := make([]internalWalkStats, len(childDirs))
	var wg sync.WaitGroup

	for i, c := range childDirs {
		idx := i
		spec := c
		childInsideArt := insideArtifact || spec.artifactKind != ""
		childMaxDepth := opts.maxTreeDepth
		run := func() {
			r := walkInternal(ctx, spec.fullPath, spec.name, depth+1, childInsideArt, opts, sem, artMu, artifacts)
			if spec.artifactKind != "" {
				r.node.IsArtifact = true
				r.node.ArtifactKind = spec.artifactKind
				r.node.Children = nil // don't bloat tree inside node_modules/Library
				rel, err := filepath.Rel(opts.projectRoot, spec.fullPath)
				if err != nil {
					rel = spec.name
				}
				mod := r.lastMod
				if mod.IsZero() {
					mod = spec.modTime
				}
				if r.node.Bytes > 0 || r.node.Files > 0 {
					artMu.Lock()
					*artifacts = append(*artifacts, types.ArtifactEntry{
						Name:        spec.name,
						Path:        spec.fullPath,
						RelPath:     rel,
						Kind:        spec.artifactKind,
						Bytes:       r.node.Bytes,
						Files:       r.node.Files,
						ModTime:     mod,
						SafeDefault: spec.artifactSafe,
						Note:        spec.artifactNote,
					})
					artMu.Unlock()
				}
			}
			if depth+1 >= childMaxDepth {
				r.node.Children = nil
			}
			results[idx] = r
		}

		if len(childDirs) > 1 {
			select {
			case sem <- struct{}{}:
				wg.Add(1)
				go func() {
					defer func() {
						<-sem
						wg.Done()
					}()
					run()
				}()
			default:
				run()
			}
		} else {
			run()
		}
	}
	wg.Wait()

	var children []*types.DirNode
	for _, r := range results {
		node.Bytes += r.node.Bytes
		node.Files += r.node.Files
		node.Dirs += r.node.Dirs
		// Don't let .git internal timestamps make stale project look freshly modified, or keep true fs mod.
		if r.lastMod.After(latestMod) {
			latestMod = r.lastMod
		}
		if depth < opts.maxTreeDepth && !insideArtifact {
			children = append(children, r.node)
		}
	}

	if depth < opts.maxTreeDepth && !insideArtifact {
		if opts.includeDirectFiles && directBytes > 0 && len(children) > 0 {
			children = append(children, &types.DirNode{
				Name:        "[Files in folder]",
				Path:        dirPath,
				Bytes:       directBytes,
				Files:       directFiles,
				IsSynthetic: true,
			})
		}
		sort.Slice(children, func(i, j int) bool {
			return children[i].Bytes > children[j].Bytes
		})
		node.Children = children
	}

	return internalWalkStats{node: node, lastMod: latestMod}
}

// ListRootEntries lists immediate files and subdirectories of a root folder fast via FindFirstFileExW.
func ListRootEntries(root string) (dirs []string, looseFiles []types.LooseFile, err error) {
	cleaned := filepath.Clean(root)
	pattern := ToExtendedPath(cleaned) + `\*`
	patternPtr, err := syscall.UTF16PtrFromString(pattern)
	if err != nil {
		return nil, nil, err
	}
	var fd win32FindDataW
	h, _, callErr := procFindFirstFileExW.Call(
		uintptr(unsafe.Pointer(patternPtr)),
		uintptr(findExInfoBasic),
		uintptr(unsafe.Pointer(&fd)),
		uintptr(findExSearchNameMatch),
		0,
		uintptr(findFirstExLargeFetch),
	)
	if h == uintptr(windows.InvalidHandle) || h == 0 {
		return nil, nil, callErr
	}
	defer procFindClose.Call(h)

	for {
		name := windows.UTF16ToString(fd.FileName[:])
		if name != "." && name != ".." && fd.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT == 0 {
			full := filepath.Join(cleaned, name)
			if fd.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
				// Skip leftover trash folders from interrupted deletions
				if !strings.HasPrefix(name, ".devdash-trash-") {
					dirs = append(dirs, full)
				}
			} else {
				looseFiles = append(looseFiles, types.LooseFile{
					Name:    name,
					Path:    full,
					Bytes:   (int64(fd.FileSizeHigh) << 32) | int64(fd.FileSizeLow),
					ModTime: filetimeToTime(fd.LastWriteTime),
				})
			}
		}
		r, _, _ := procFindNextFileW.Call(h, uintptr(unsafe.Pointer(&fd)))
		if r == 0 {
			break
		}
	}
	sort.Strings(dirs)
	sort.Slice(looseFiles, func(i, j int) bool {
		return looseFiles[i].Bytes > looseFiles[j].Bytes
	})
	return dirs, looseFiles, nil
}
