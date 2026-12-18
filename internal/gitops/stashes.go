package gitops

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"dev-dashboard/internal/types"
)

// ListStashes returns parsed entries from `git stash list`.
func ListStashes(ctx context.Context, repoPath string) ([]types.StashEntry, error) {
	out, err := runGit(ctx, 5*time.Second, repoPath, "stash", "list", "--format=%gd%x1f%cI%x1f%gs")
	if err != nil {
		return []types.StashEntry{}, err
	}
	entries := make([]types.StashEntry, 0)
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		line := sc.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.SplitN(line, "\x1f", 3)
		if len(parts) < 3 {
			continue
		}
		ref := parts[0]
		idx := 0
		if open := strings.Index(ref, "{"); open >= 0 {
			if close := strings.Index(ref, "}"); close > open {
				idx, _ = strconv.Atoi(ref[open+1 : close])
			}
		}
		msg := parts[2]
		branch := ""
		if strings.HasPrefix(msg, "WIP on ") || strings.HasPrefix(msg, "On ") {
			if colon := strings.Index(msg, ":"); colon > 0 {
				prefix := msg[:colon]
				prefix = strings.TrimPrefix(prefix, "WIP on ")
				prefix = strings.TrimPrefix(prefix, "On ")
				branch = strings.TrimSpace(prefix)
				msg = strings.TrimSpace(msg[colon+1:])
			}
		}
		entries = append(entries, types.StashEntry{
			Index:   idx,
			Ref:     ref,
			Branch:  branch,
			Message: msg,
			Date:    parts[1],
		})
	}
	return entries, nil
}

// GetStashDiff returns the patch diff for a stash ref (truncated at 48KB for UI responsiveness).
func GetStashDiff(ctx context.Context, repoPath, ref string) (string, error) {
	if !strings.HasPrefix(ref, "stash@{") {
		return "", errors.New("invalid stash ref")
	}
	out, err := runGit(ctx, 8*time.Second, repoPath, "stash", "show", "-p", "--include-untracked", ref)
	if err != nil {
		// Fallback without --include-untracked if repo has older/unusual stash
		out, err = runGit(ctx, 8*time.Second, repoPath, "stash", "show", "-p", ref)
		if err != nil {
			return "", err
		}
	}
	return truncateDiff(out, 48*1024), nil
}

// ApplyStash applies or pops a stash entry and returns updated GitInfo.
func ApplyStash(ctx context.Context, repoPath, ref string, pop bool, githubUsername string) (types.GitInfo, error) {
	if !strings.HasPrefix(ref, "stash@{") {
		return InspectRepo(ctx, repoPath, githubUsername), errors.New("invalid stash ref")
	}
	op := "apply"
	if pop {
		op = "pop"
	}
	_, err := runGit(ctx, 15*time.Second, repoPath, "stash", op, ref)
	return InspectRepo(ctx, repoPath, githubUsername), err
}

// DropStash deletes a stash entry and returns updated GitInfo.
func DropStash(ctx context.Context, repoPath, ref string, githubUsername string) (types.GitInfo, error) {
	if !strings.HasPrefix(ref, "stash@{") {
		return InspectRepo(ctx, repoPath, githubUsername), errors.New("invalid stash ref")
	}
	_, err := runGit(ctx, 10*time.Second, repoPath, "stash", "drop", ref)
	return InspectRepo(ctx, repoPath, githubUsername), err
}

// ListMergedBranches lists local branches already merged into HEAD (excluding current, main, master, dev, develop).
func ListMergedBranches(ctx context.Context, repoPath string) ([]string, error) {
	out, err := runGit(ctx, 5*time.Second, repoPath, "branch", "--merged", "HEAD")
	if err != nil {
		return []string{}, err
	}
	branches := make([]string, 0)
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "*") || strings.HasPrefix(line, "+") {
			continue
		}
		lower := strings.ToLower(line)
		if lower == "main" || lower == "master" || lower == "dev" || lower == "develop" {
			continue
		}
		branches = append(branches, line)
	}
	return branches, nil
}

// DeleteLocalBranch safely deletes a merged local branch via `git branch -d`.
func DeleteLocalBranch(ctx context.Context, repoPath, branch string, githubUsername string) (types.GitInfo, error) {
	b := strings.TrimSpace(branch)
	if b == "" || strings.HasPrefix(b, "-") {
		return InspectRepo(ctx, repoPath, githubUsername), errors.New("invalid branch name")
	}
	_, err := runGit(ctx, 5*time.Second, repoPath, "branch", "-d", b)
	return InspectRepo(ctx, repoPath, githubUsername), err
}

// PullSafe performs a conflict-free fast-forward pull (`git pull --ff-only`).
func PullSafe(ctx context.Context, repoPath string, githubUsername string) (types.GitInfo, error) {
	_, err := runGit(ctx, 30*time.Second, repoPath, "pull", "--ff-only")
	info := InspectRepo(ctx, repoPath, githubUsername)
	if err != nil {
		return info, fmt.Errorf("fast-forward pull failed (resolve divergence in IDE if needed): %w", err)
	}
	return info, nil
}

// GetWorkingDiff returns the diff for a modified/staged file or content preview for an untracked file.
func GetWorkingDiff(ctx context.Context, repoPath, relPath string) (string, error) {
	cleanRel := filepath.Clean(relPath)
	if cleanRel == "." || strings.HasPrefix(cleanRel, "..") || filepath.IsAbs(cleanRel) {
		return "", errors.New("invalid relative path")
	}
	slashRel := filepath.ToSlash(cleanRel)

	// Try unstaged diff first, then staged diff
	out, err := runGit(ctx, 5*time.Second, repoPath, "diff", "--", slashRel)
	if err == nil && strings.TrimSpace(out) != "" {
		return truncateDiff(out, 48*1024), nil
	}
	outStaged, errStaged := runGit(ctx, 5*time.Second, repoPath, "diff", "--cached", "--", slashRel)
	if errStaged == nil && strings.TrimSpace(outStaged) != "" {
		return truncateDiff(outStaged, 48*1024), nil
	}

	// Untracked file preview
	full := filepath.Join(repoPath, cleanRel)
	info, statErr := os.Stat(full)
	if statErr != nil || info.IsDir() {
		return "(Directory or unreadable file)", nil
	}
	if info.Size() > 256*1024 {
		return fmt.Sprintf("(Untracked file: %d bytes — too large for inline diff preview)", info.Size()), nil
	}
	data, readErr := os.ReadFile(full)
	if readErr != nil {
		return "", readErr
	}
	for _, b := range data[:min(len(data), 1024)] {
		if b == 0 {
			return fmt.Sprintf("(Binary file: %d bytes)", info.Size()), nil
		}
	}
	return truncateDiff("+++ untracked/"+slashRel+"\n"+string(data), 32*1024), nil
}

func truncateDiff(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	return s[:maxBytes] + "\n\n... [diff truncated at limit]"
}
