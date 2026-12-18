package gitops

import (
	"context"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"dev-dashboard/internal/types"
)

// FetchSingle runs git fetch --all --prune on a single repo and returns updated GitInfo.
func FetchSingle(ctx context.Context, repoPath, githubUsername string) (types.GitInfo, error) {
	_, err := runGit(ctx, 30*time.Second, repoPath, "fetch", "--all", "--prune")
	info := InspectRepo(ctx, repoPath, githubUsername)
	if err == nil {
		info.LastFetchedAt = time.Now().Format(time.RFC3339)
	}
	return info, err
}

// FetchAll runs git fetch --all --prune concurrently across repoPaths and streams progress after each repo.
func FetchAll(
	ctx context.Context,
	repoPaths []string,
	githubUsername string,
	workers int,
	emitFn func(types.FetchProgressEvent),
) {
	if workers <= 0 {
		workers = 6
	}
	total := len(repoPaths)
	if total == 0 {
		if emitFn != nil {
			emitFn(types.FetchProgressEvent{Current: 0, Total: 0, Done: true})
		}
		return
	}

	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	var completed atomic.Int32

	for _, p := range repoPaths {
		if ctx.Err() != nil {
			break
		}
		rp := p
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() {
				<-sem
				wg.Done()
			}()
			if ctx.Err() != nil {
				return
			}
			info, err := FetchSingle(ctx, rp, githubUsername)
			cur := int(completed.Add(1))
			if emitFn != nil {
				ev := types.FetchProgressEvent{
					Current:  cur,
					Total:    total,
					RepoPath: rp,
					RepoName: filepath.Base(rp),
					Success:  err == nil,
					Done:     false,
					Git:      &info,
				}
				if err != nil {
					ev.Error = err.Error()
				}
				emitFn(ev)
			}
		}()
	}
	wg.Wait()

	if emitFn != nil {
		emitFn(types.FetchProgressEvent{
			Current: int(completed.Load()),
			Total:   total,
			Done:    true,
		})
	}
}
