package main

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Candidate is a scanned local asset.
type Candidate struct {
	Path     string `json:"path"`
	Category string `json:"category"`
	Exists   bool   `json:"exists"`
}

var knownRelPaths = []string{
	"tmp/vapid.env",
	"settings/push_subscriptions.yaml",
	"settings/workspaces.yaml",
}

// Scan lists candidate assets under worktree.
func Scan(worktree string) ([]Candidate, error) {
	seen := map[string]Candidate{}
	add := func(rel string) {
		rel = filepath.ToSlash(filepath.Clean(rel))
		rel = strings.TrimPrefix(rel, "./")
		if rel == "." || rel == "" {
			return
		}
		cat, _ := ClassifyPath(rel)
		abs := filepath.Join(worktree, filepath.FromSlash(rel))
		_, err := os.Stat(abs)
		exists := err == nil
		if !exists && cat == "other_local" {
			// Only surface other_local when the path exists (from git status).
			return
		}
		seen[rel] = Candidate{Path: rel, Category: cat, Exists: exists}
	}

	for _, p := range knownRelPaths {
		add(p)
	}
	// backlog data dir if present
	if st, err := os.Stat(filepath.Join(worktree, "shared", "kdb", "backlog", "data")); err == nil && st.IsDir() {
		add("shared/kdb/backlog/data")
	}

	cmd := exec.Command("git", "-C", worktree, "status", "--porcelain", "-uall")
	out, err := cmd.Output()
	if err == nil {
		sc := bufio.NewScanner(strings.NewReader(string(out)))
		for sc.Scan() {
			line := sc.Text()
			if len(line) < 4 {
				continue
			}
			path := strings.TrimSpace(line[3:])
			if i := strings.Index(path, " -> "); i >= 0 {
				path = path[i+4:]
			}
			path = strings.Trim(path, "\"")
			slash := filepath.ToSlash(path)
			if strings.HasPrefix(slash, "tmp/") ||
				strings.HasPrefix(slash, "settings/") ||
				strings.HasPrefix(slash, "shared/kdb/") ||
				strings.HasPrefix(slash, ".tern/") {
				add(slash)
			}
		}
	}

	outList := make([]Candidate, 0, len(seen))
	for _, c := range seen {
		// Prefer existing known paths; include missing known paths as exists=false.
		if c.Category != "other_local" || c.Exists {
			outList = append(outList, c)
		}
	}
	return outList, nil
}
