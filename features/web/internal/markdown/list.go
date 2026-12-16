package markdown

import (
	"cmp"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// maxListEntries caps the number of files returned by List (var so tests can lower it).
var maxListEntries = 2000

// FileEntry is one markdown file in a workspace listing.
type FileEntry struct {
	Path    string `json:"path"` // slash-separated, relative to work_dir
	Size    int64  `json:"size"`
	ModTime string `json:"mod_time"` // RFC3339 (UTC)
}

// ListResult is the response body of GET /api/web/markdown/files.
type ListResult struct {
	Files     []FileEntry `json:"files"`
	Truncated bool        `json:"truncated"`
}

type listed struct {
	entry FileEntry
	mod   time.Time
}

// List returns the .md files under workDir, newest first.
//
// Symlinks (files and directories) are never followed or listed, and
// excluded directories are skipped. When more than maxListEntries files are
// found the walk stops and Truncated is set.
func List(workDir string) (ListResult, error) {
	rootReal, err := filepath.EvalSymlinks(filepath.Clean(workDir))
	if err != nil {
		if os.IsNotExist(err) {
			return ListResult{}, ErrNotFound
		}
		return ListResult{}, fmt.Errorf("resolve work_dir: %w", err)
	}

	var found []listed
	truncated := false
	walkErr := filepath.WalkDir(rootReal, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == rootReal {
				return err
			}
			// Unreadable entries are ignored; unreadable directories are skipped.
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			if _, skip := excludedDirs[d.Name()]; skip && path != rootReal {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !isMarkdownName(d.Name()) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if len(found) >= maxListEntries {
			truncated = true
			return filepath.SkipAll
		}
		rel, err := filepath.Rel(rootReal, path)
		if err != nil {
			return nil
		}
		found = append(found, listed{
			entry: FileEntry{
				Path:    filepath.ToSlash(rel),
				Size:    info.Size(),
				ModTime: info.ModTime().UTC().Format(time.RFC3339),
			},
			mod: info.ModTime(),
		})
		return nil
	})
	if walkErr != nil {
		return ListResult{}, fmt.Errorf("walk work_dir: %w", walkErr)
	}

	slices.SortFunc(found, func(a, b listed) int {
		if c := b.mod.Compare(a.mod); c != 0 {
			return c
		}
		return cmp.Compare(a.entry.Path, b.entry.Path)
	})
	files := make([]FileEntry, 0, len(found))
	for _, f := range found {
		files = append(files, f.entry)
	}
	return ListResult{Files: files, Truncated: truncated}, nil
}
