package gitops

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"dev-dashboard/internal/types"
)

var projectPalette = []string{
	"#10b981", "#0ea5e9", "#8b5cf6", "#f59e0b", "#ec4899",
	"#14b8a6", "#6366f1", "#f97316", "#06b6d4", "#84cc16",
}

// UserIdentity holds detected git user identifiers for filtering personal commits.
type UserIdentity struct {
	Email          string
	Name           string
	GitHubUsername string
}

// Display returns a human-readable summary of the matched user identity.
func (u UserIdentity) Display() string {
	var parts []string
	if u.Name != "" {
		parts = append(parts, u.Name)
	}
	if u.Email != "" {
		parts = append(parts, "<"+u.Email+">")
	}
	if u.GitHubUsername != "" && !strings.EqualFold(u.Name, u.GitHubUsername) {
		parts = append(parts, "@"+u.GitHubUsername)
	}
	if len(parts) == 0 {
		return "local git user"
	}
	return strings.Join(parts, " ")
}

// Matches returns true when commit author name or email matches the user's identity.
func (u UserIdentity) Matches(authorName, authorEmail string) bool {
	if u.Email == "" && u.Name == "" && u.GitHubUsername == "" {
		return true
	}
	ae := strings.ToLower(strings.TrimSpace(authorEmail))
	an := strings.ToLower(strings.TrimSpace(authorName))
	if u.Email != "" && ae == strings.ToLower(u.Email) {
		return true
	}
	if u.Name != "" && an == strings.ToLower(u.Name) {
		return true
	}
	if u.GitHubUsername != "" {
		gh := strings.ToLower(u.GitHubUsername)
		if strings.Contains(an, gh) || strings.Contains(ae, gh) {
			return true
		}
	}
	return false
}

// DetectUserGitIdentity reads global git user.name / user.email alongside GitHubUsername.
func DetectUserGitIdentity(ctx context.Context, githubUsername string) UserIdentity {
	id := UserIdentity{GitHubUsername: strings.TrimSpace(githubUsername)}
	if wd, err := os.Getwd(); err == nil {
		if out, err := runGit(ctx, 2*time.Second, wd, "config", "--global", "user.email"); err == nil {
			id.Email = strings.TrimSpace(out)
		}
		if out, err := runGit(ctx, 2*time.Second, wd, "config", "--global", "user.name"); err == nil {
			id.Name = strings.TrimSpace(out)
		}
	}
	return id
}

type rawRepoCommits struct {
	projectName string
	projectPath string
	commits     []rawCommit
}

type rawCommit struct {
	hash    string
	dateISO string
	day     string
	weekday int // 0=Mon .. 6=Sun
	hour    int // 0..23
	author  string
	message string
}

// BuildActivityReport aggregates commits across all active git projects into a GitHub-style heatmap & project summary.
func BuildActivityReport(
	ctx context.Context,
	projects []types.Project,
	days int,
	onlyMine bool,
	githubUsername string,
) types.ActivityReport {
	return BuildActivityReportWithOptions(ctx, projects, days, onlyMine, false, githubUsername)
}

// BuildActivityReportWithOptions builds an ActivityReport and optionally merges GitHub cloud contribution calendar.
func BuildActivityReportWithOptions(
	ctx context.Context,
	projects []types.Project,
	days int,
	onlyMine bool,
	includeCloud bool,
	githubUsername string,
) types.ActivityReport {
	rep := BuildActivityReportAt(ctx, projects, days, onlyMine, DetectUserGitIdentity(ctx, githubUsername), time.Now())
	if includeCloud && strings.TrimSpace(githubUsername) != "" {
		if cloudMap, ok := fetchGitHubContributionDays(ctx, githubUsername, rep.Days); ok {
			rep.CloudMerged = true
			activeDays := 0
			longestStreak := 0
			runningStreak := 0
			extraCloudCommits := 0

			for i := range rep.Daily {
				d := &rep.Daily[i]
				if cc, exists := cloudMap[d.Date]; exists && cc > d.Count {
					diff := cc - d.Count
					d.CloudOnlyCount = diff
					d.Count = cc
					extraCloudCommits += diff
				}
				if d.Count > 0 {
					activeDays++
					runningStreak++
					if runningStreak > longestStreak {
						longestStreak = runningStreak
					}
				} else {
					runningStreak = 0
				}
			}
			rep.TotalCommits += extraCloudCommits
			rep.ActiveDays = activeDays
			rep.LongestStreak = longestStreak
			rep.CurrentStreak = computeCurrentStreak(rep.Daily)
		}
	}
	return rep
}

// BuildActivityReportAt builds an ActivityReport anchored at now (used directly by unit tests).
func BuildActivityReportAt(
	ctx context.Context,
	projects []types.Project,
	days int,
	onlyMine bool,
	identity UserIdentity,
	now time.Time,
) types.ActivityReport {
	if days <= 0 {
		days = 365
	}
	if days > 730 {
		days = 730
	}

	todayLocal := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	startDate := todayLocal.AddDate(0, 0, -(days - 1))
	sinceArg := fmt.Sprintf("%d days ago", days+1)

	var candidates []types.Project
	for _, p := range projects {
		if !p.Git.HasGit || p.IsHidden || p.SuggestedTool {
			continue
		}
		candidates = append(candidates, p)
	}

	results := make([]rawRepoCommits, len(candidates))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup

	for i, p := range candidates {
		idx := i
		proj := p
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() {
				<-sem
				wg.Done()
			}()
			commits := readRepoCommits(ctx, proj.Path, sinceArg, startDate, todayLocal, onlyMine, identity)
			results[idx] = rawRepoCommits{
				projectName: proj.Name,
				projectPath: proj.Path,
				commits:     commits,
			}
		}()
	}
	wg.Wait()

	dayCounts := map[string]int{}
	dayProjectCounts := map[string]map[string]*types.ProjectDayCount{}
	weekdayCounts := make([]int, 7)
	hourCounts := make([]int, 24)
	commitsByDate := map[string][]types.RecentCommitEntry{}

	type projAcc struct {
		name           string
		path           string
		commits        int
		daysSet        map[string]bool
		lastCommitDate string
	}
	projMap := map[string]*projAcc{}
	var allRecent []types.RecentCommitEntry
	totalCommits := 0

	for _, rr := range results {
		if len(rr.commits) == 0 {
			continue
		}
		pa := &projAcc{
			name:    rr.projectName,
			path:    rr.projectPath,
			daysSet: map[string]bool{},
		}
		for _, c := range rr.commits {
			totalCommits++
			dayCounts[c.day]++
			weekdayCounts[c.weekday]++
			hourCounts[c.hour]++

			if dayProjectCounts[c.day] == nil {
				dayProjectCounts[c.day] = map[string]*types.ProjectDayCount{}
			}
			pdc := dayProjectCounts[c.day][rr.projectPath]
			if pdc == nil {
				pdc = &types.ProjectDayCount{
					ProjectName: rr.projectName,
					ProjectPath: rr.projectPath,
				}
				dayProjectCounts[c.day][rr.projectPath] = pdc
			}
			pdc.Count++

			pa.commits++
			pa.daysSet[c.day] = true
			if c.dateISO > pa.lastCommitDate {
				pa.lastCommitDate = c.dateISO
			}

			entry := types.RecentCommitEntry{
				Date:        c.day,
				DateISO:     c.dateISO,
				ProjectName: rr.projectName,
				ProjectPath: rr.projectPath,
				Hash:        c.hash,
				Author:      c.author,
				Message:     c.message,
			}
			allRecent = append(allRecent, entry)
			commitsByDate[c.day] = append(commitsByDate[c.day], entry)
		}
		projMap[rr.projectPath] = pa
	}

	// Build contiguous Daily slice from startDate..todayLocal
	daily := make([]types.ActivityDay, 0, days)
	activeDays := 0
	longestStreak := 0
	runningStreak := 0

	for d := 0; d < days; d++ {
		cur := startDate.AddDate(0, 0, d)
		key := cur.Format("2006-01-02")
		cnt := dayCounts[key]
		if cnt > 0 {
			activeDays++
			runningStreak++
			if runningStreak > longestStreak {
				longestStreak = runningStreak
			}
		} else {
			runningStreak = 0
		}

		topP := make([]types.ProjectDayCount, 0)
		if m := dayProjectCounts[key]; m != nil {
			for _, v := range m {
				topP = append(topP, *v)
			}
			sort.Slice(topP, func(i, j int) bool {
				return topP[i].Count > topP[j].Count
			})
			if len(topP) > 4 {
				topP = topP[:4]
			}
		}

		daily = append(daily, types.ActivityDay{
			Date:        key,
			Count:       cnt,
			TopProjects: topP,
		})
	}

	currentStreak := computeCurrentStreak(daily)

	// Top projects sorted by commits descending
	topProjects := make([]types.ProjectActivitySummary, 0, len(projMap))
	for _, pa := range projMap {
		share := 0.0
		if totalCommits > 0 {
			share = (float64(pa.commits) / float64(totalCommits)) * 100
		}
		topProjects = append(topProjects, types.ProjectActivitySummary{
			ProjectName:    pa.name,
			ProjectPath:    pa.path,
			Commits:        pa.commits,
			ActiveDays:     len(pa.daysSet),
			LastCommitDate: pa.lastCommitDate,
			SharePercent:   share,
		})
	}
	sort.Slice(topProjects, func(i, j int) bool {
		if topProjects[i].Commits != topProjects[j].Commits {
			return topProjects[i].Commits > topProjects[j].Commits
		}
		return topProjects[i].LastCommitDate > topProjects[j].LastCommitDate
	})
	for i := range topProjects {
		topProjects[i].Color = projectPalette[i%len(projectPalette)]
	}

	// Recent commits sorted newest first (keep full per-date map for date filtering!)
	for dKey := range commitsByDate {
		list := commitsByDate[dKey]
		sort.Slice(list, func(i, j int) bool {
			return list[i].DateISO > list[j].DateISO
		})
		commitsByDate[dKey] = list
	}
	sort.Slice(allRecent, func(i, j int) bool {
		return allRecent[i].DateISO > allRecent[j].DateISO
	})
	if len(allRecent) > 80 {
		allRecent = allRecent[:80]
	}
	if allRecent == nil {
		allRecent = make([]types.RecentCommitEntry, 0)
	}

	return types.ActivityReport{
		Days:          days,
		OnlyMine:      onlyMine,
		CloudMerged:   false,
		UserIdentity:  identity.Display(),
		TotalCommits:  totalCommits,
		ActiveDays:    activeDays,
		CurrentStreak: currentStreak,
		LongestStreak: longestStreak,
		WeekdayCounts: weekdayCounts,
		HourCounts:    hourCounts,
		Daily:         daily,
		TopProjects:   topProjects,
		RecentCommits: allRecent,
		CommitsByDate: commitsByDate,
	}
}

func computeCurrentStreak(daily []types.ActivityDay) int {
	currentStreak := 0
	if len(daily) > 0 {
		idx := len(daily) - 1
		if daily[idx].Count == 0 && idx > 0 {
			idx--
		}
		for idx >= 0 && daily[idx].Count > 0 {
			currentStreak++
			idx--
		}
	}
	return currentStreak
}

func fetchGitHubContributionDays(ctx context.Context, username string, days int) (map[string]int, bool) {
	ghPath := FindGH()
	if ghPath == "" {
		return nil, false
	}
	cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	to := time.Now().UTC()
	from := to.AddDate(0, 0, -days)
	query := fmt.Sprintf(
		`query { user(login: %q) { contributionsCollection(from: %q, to: %q) { contributionCalendar { weeks { contributionDays { date contributionCount } } } } } }`,
		username, from.Format(time.RFC3339), to.Format(time.RFC3339),
	)
	cmd := exec.CommandContext(cctx, ghPath, "api", "graphql", "-f", "query="+query)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return nil, false
	}

	var parsed struct {
		Data struct {
			User struct {
				ContributionsCollection struct {
					ContributionCalendar struct {
						Weeks []struct {
							ContributionDays []struct {
								Date              string `json:"date"`
								ContributionCount int    `json:"contributionCount"`
							} `json:"contributionDays"`
						} `json:"weeks"`
					} `json:"contributionCalendar"`
				} `json:"contributionsCollection"`
			} `json:"user"`
		} `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		return nil, false
	}

	out := map[string]int{}
	for _, w := range parsed.Data.User.ContributionsCollection.ContributionCalendar.Weeks {
		for _, d := range w.ContributionDays {
			out[d.Date] = d.ContributionCount
		}
	}
	return out, len(out) > 0
}

func readRepoCommits(
	ctx context.Context,
	repoPath string,
	sinceArg string,
	startDate time.Time,
	endDate time.Time,
	onlyMine bool,
	identity UserIdentity,
) []rawCommit {
	if filepath.Clean(repoPath) == "" {
		return nil
	}
	out, err := runGit(
		ctx,
		5*time.Second,
		repoPath,
		"log",
		"--all",
		"--no-merges",
		"--since="+sinceArg,
		"--max-count=1500",
		"--format=%H%x1f%cI%x1f%an%x1f%ae%x1f%s",
	)
	if err != nil {
		return nil
	}

	seen := map[string]bool{}
	var list []rawCommit
	endLimit := endDate.AddDate(0, 0, 1)

	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		parts := strings.Split(sc.Text(), "\x1f")
		if len(parts) < 5 {
			continue
		}
		hash := parts[0]
		if seen[hash] {
			continue
		}
		seen[hash] = true

		authorName := parts[2]
		authorEmail := parts[3]
		if onlyMine && !identity.Matches(authorName, authorEmail) {
			continue
		}

		parsed, err := time.Parse(time.RFC3339, parts[1])
		if err != nil {
			continue
		}
		localT := parsed.In(startDate.Location())
		if localT.Before(startDate) || !localT.Before(endLimit) {
			continue
		}

		// Convert Go Weekday (Sun=0..Sat=6) to Mon=0..Sun=6
		wd := (int(localT.Weekday()) + 6) % 7

		shortHash := hash
		if len(shortHash) > 7 {
			shortHash = shortHash[:7]
		}
		list = append(list, rawCommit{
			hash:    shortHash,
			dateISO: parts[1],
			day:     localT.Format("2006-01-02"),
			weekday: wd,
			hour:    localT.Hour(),
			author:  authorName,
			message: parts[4],
		})
	}
	return list
}
