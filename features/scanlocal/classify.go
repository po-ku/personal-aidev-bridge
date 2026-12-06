package main

import (
	"path/filepath"
	"strings"
)

// ClassifyPath maps a worktree-relative path to a category and path_glob.
func ClassifyPath(relPath string) (category, pathGlob string) {
	rel := filepath.ToSlash(filepath.Clean(relPath))
	rel = strings.TrimPrefix(rel, "./")
	switch {
	case rel == "tmp/vapid.env":
		return "vapid_env", "tmp/vapid.env"
	case rel == "settings/push_subscriptions.yaml":
		return "push_subscriptions", "settings/push_subscriptions.yaml"
	case rel == "settings/workspaces.yaml":
		return "workspaces_yaml", "settings/workspaces.yaml"
	case strings.HasPrefix(rel, "shared/kdb/backlog/data/") || rel == "shared/kdb/backlog/data":
		return "backlog_data", "shared/kdb/backlog/data/**"
	default:
		return "other_local", "*"
	}
}
