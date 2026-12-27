//go:build !windows

package scanner

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"dev-dashboard/internal/types"
)

func ScanLargeFiles(
	ctx context.Context,
	rootDirs []string,
	projects []types.Project,
	minBytes int64,
	limit int,
) []types.LargeFileEntry {
	if minBytes <= 0 {
		minBytes = 50 * 1024 * 1024
	}
	if limit <= 0 {
		limit = 100
	}

	var mu sync.Mutex
	results := make([]types.LargeFileEntry, 0)

	for _, root := range rootDirs {
		cleaned := filepath.Clean(root)
		_ = filepath.WalkDir(cleaned, func(path string, d os.DirEntry, err error) error {
			if err != nil || ctx.Err() != nil {
				return nil
			}
			if d.IsDir() {
				if strings.HasPrefix(d.Name(), ".devdash-trash-") {
					return filepath.SkipDir
				}
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			info, ierr := d.Info()
			if ierr != nil || info.Size() < minBytes {
				return nil
			}
			mu.Lock()
			results = append(results, types.LargeFileEntry{
				Name:    d.Name(),
				Path:    path,
				Bytes:   info.Size(),
				ModTime: info.ModTime(),
			})
			mu.Unlock()
			return nil
		})
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].Bytes > results[j].Bytes
	})
	if len(results) > limit {
		results = results[:limit]
	}

	sep := string(os.PathSeparator)
	for i := range results {
		lowerFile := strings.ToLower(filepath.Clean(results[i].Path))
		var p *types.Project
		bestLen := -1
		for j := range projects {
			pp := strings.ToLower(filepath.Clean(projects[j].Path))
			if strings.HasPrefix(lowerFile, pp+sep) && len(pp) > bestLen {
				p = &projects[j]
				bestLen = len(pp)
			}
		}
		if p != nil {
			results[i].ProjectName = p.Name
			results[i].ProjectPath = p.Path
			results[i].InGitRepo = p.Git.HasGit
			lower := strings.ToLower(results[i].Path)
			ignored := strings.Contains(lower, sep+".git"+sep) ||
				strings.Contains(lower, sep+"node_modules"+sep) ||
				strings.Contains(lower, sep+".venv"+sep) ||
				strings.Contains(lower, sep+"library"+sep)
			if p.Git.HasGit && !ignored {
				rel, err := filepath.Rel(p.Path, results[i].Path)
				if err == nil {
					cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
					tracked := exec.CommandContext(cctx, "git", "-C", p.Path, "ls-files", "--error-unmatch", filepath.ToSlash(rel)).Run() == nil
					cancel()
					results[i].IsGitTracked = tracked
					if tracked || results[i].Bytes >= 50*1024*1024 {
						results[i].SuggestLFS = true
					}
				}
			}
		}
	}
	return results
}
