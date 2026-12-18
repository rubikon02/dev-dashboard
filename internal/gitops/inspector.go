package gitops

import (
	"bufio"
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"dev-dashboard/internal/scanner"
	"dev-dashboard/internal/types"
)

var scpRemoteRe = regexp.MustCompile(`^([^@]+@)?([^:]+):(.+)$`)

// ParseRemoteURL normalizes a git remote URL and extracts web URL, host, owner, repoName, and ownership.
func ParseRemoteURL(rawURL string, githubUsername string) (normalized, webURL, host, owner, repoName string, owned bool) {
	raw := strings.TrimSpace(rawURL)
	if raw == "" {
		return "", "", "", "", "", false
	}

	var hostPart, pathPart string
	if strings.Contains(raw, "://") {
		if u, err := url.Parse(raw); err == nil {
			hostPart = strings.ToLower(u.Hostname())
			pathPart = strings.TrimPrefix(u.Path, "/")
		}
	} else if m := scpRemoteRe.FindStringSubmatch(raw); len(m) == 4 {
		hostPart = strings.ToLower(m[2])
		pathPart = strings.TrimPrefix(m[3], "/")
	}

	pathPart = strings.TrimSuffix(pathPart, "/")
	pathNoGit := strings.TrimSuffix(pathPart, ".git")
	if hostPart == "" {
		return strings.ToLower(strings.TrimSuffix(raw, ".git")), "", "other", "", "", false
	}

	normalized = strings.ToLower(hostPart + "/" + pathNoGit)
	parts := strings.Split(pathNoGit, "/")

	switch {
	case strings.Contains(hostPart, "github.com"):
		host = "github"
		if len(parts) >= 2 {
			owner = parts[0]
			repoName = parts[1]
			webURL = "https://github.com/" + owner + "/" + repoName
		}
	case strings.Contains(hostPart, "overleaf.com"):
		host = "overleaf"
		if len(parts) >= 1 {
			repoName = parts[len(parts)-1]
			webURL = "https://www.overleaf.com/project/" + repoName
		}
	case strings.Contains(hostPart, "gitlab"):
		host = "gitlab"
		if len(parts) >= 2 {
			owner = parts[0]
			repoName = strings.Join(parts[1:], "/")
			webURL = "https://" + hostPart + "/" + pathNoGit
		}
	default:
		host = "other"
		if len(parts) >= 2 {
			owner = parts[0]
			repoName = parts[len(parts)-1]
		}
		if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
			webURL = "https://" + hostPart + "/" + pathNoGit
		}
	}

	if githubUsername != "" && owner != "" && strings.EqualFold(owner, githubUsername) {
		owned = true
	}
	return normalized, webURL, host, owner, repoName, owned
}

// InspectAll inspects multiple paths concurrently for git metadata.
func InspectAll(ctx context.Context, paths []string, githubUsername string, workers int) map[string]types.GitInfo {
	if workers <= 0 {
		workers = 8
	}
	out := make(map[string]types.GitInfo, len(paths))
	var mu sync.Mutex
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup

	for _, p := range paths {
		projPath := p
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() {
				<-sem
				wg.Done()
			}()
			info := InspectRepo(ctx, projPath, githubUsername)
			mu.Lock()
			out[projPath] = info
			mu.Unlock()
		}()
	}
	wg.Wait()
	return out
}

// InspectRepo reads complete git status, backup safety, branches, and Activity Pulse for a directory.
func InspectRepo(ctx context.Context, repoPath string, githubUsername string) types.GitInfo {
	gitEntry := filepath.Join(repoPath, ".git")
	if _, err := os.Stat(gitEntry); err != nil {
		return types.GitInfo{
			HasGit:           false,
			BackupStatus:     types.BackupNoGit,
			BackupIssues:     []string{},
			Branches:         []types.BranchInfo{},
			SensitiveIgnored: []string{},
			ActivityState:    types.ActivityNone,
		}
	}

	info := types.GitInfo{
		HasGit:           true,
		BackupIssues:     []string{},
		Branches:         []types.BranchInfo{},
		SensitiveIgnored: []string{},
		ActivityState:    types.ActivityLocalActive,
	}

	// 1. Remotes
	if out, err := runGit(ctx, 5*time.Second, repoPath, "remote", "-v"); err == nil {
		remoteName, remoteURL := pickPrimaryRemote(out)
		if remoteURL != "" {
			info.HasRemote = true
			info.RemoteName = remoteName
			info.RemoteURL = remoteURL
			info.NormalizedRemote, info.WebURL, info.Host, info.Owner, info.RepoName, info.IsOwnedByUser = ParseRemoteURL(remoteURL, githubUsername)
		}
	}

	// 2. Status porcelain v2 + ignored matching
	if out, err := runGit(ctx, 8*time.Second, repoPath, "status", "--porcelain=v2", "--branch", "--ignored=matching"); err != nil {
		info.InspectError = err.Error()
	} else {
		parseStatusPorcelainV2(out, &info)
	}

	// 3. Stashes
	if out, err := runGit(ctx, 5*time.Second, repoPath, "stash", "list"); err == nil {
		info.StashCount = countNonEmptyLines(out)
	}

	// 4. All-branches unpushed commits + detached HEAD remote check
	if info.HasRemote {
		if out, err := runGit(ctx, 5*time.Second, repoPath, "rev-list", "--count", "--branches", "--not", "--remotes"); err == nil {
			if n, convErr := strconv.Atoi(strings.TrimSpace(out)); convErr == nil {
				info.TotalUnpushedCommits = n
			}
		}
		if info.IsDetachedHead {
			if out, err := runGit(ctx, 5*time.Second, repoPath, "branch", "-r", "--contains", "HEAD"); err == nil {
				if strings.TrimSpace(out) != "" {
					info.DetachedOnRemote = true
				}
			}
		}
	}

	// 5. Local latest commit
	if out, err := runGit(ctx, 5*time.Second, repoPath, "log", "-1", "--format=%H%x1f%cI%x1f%an%x1f%s"); err == nil {
		parts := strings.Split(strings.TrimSpace(out), "\x1f")
		if len(parts) >= 4 {
			info.LocalLastHash = parts[0]
			info.LocalLastDate = parts[1]
			info.LocalLastAuthor = parts[2]
			info.LocalLastMsg = parts[3]
		}
	}

	// 6. Latest commit across ALL remote refs (catches activity on other branches!)
	if info.HasRemote {
		if out, err := runGit(ctx, 5*time.Second, repoPath, "for-each-ref", "--sort=-committerdate", "--count=5", "--format=%(symref)%1f%(refname:short)%1f%(objectname)%1f%(committerdate:iso-strict)%1f%(authorname)%1f%(subject)", "refs/remotes"); err == nil {
			sc := bufio.NewScanner(strings.NewReader(out))
			for sc.Scan() {
				parts := strings.Split(sc.Text(), "\x1f")
				if len(parts) < 6 {
					continue
				}
				if parts[0] != "" || strings.HasSuffix(parts[1], "/HEAD") {
					continue
				}
				info.RemoteLatestBranch = parts[1]
				info.RemoteLatestHash = parts[2]
				info.RemoteLatestDate = parts[3]
				info.RemoteLatestAuthor = parts[4]
				info.RemoteLatestMsg = parts[5]
				break
			}
		}
	}

	// 7. Branch summary (capped at 40 refs for speed on huge repos)
	if out, err := runGit(ctx, 5*time.Second, repoPath, "for-each-ref", "--sort=-committerdate", "--count=40", "--format=%(HEAD)%1f%(refname)%1f%(refname:short)%1f%(upstream:short)%1f%(upstream:track)%1f%(objectname:short)%1f%(committerdate:iso-strict)%1f%(authorname)%1f%(subject)", "refs/heads", "refs/remotes"); err == nil {
		info.Branches = parseBranches(out)
	}

	// 8. Backup status audit
	computeBackupStatus(&info)

	// 9. Activity pulse classification
	computeActivityState(&info)

	return info
}

func pickPrimaryRemote(remoteOutput string) (string, string) {
	var firstName, firstURL string
	sc := bufio.NewScanner(strings.NewReader(remoteOutput))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		name, u := fields[0], fields[1]
		if firstName == "" {
			firstName, firstURL = name, u
		}
		if name == "origin" {
			return name, u
		}
	}
	return firstName, firstURL
}

func parseStatusPorcelainV2(out string, info *types.GitInfo) {
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "# branch.head "):
			head := strings.TrimPrefix(line, "# branch.head ")
			if head == "(detached)" {
				info.IsDetachedHead = true
				info.CurrentBranch = "HEAD (detached)"
			} else {
				info.CurrentBranch = head
			}
		case strings.HasPrefix(line, "# branch.upstream "):
			info.Upstream = strings.TrimPrefix(line, "# branch.upstream ")
		case strings.HasPrefix(line, "# branch.ab "):
			ab := strings.TrimPrefix(line, "# branch.ab ")
			for _, f := range strings.Fields(ab) {
				if strings.HasPrefix(f, "+") {
					if n, err := strconv.Atoi(f[1:]); err == nil {
						info.AheadCount = n
					}
				} else if strings.HasPrefix(f, "-") {
					if n, err := strconv.Atoi(f[1:]); err == nil {
						info.BehindCount = n
					}
				}
			}
		case strings.HasPrefix(line, "1 "), strings.HasPrefix(line, "2 "), strings.HasPrefix(line, "u "):
			fields := strings.Fields(line)
			if len(fields) >= 2 && len(fields[1]) == 2 {
				xy := fields[1]
				if xy[0] != '.' {
					info.StagedCount++
				}
				if xy[1] != '.' {
					info.ModifiedCount++
				}
			}
		case strings.HasPrefix(line, "? "):
			info.UntrackedCount++
		case strings.HasPrefix(line, "! "):
			rel := strings.TrimSpace(strings.TrimPrefix(line, "! "))
			if scanner.IsSensitiveName(rel) {
				info.SensitiveIgnored = append(info.SensitiveIgnored, rel)
			}
		}
	}
}

func parseBranches(out string) []types.BranchInfo {
	list := make([]types.BranchInfo, 0)
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		line := sc.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "\x1f")
		if len(parts) < 9 {
			continue
		}
		fullRef := parts[1]
		name := parts[2]
		if strings.HasSuffix(name, "/HEAD") {
			continue
		}
		isRemote := strings.HasPrefix(fullRef, "refs/remotes/")
		ahead, behind := parseTrackString(parts[4])
		list = append(list, types.BranchInfo{
			Name:           name,
			IsCurrent:      parts[0] == "*",
			IsRemote:       isRemote,
			Upstream:       parts[3],
			Ahead:          ahead,
			Behind:         behind,
			LastCommitHash: parts[5],
			LastCommitDate: parts[6],
			LastAuthor:     parts[7],
			LastCommitMsg:  parts[8],
		})
	}
	return list
}

var (
	aheadTrackRe  = regexp.MustCompile(`ahead (\d+)`)
	behindTrackRe = regexp.MustCompile(`behind (\d+)`)
)

func parseTrackString(track string) (ahead, behind int) {
	if m := aheadTrackRe.FindStringSubmatch(track); len(m) == 2 {
		ahead, _ = strconv.Atoi(m[1])
	}
	if m := behindTrackRe.FindStringSubmatch(track); len(m) == 2 {
		behind, _ = strconv.Atoi(m[1])
	}
	return ahead, behind
}

func computeBackupStatus(info *types.GitInfo) {
	if !info.HasRemote {
		info.BackupStatus = types.BackupLocalOnly
		info.BackupIssues = []string{"No remote origin configured"}
		return
	}

	issues := make([]string, 0)
	if info.StagedCount > 0 {
		issues = append(issues, fmt.Sprintf("%d staged", info.StagedCount))
	}
	if info.ModifiedCount > 0 {
		issues = append(issues, fmt.Sprintf("%d modified", info.ModifiedCount))
	}
	if info.UntrackedCount > 0 {
		issues = append(issues, fmt.Sprintf("%d untracked", info.UntrackedCount))
	}
	if info.StashCount > 0 {
		issues = append(issues, fmt.Sprintf("%d stash(es)", info.StashCount))
	}
	if info.TotalUnpushedCommits > 0 {
		issues = append(issues, fmt.Sprintf("%d unpushed commit(s)", info.TotalUnpushedCommits))
	}
	if info.IsDetachedHead && !info.DetachedOnRemote {
		issues = append(issues, "detached HEAD not on remote")
	}

	info.BackupIssues = issues
	if len(issues) == 0 {
		info.BackupStatus = types.BackupBackedUp
	} else {
		info.BackupStatus = types.BackupNeedsPush
	}
}

func computeActivityState(info *types.GitInfo) {
	if !info.HasGit {
		info.ActivityState = types.ActivityNone
		return
	}
	if info.AheadCount > 0 && info.BehindCount > 0 {
		info.ActivityState = types.ActivityDiverged
		return
	}
	if info.BehindCount > 0 {
		info.ActivityState = types.ActivityBehind
		return
	}
	if info.RemoteLatestDate != "" && info.LocalLastDate != "" && info.RemoteLatestHash != info.LocalLastHash {
		rt, errR := time.Parse(time.RFC3339, info.RemoteLatestDate)
		lt, errL := time.Parse(time.RFC3339, info.LocalLastDate)
		if errR == nil && errL == nil && rt.After(lt) {
			info.ActivityState = types.ActivityRemoteNewer
			return
		}
	}
	if info.AheadCount > 0 || info.TotalUnpushedCommits > 0 {
		info.ActivityState = types.ActivityAhead
		return
	}
	info.ActivityState = types.ActivityLocalActive
}

func countNonEmptyLines(s string) int {
	n := 0
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) != "" {
			n++
		}
	}
	return n
}
