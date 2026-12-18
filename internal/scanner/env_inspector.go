package scanner

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"dev-dashboard/internal/types"
)

// InspectEnvFiles finds .env* files (depth <= 2) in projectPath, parses variables, and compares against .env.example.
func InspectEnvFiles(projectPath string) ([]types.EnvFileSummary, error) {
	cleanRoot := filepath.Clean(projectPath)
	var envPaths []string

	err := walkEnvDepth(cleanRoot, 0, 2, &envPaths)
	if err != nil {
		return []types.EnvFileSummary{}, err
	}
	sort.Strings(envPaths)

	exampleKeysByDir := map[string]map[string]bool{}
	parsedMap := map[string][]types.EnvVarEntry{}

	for _, full := range envPaths {
		vars := parseEnvFile(full)
		parsedMap[full] = vars
		base := strings.ToLower(filepath.Base(full))
		if base == ".env.example" || base == ".env.sample" || base == ".env.template" {
			dir := filepath.Dir(full)
			set := map[string]bool{}
			for _, v := range vars {
				set[v.Key] = true
			}
			exampleKeysByDir[dir] = set
		}
	}

	summaries := make([]types.EnvFileSummary, 0, len(envPaths))
	for _, full := range envPaths {
		rel, _ := filepath.Rel(cleanRoot, full)
		vars := parsedMap[full]
		if vars == nil {
			vars = []types.EnvVarEntry{}
		}
		missing := make([]string, 0)
		extra := make([]string, 0)

		base := strings.ToLower(filepath.Base(full))
		isExample := base == ".env.example" || base == ".env.sample" || base == ".env.template"
		if !isExample {
			if exSet, ok := exampleKeysByDir[filepath.Dir(full)]; ok {
				curSet := map[string]bool{}
				for _, v := range vars {
					curSet[v.Key] = true
					if !exSet[v.Key] {
						extra = append(extra, v.Key)
					}
				}
				for k := range exSet {
					if !curSet[k] {
						missing = append(missing, k)
					}
				}
				sort.Strings(missing)
				sort.Strings(extra)
			}
		}

		summaries = append(summaries, types.EnvFileSummary{
			RelPath:            rel,
			FullPath:           full,
			Vars:               vars,
			MissingFromExample: missing,
			ExtraNotInExample:  extra,
		})
	}
	return summaries, nil
}

// ExportEnvBackup copies all .env* files from projectPath into destDir/<projectName>-env-backup/.
func ExportEnvBackup(projectPath, destDir string) (string, int, error) {
	if strings.TrimSpace(destDir) == "" {
		return "", 0, errors.New("destination folder required")
	}
	cleanProj := filepath.Clean(projectPath)
	summaries, err := InspectEnvFiles(cleanProj)
	if err != nil {
		return "", 0, err
	}
	if len(summaries) == 0 {
		return "", 0, errors.New("no .env files found in project")
	}

	outDir := filepath.Join(filepath.Clean(destDir), filepath.Base(cleanProj)+"-env-backup")
	copied := 0
	for _, s := range summaries {
		data, err := os.ReadFile(s.FullPath)
		if err != nil {
			continue
		}
		target := filepath.Join(outDir, s.RelPath)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return outDir, copied, err
		}
		if err := os.WriteFile(target, data, 0o600); err != nil {
			return outDir, copied, err
		}
		copied++
	}
	return outDir, copied, nil
}

func walkEnvDepth(dir string, depth, maxDepth int, out *[]string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	for _, e := range entries {
		name := e.Name()
		full := filepath.Join(dir, name)
		if e.IsDir() {
			if depth < maxDepth && !shouldSkipEnvDir(name) {
				_ = walkEnvDepth(full, depth+1, maxDepth, out)
			}
			continue
		}
		lower := strings.ToLower(name)
		if lower == ".env" || strings.HasPrefix(lower, ".env.") {
			*out = append(*out, full)
		}
	}
	return nil
}

func shouldSkipEnvDir(name string) bool {
	switch strings.ToLower(name) {
	case ".git", "node_modules", ".venv", "venv", "library", "temp", "obj", "bin", ".next", "dist", "build", "target":
		return true
	}
	return false
}

func parseEnvFile(path string) []types.EnvVarEntry {
	f, err := os.Open(path)
	if err != nil {
		return []types.EnvVarEntry{}
	}
	defer f.Close()

	vars := make([]types.EnvVarEntry, 0)
	sc := bufio.NewScanner(f)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		eq := strings.Index(line, "=")
		if eq <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		vars = append(vars, types.EnvVarEntry{
			Key:   key,
			Value: val,
			Line:  lineNo,
		})
	}
	return vars
}
