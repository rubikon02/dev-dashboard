//go:build !windows

package scanner

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"dev-dashboard/internal/types"
)

// ToExtendedPath is a no-op on macOS and Linux.
func ToExtendedPath(p string) string {
	return filepath.Clean(p)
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

// ScanProjectFast scans a directory tree concurrently using os.ReadDir on macOS/Linux.
func ScanProjectFast(ctx context.Context, rootPath string, maxTreeDepth int, includeDirectFiles bool, workers int) (*WalkResult, error) {
	if workers <= 0 {
		workers = 8
	}
	sem := make(chan struct{}, workers)
	cleanRoot := filepath.Clean(rootPath)
	var mu sync.Mutex
	artifacts := make([]types.ArtifactEntry, 0)
	node, lastMod := walkUnixDir(ctx, cleanRoot, filepath.Base(cleanRoot), 0, maxTreeDepth, includeDirectFiles, false, cleanRoot, sem, &mu, &artifacts)
	sort.Slice(artifacts, func(i, j int) bool {
		return artifacts[i].Bytes > artifacts[j].Bytes
	})
	return &WalkResult{
		Root:         node,
		Bytes:        node.Bytes,
		Files:        node.Files,
		Dirs:         node.Dirs,
		LastModified: lastMod,
		Artifacts:    artifacts,
	}, nil
}

func walkUnixDir(
	ctx context.Context,
	dirPath, dirName string,
	depth, maxTreeDepth int,
	includeDirectFiles, insideArtifact bool,
	projectRoot string,
	sem chan struct{},
	mu *sync.Mutex,
	artifacts *[]types.ArtifactEntry,
) (*types.DirNode, time.Time) {
	node := &types.DirNode{
		Name: dirName,
		Path: dirPath,
	}
	if ctx.Err() != nil {
		return node, time.Time{}
	}

	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return node, time.Time{}
	}

	var latestMod time.Time
	var directBytes, directFiles int64
	type subJob struct {
		name string
		path string
		kind string
		safe bool
		note string
		isArt bool
	}
	var subs []subJob

	for _, e := range entries {
		name := e.Name()
		if e.Type()&os.ModeSymlink != 0 {
			continue
		}
		full := filepath.Join(dirPath, name)
		if e.IsDir() {
			if strings.HasPrefix(name, ".devdash-trash-") {
				continue
			}
			sj := subJob{name: name, path: full}
			if !insideArtifact && depth < 4 {
				if kind, safe, note, ok := classifyArtifactDir(name, dirPath); ok {
					sj.isArt = true
					sj.kind = kind
					sj.safe = safe
					sj.note = note
				}
			}
			subs = append(subs, sj)
		} else {
			info, ierr := e.Info()
			if ierr != nil {
				continue
			}
			directBytes += info.Size()
			directFiles++
			if info.ModTime().After(latestMod) {
				latestMod = info.ModTime()
			}
		}
	}

	node.Bytes += directBytes
	node.Files += directFiles

	if includeDirectFiles && directBytes > 0 && depth <= maxTreeDepth {
		node.Children = append(node.Children, &types.DirNode{
			Name:        "[Files in folder]",
			Path:        dirPath,
			Bytes:       directBytes,
			Files:       directFiles,
			IsSynthetic: true,
		})
	}

	type subRes struct {
		node    *types.DirNode
		lastMod time.Time
		job     subJob
	}
	results := make([]subRes, len(subs))
	var wg sync.WaitGroup
	for i, sj := range subs {
		idx := i
		job := sj
		nextInside := insideArtifact || job.isArt
		run := func() {
			cn, cm := walkUnixDir(ctx, job.path, job.name, depth+1, maxTreeDepth, includeDirectFiles, nextInside, projectRoot, sem, mu, artifacts)
			cn.IsArtifact = job.isArt
			cn.ArtifactKind = job.kind
			results[idx] = subRes{node: cn, lastMod: cm, job: job}
		}
		if len(subs) > 1 && depth < 2 {
			select {
			case sem <- struct{}{}:
				wg.Add(1)
				go func() {
					defer func() { <-sem; wg.Done() }()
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

	for _, r := range results {
		if r.node == nil {
			continue
		}
		node.Bytes += r.node.Bytes
		node.Files += r.node.Files
		node.Dirs += r.node.Dirs + 1
		if r.lastMod.After(latestMod) {
			latestMod = r.lastMod
		}
		if depth < maxTreeDepth && r.node.Bytes > 0 {
			node.Children = append(node.Children, r.node)
		}
		if r.job.isArt && r.node.Bytes > 0 {
			rel, _ := filepath.Rel(projectRoot, r.job.path)
			mu.Lock()
			*artifacts = append(*artifacts, types.ArtifactEntry{
				Name:        r.job.name,
				Path:        r.job.path,
				RelPath:     rel,
				Kind:        r.job.kind,
				Bytes:       r.node.Bytes,
				Files:       r.node.Files,
				ModTime:     r.lastMod,
				SafeDefault: r.job.safe,
				Note:        r.job.note,
			})
			mu.Unlock()
		}
	}

	if len(node.Children) > 1 {
		sort.Slice(node.Children, func(i, j int) bool {
			return node.Children[i].Bytes > node.Children[j].Bytes
		})
	}
	return node, latestMod
}

// ListRootEntries lists immediate subdirectories and loose files of a root folder on macOS/Linux.
func ListRootEntries(root string) (dirs []string, looseFiles []types.LooseFile, err error) {
	entries, err := os.ReadDir(filepath.Clean(root))
	if err != nil {
		return nil, nil, err
	}
	dirs = make([]string, 0)
	looseFiles = make([]types.LooseFile, 0)
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, ".devdash-trash-") {
			continue
		}
		full := filepath.Join(root, name)
		if e.IsDir() {
			dirs = append(dirs, full)
		} else if e.Type()&os.ModeSymlink == 0 {
			if info, ierr := e.Info(); ierr == nil {
				looseFiles = append(looseFiles, types.LooseFile{
					Name:    name,
					Path:    full,
					Bytes:   info.Size(),
					ModTime: info.ModTime(),
				})
			}
		}
	}
	return dirs, looseFiles, nil
}
