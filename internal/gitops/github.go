package gitops

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"dev-dashboard/internal/config"
	"dev-dashboard/internal/sysproc"
	"dev-dashboard/internal/types"
)

var (
	validFullNameRe   = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	ghNonTopicRe      = regexp.MustCompile(`[^a-z0-9-]+`)
	ghMultiDashRe     = regexp.MustCompile(`-+`)
	repoTreeSkipNames = map[string]bool{
		"node_modules": true, ".git": true, "library": true, ".venv": true,
		"dist": true, "build": true, "target": true, "__pycache__": true, ".next": true,
	}
)

const ghReposGraphQLQuery = `
query($cursor: String) {
  viewer {
    login
    repositories(first: 100, after: $cursor, affiliations: OWNER, orderBy: {field: PUSHED_AT, direction: DESC}) {
      pageInfo {
        hasNextPage
        endCursor
      }
      nodes {
        name
        nameWithOwner
        description
        homepageUrl
        url
        sshUrl
        isPrivate
        isArchived
        pushedAt
        diskUsage
        primaryLanguage { name }
        hasIssuesEnabled
        hasProjectsEnabled
        hasWikiEnabled
        hasDiscussionsEnabled
        repositoryTopics(first: 20) {
          nodes {
            topic { name }
          }
        }
        readme1: object(expression: "HEAD:README.md") { ... on Blob { byteSize } }
        readme2: object(expression: "HEAD:readme.md") { ... on Blob { byteSize } }
        readme3: object(expression: "HEAD:README.MD") { ... on Blob { byteSize } }
        readme4: object(expression: "HEAD:Readme.md") { ... on Blob { byteSize } }
      }
    }
  }
}`

// ComputeRepoHealth calculates a 0–100 hygiene score and lists missing metadata items.
func ComputeRepoHealth(hasDesc, hasTopics, hasReadme, hasWiki, hasProjects bool) (int, []string) {
	score := 0
	missing := make([]string, 0, 4)
	if hasDesc {
		score += 25
	} else {
		missing = append(missing, "description")
	}
	if hasTopics {
		score += 25
	} else {
		missing = append(missing, "topics")
	}
	if hasReadme {
		score += 30
	} else {
		missing = append(missing, "readme")
	}
	if !hasWiki && !hasProjects {
		score += 20
	} else {
		missing = append(missing, "clean_tabs")
	}
	return score, missing
}

// ListGitHubRepos lists repositories for the authenticated user (or specified owner) via gh GraphQL API and maps local clones & metadata.
func ListGitHubRepos(ctx context.Context, username string, localProjects []types.Project, cfg types.AppConfig) ([]types.GitHubRepo, error) {
	ghPath := FindGH()
	if ghPath == "" {
		return []types.GitHubRepo{}, errors.New("GitHub CLI (gh) not found")
	}

	localByRemote := map[string]types.Project{}
	for _, p := range localProjects {
		if p.Git.NormalizedRemote != "" {
			localByRemote[config.NormalizeRemoteKey(p.Git.NormalizedRemote)] = p
		}
	}

	// Prefer rich GraphQL audit for authenticated owner repositories
	if repos, err := listGitHubReposGraphQL(ctx, ghPath, username, localByRemote, cfg); err == nil {
		return repos, nil
	} else if strings.TrimSpace(username) == "" {
		return []types.GitHubRepo{}, err
	}

	// Fallback to `gh repo list` for arbitrary public usernames
	return listGitHubReposCLI(ctx, ghPath, username, localByRemote, cfg)
}

func listGitHubReposGraphQL(
	ctx context.Context,
	ghPath string,
	requestedUser string,
	localByRemote map[string]types.Project,
	cfg types.AppConfig,
) ([]types.GitHubRepo, error) {
	type blobRef struct {
		ByteSize int `json:"byteSize"`
	}
	type gqlResp struct {
		Data struct {
			Viewer struct {
				Login        string `json:"login"`
				Repositories struct {
					PageInfo struct {
						HasNextPage bool   `json:"hasNextPage"`
						EndCursor   string `json:"endCursor"`
					} `json:"pageInfo"`
					Nodes []struct {
						Name            string  `json:"name"`
						NameWithOwner   string  `json:"nameWithOwner"`
						Description     *string `json:"description"`
						HomepageURL     *string `json:"homepageUrl"`
						URL             string  `json:"url"`
						SSHURL          string  `json:"sshUrl"`
						IsPrivate       bool    `json:"isPrivate"`
						IsArchived      bool    `json:"isArchived"`
						PushedAt        string  `json:"pushedAt"`
						DiskUsage       int64   `json:"diskUsage"`
						PrimaryLanguage *struct {
							Name string `json:"name"`
						} `json:"primaryLanguage"`
						HasIssuesEnabled      bool `json:"hasIssuesEnabled"`
						HasProjectsEnabled    bool `json:"hasProjectsEnabled"`
						HasWikiEnabled        bool `json:"hasWikiEnabled"`
						HasDiscussionsEnabled bool `json:"hasDiscussionsEnabled"`
						RepositoryTopics      struct {
							Nodes []struct {
								Topic struct {
									Name string `json:"name"`
								} `json:"topic"`
							} `json:"nodes"`
						} `json:"repositoryTopics"`
						Readme1 *blobRef `json:"readme1"`
						Readme2 *blobRef `json:"readme2"`
						Readme3 *blobRef `json:"readme3"`
						Readme4 *blobRef `json:"readme4"`
					} `json:"nodes"`
				} `json:"repositories"`
			} `json:"viewer"`
		} `json:"data"`
	}

	out := make([]types.GitHubRepo, 0)
	cursor := ""
	for page := 0; page < 5; page++ {
		cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		args := []string{"api", "graphql", "-f", "query=" + ghReposGraphQLQuery}
		if cursor != "" {
			args = append(args, "-f", "cursor="+cursor)
		}
		cmd := exec.CommandContext(cctx, ghPath, args...)
		sysproc.HideWindow(cmd)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		err := cmd.Run()
		cancel()
		if err != nil {
			msg := strings.TrimSpace(stderr.String())
			if msg == "" {
				msg = err.Error()
			}
			return []types.GitHubRepo{}, fmt.Errorf("gh graphql failed: %s", msg)
		}

		var resp gqlResp
		if err := json.Unmarshal(stdout.Bytes(), &resp); err != nil {
			return []types.GitHubRepo{}, err
		}
		if page == 0 && strings.TrimSpace(requestedUser) != "" && resp.Data.Viewer.Login != "" &&
			!strings.EqualFold(strings.TrimSpace(requestedUser), resp.Data.Viewer.Login) {
			return []types.GitHubRepo{}, errors.New("requested user differs from viewer")
		}

		for _, r := range resp.Data.Viewer.Repositories.Nodes {
			desc := ""
			if r.Description != nil {
				desc = *r.Description
			}
			home := ""
			if r.HomepageURL != nil {
				home = *r.HomepageURL
			}
			lang := ""
			if r.PrimaryLanguage != nil {
				lang = r.PrimaryLanguage.Name
			}
			topics := make([]string, 0, len(r.RepositoryTopics.Nodes))
			for _, tn := range r.RepositoryTopics.Nodes {
				if n := strings.TrimSpace(tn.Topic.Name); n != "" {
					topics = append(topics, n)
				}
			}
			hasReadme := r.Readme1 != nil || r.Readme2 != nil || r.Readme3 != nil || r.Readme4 != nil
			score, missing := ComputeRepoHealth(
				strings.TrimSpace(desc) != "",
				len(topics) > 0,
				hasReadme,
				r.HasWikiEnabled,
				r.HasProjectsEnabled,
			)

			normKey := config.NormalizeRemoteKey(r.NameWithOwner)
			localMatch, hasLocal := localByRemote[normKey]
			localPath := ""
			if hasLocal {
				localPath = localMatch.Path
			}
			meta := resolveRepoMetadata(normKey, localPath, cfg)

			out = append(out, types.GitHubRepo{
				Name:            r.Name,
				FullName:        r.NameWithOwner,
				Description:     desc,
				HomepageURL:     home,
				URL:             r.URL,
				SSHURL:          r.SSHURL,
				IsPrivate:       r.IsPrivate,
				IsArchived:      r.IsArchived,
				PushedAt:        r.PushedAt,
				DiskUsageKB:     r.DiskUsage,
				PrimaryLanguage: lang,
				Topics:          topics,
				HasReadme:       hasReadme,
				HasIssues:       r.HasIssuesEnabled,
				HasProjects:     r.HasProjectsEnabled,
				HasWiki:         r.HasWikiEnabled,
				HasDiscussions:  r.HasDiscussionsEnabled,
				ClonedLocalPath: localPath,
				Category:        meta.Category,
				Semester:        meta.Semester,
				Subject:         meta.Subject,
				SidebarCleaned:  meta.SidebarCleaned,
				HealthScore:     score,
				MissingItems:    missing,
			})
		}

		if !resp.Data.Viewer.Repositories.PageInfo.HasNextPage || resp.Data.Viewer.Repositories.PageInfo.EndCursor == "" {
			break
		}
		cursor = resp.Data.Viewer.Repositories.PageInfo.EndCursor
	}
	return out, nil
}

func listGitHubReposCLI(
	ctx context.Context,
	ghPath string,
	username string,
	localByRemote map[string]types.Project,
	cfg types.AppConfig,
) ([]types.GitHubRepo, error) {
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	args := []string{
		"repo", "list", strings.TrimSpace(username),
		"--limit", "200",
		"--json", "name,nameWithOwner,description,url,sshUrl,isPrivate,isArchived,pushedAt,diskUsage,primaryLanguage",
	}
	cmd := exec.CommandContext(cctx, ghPath, args...)
	sysproc.HideWindow(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return []types.GitHubRepo{}, fmt.Errorf("gh repo list failed: %s", msg)
	}

	var raw []struct {
		Name            string `json:"name"`
		NameWithOwner   string `json:"nameWithOwner"`
		Description     string `json:"description"`
		URL             string `json:"url"`
		SSHURL          string `json:"sshUrl"`
		IsPrivate       bool   `json:"isPrivate"`
		IsArchived      bool   `json:"isArchived"`
		PushedAt        string `json:"pushedAt"`
		DiskUsage       int64  `json:"diskUsage"`
		PrimaryLanguage *struct {
			Name string `json:"name"`
		} `json:"primaryLanguage"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &raw); err != nil {
		return []types.GitHubRepo{}, err
	}

	out := make([]types.GitHubRepo, 0, len(raw))
	for _, r := range raw {
		normKey := config.NormalizeRemoteKey(r.NameWithOwner)
		localMatch, hasLocal := localByRemote[normKey]
		localPath := ""
		if hasLocal {
			localPath = localMatch.Path
		}
		meta := resolveRepoMetadata(normKey, localPath, cfg)
		lang := ""
		if r.PrimaryLanguage != nil {
			lang = r.PrimaryLanguage.Name
		}
		score, missing := ComputeRepoHealth(strings.TrimSpace(r.Description) != "", false, false, false, false)
		out = append(out, types.GitHubRepo{
			Name:            r.Name,
			FullName:        r.NameWithOwner,
			Description:     r.Description,
			URL:             r.URL,
			SSHURL:          r.SSHURL,
			IsPrivate:       r.IsPrivate,
			IsArchived:      r.IsArchived,
			PushedAt:        r.PushedAt,
			DiskUsageKB:     r.DiskUsage,
			PrimaryLanguage: lang,
			Topics:          []string{},
			ClonedLocalPath: localPath,
			Category:        meta.Category,
			Semester:        meta.Semester,
			Subject:         meta.Subject,
			SidebarCleaned:  meta.SidebarCleaned,
			HealthScore:     score,
			MissingItems:    missing,
		})
	}
	return out, nil
}

func resolveRepoMetadata(remoteKey, localPath string, cfg types.AppConfig) types.ProjectMetadata {
	if rm, ok := cfg.RepoMeta[remoteKey]; ok && (rm.Category != "" || rm.Semester > 0 || rm.Subject != "" || rm.SidebarCleaned) {
		return rm
	}
	if localPath != "" {
		if pm, ok := cfg.ProjectMeta[config.NormalizePath(localPath)]; ok {
			return pm
		}
	}
	return types.ProjectMetadata{}
}

// UpdateGitHubRepo applies partial repository settings and optional topics replacement via gh REST API.
func UpdateGitHubRepo(ctx context.Context, req types.GitHubRepoUpdate) error {
	fullName := strings.TrimSpace(req.FullName)
	if !validFullNameRe.MatchString(fullName) {
		return fmt.Errorf("invalid repository full name %q", fullName)
	}
	ghPath := FindGH()
	if ghPath == "" {
		return errors.New("GitHub CLI (gh) not found")
	}

	patch := map[string]any{}
	if req.Description != nil {
		patch["description"] = strings.TrimSpace(*req.Description)
	}
	if req.HomepageURL != nil {
		patch["homepage"] = strings.TrimSpace(*req.HomepageURL)
	}
	if req.HasIssues != nil {
		patch["has_issues"] = *req.HasIssues
	}
	if req.HasProjects != nil {
		patch["has_projects"] = *req.HasProjects
	}
	if req.HasWiki != nil {
		patch["has_wiki"] = *req.HasWiki
	}
	if req.HasDiscussions != nil {
		patch["has_discussions"] = *req.HasDiscussions
	}
	if req.IsPrivate != nil {
		patch["private"] = *req.IsPrivate
	}
	if req.IsArchived != nil {
		patch["archived"] = *req.IsArchived
	}

	if len(patch) > 0 {
		body, err := json.Marshal(patch)
		if err != nil {
			return err
		}
		if err := runGHAPI(ctx, ghPath, "PATCH", "repos/"+fullName, body); err != nil {
			return err
		}
	}

	if req.UpdateTopics {
		clean := sanitizeTopics(req.Topics)
		body, err := json.Marshal(map[string][]string{"names": clean})
		if err != nil {
			return err
		}
		if err := runGHAPI(ctx, ghPath, "PUT", "repos/"+fullName+"/topics", body); err != nil {
			return err
		}
	}
	return nil
}

// GetGitHubRepoTreeAndReadme fetches a compact file tree and existing README.md from a GitHub repo.
func GetGitHubRepoTreeAndReadme(ctx context.Context, fullName string) ([]string, string, error) {
	fn := strings.TrimSpace(fullName)
	if !validFullNameRe.MatchString(fn) {
		return []string{}, "", fmt.Errorf("invalid repository full name %q", fn)
	}
	ghPath := FindGH()
	if ghPath == "" {
		return []string{}, "", errors.New("GitHub CLI (gh) not found")
	}

	paths := make([]string, 0)
	if raw, err := runGHAPIGet(ctx, ghPath, "repos/"+fn+"/git/trees/HEAD?recursive=1"); err == nil {
		var treeResp struct {
			Tree []struct {
				Path string `json:"path"`
				Type string `json:"type"`
			} `json:"tree"`
		}
		if json.Unmarshal(raw, &treeResp) == nil {
			for _, item := range treeResp.Tree {
				if item.Path == "" {
					continue
				}
				top := strings.ToLower(strings.SplitN(item.Path, "/", 2)[0])
				if repoTreeSkipNames[top] {
					continue
				}
				if strings.Count(item.Path, "/") > 2 {
					continue
				}
				p := item.Path
				if item.Type == "tree" {
					p += "/"
				}
				paths = append(paths, p)
				if len(paths) >= 120 {
					break
				}
			}
		}
	}

	existing := ""
	if raw, err := runGHAPIGet(ctx, ghPath, "repos/"+fn+"/readme"); err == nil {
		var rd struct {
			Content  string `json:"content"`
			Encoding string `json:"encoding"`
		}
		if json.Unmarshal(raw, &rd) == nil && strings.EqualFold(rd.Encoding, "base64") {
			if decoded, decErr := base64.StdEncoding.DecodeString(strings.ReplaceAll(rd.Content, "\n", "")); decErr == nil {
				existing = string(decoded)
			}
		}
	}

	return paths, existing, nil
}

// UpsertGitHubReadme creates or updates README.md directly on GitHub via the Contents API.
func UpsertGitHubReadme(ctx context.Context, fullName, content, commitMessage string) error {
	fn := strings.TrimSpace(fullName)
	if !validFullNameRe.MatchString(fn) {
		return fmt.Errorf("invalid repository full name %q", fn)
	}
	ghPath := FindGH()
	if ghPath == "" {
		return errors.New("GitHub CLI (gh) not found")
	}

	sha := ""
	if raw, err := runGHAPIGet(ctx, ghPath, "repos/"+fn+"/contents/README.md"); err == nil {
		var cur struct {
			SHA string `json:"sha"`
		}
		if json.Unmarshal(raw, &cur) == nil {
			sha = cur.SHA
		}
	}

	msg := strings.TrimSpace(commitMessage)
	if msg == "" {
		if sha == "" {
			msg = "docs: add README.md"
		} else {
			msg = "docs: update README.md"
		}
	}
	payload := map[string]string{
		"message": msg,
		"content": base64.StdEncoding.EncodeToString([]byte(content)),
	}
	if sha != "" {
		payload["sha"] = sha
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return runGHAPI(ctx, ghPath, "PUT", "repos/"+fn+"/contents/README.md", body)
}

func runGHAPI(ctx context.Context, ghPath, method, endpoint string, body []byte) error {
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, ghPath, "api", "--method", method, "-H", "Accept: application/vnd.github+json", endpoint, "--input", "-")
	sysproc.HideWindow(cmd)
	cmd.Stdin = bytes.NewReader(body)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("gh api %s %s failed: %s", method, endpoint, msg)
	}
	return nil
}

func runGHAPIGet(ctx context.Context, ghPath, endpoint string) ([]byte, error) {
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, ghPath, "api", "-H", "Accept: application/vnd.github+json", endpoint)
	sysproc.HideWindow(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("gh api GET %s failed: %s", endpoint, msg)
	}
	return stdout.Bytes(), nil
}

func sanitizeTopics(topics []string) []string {
	out := make([]string, 0, len(topics))
	seen := map[string]bool{}
	for _, raw := range topics {
		s := strings.ToLower(strings.TrimSpace(raw))
		s = strings.NewReplacer("_", "-", " ", "-", "/", "-", ".", "-").Replace(s)
		s = ghNonTopicRe.ReplaceAllString(s, "")
		s = ghMultiDashRe.ReplaceAllString(s, "-")
		s = strings.Trim(s, "-")
		if len(s) > 50 {
			s = strings.TrimRight(s[:50], "-")
		}
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
		if len(out) >= 20 {
			break
		}
	}
	return out
}

// CloneRepo clones remoteURL into targetRootDir/folderName safely.
func CloneRepo(ctx context.Context, remoteURL, targetRootDir, folderName string, allowedRoots []string) (string, error) {
	cleanRoot := filepath.Clean(strings.TrimSpace(targetRootDir))
	allowed := false
	for _, r := range allowedRoots {
		if strings.EqualFold(filepath.Clean(r), cleanRoot) {
			allowed = true
			break
		}
	}
	if !allowed {
		return "", fmt.Errorf("target folder %q is not a configured workspace root", cleanRoot)
	}

	name := strings.TrimSpace(folderName)
	name = strings.TrimSuffix(name, ".git")
	if name == "" || strings.ContainsAny(name, `\/:*?"<>|`) {
		return "", fmt.Errorf("invalid target folder name %q", folderName)
	}

	dest := filepath.Join(cleanRoot, name)
	if _, err := os.Stat(dest); err == nil {
		return "", fmt.Errorf("destination %q already exists", dest)
	}

	cctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "git", "clone", remoteURL, dest)
	sysproc.HideWindow(cmd)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("git clone failed: %s", msg)
	}
	return dest, nil
}
