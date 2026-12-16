// Package markdown serves read-only access to .md files inside a registered
// workspace: a file listing and single-file content. All path validation lives
// in Resolve so that both endpoints share the same safety rules.
package markdown

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// MaxFileBytes is the largest markdown file the API will serve (2 MiB).
const MaxFileBytes int64 = 2 << 20

var (
	// ErrInvalidPath is returned for malformed, non-markdown or excluded paths (HTTP 400).
	ErrInvalidPath = errors.New("invalid markdown path")
	// ErrOutsideRoot is returned when a path resolves outside work_dir (HTTP 403).
	ErrOutsideRoot = errors.New("path escapes work_dir")
	// ErrNotFound is returned when the file (or work_dir) does not exist (HTTP 404).
	ErrNotFound = errors.New("markdown file not found")
	// ErrTooLarge is returned when the file exceeds MaxFileBytes (HTTP 413).
	ErrTooLarge = errors.New("markdown file too large")
)

// excludedDirs are never listed or served, at any depth.
var excludedDirs = map[string]struct{}{".git": {}, "node_modules": {}}

// Target is a resolved, validated markdown file.
type Target struct {
	Abs     string    // real path after symlink resolution (inside the real root)
	Rel     string    // slash-separated path relative to the real root
	Size    int64     // file size in bytes
	ModTime time.Time // last modification time
}

// Resolve validates rel against workDir and returns the target file.
//
// rel must be a clean workspace-relative path to a regular .md file. Symlinks
// are resolved and the real path must stay inside the real work_dir; the
// extension and excluded-directory checks are repeated on the real path so a
// symlink cannot smuggle in a non-markdown or excluded file.
func Resolve(workDir, rel string) (Target, error) {
	if rel == "" || strings.ContainsRune(rel, 0) || strings.HasPrefix(rel, "/") || filepath.IsAbs(rel) {
		return Target{}, ErrInvalidPath
	}
	clean := filepath.Clean(filepath.FromSlash(rel))
	if clean == "." || escapesRoot(clean) {
		return Target{}, ErrInvalidPath
	}
	if !isMarkdownName(clean) || hasExcludedSegment(clean) {
		return Target{}, ErrInvalidPath
	}

	rootReal, err := filepath.EvalSymlinks(filepath.Clean(workDir))
	if err != nil {
		if os.IsNotExist(err) {
			return Target{}, ErrNotFound
		}
		return Target{}, fmt.Errorf("resolve work_dir: %w", err)
	}
	real, err := filepath.EvalSymlinks(filepath.Join(rootReal, clean))
	if err != nil {
		if os.IsNotExist(err) {
			return Target{}, ErrNotFound
		}
		return Target{}, fmt.Errorf("resolve path: %w", err)
	}
	relReal, err := filepath.Rel(rootReal, real)
	if err != nil || escapesRoot(relReal) {
		return Target{}, ErrOutsideRoot
	}
	if !isMarkdownName(relReal) || hasExcludedSegment(relReal) {
		return Target{}, ErrInvalidPath
	}

	info, err := os.Stat(real)
	if err != nil {
		if os.IsNotExist(err) {
			return Target{}, ErrNotFound
		}
		return Target{}, fmt.Errorf("stat: %w", err)
	}
	if !info.Mode().IsRegular() {
		return Target{}, ErrNotFound
	}
	if info.Size() > MaxFileBytes {
		return Target{}, ErrTooLarge
	}
	return Target{
		Abs:     real,
		Rel:     filepath.ToSlash(relReal),
		Size:    info.Size(),
		ModTime: info.ModTime(),
	}, nil
}

// escapesRoot reports whether a cleaned relative path points above its root.
func escapesRoot(rel string) bool {
	return rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func isMarkdownName(path string) bool {
	return strings.ToLower(filepath.Ext(path)) == ".md"
}

func hasExcludedSegment(rel string) bool {
	for _, seg := range strings.Split(rel, string(filepath.Separator)) {
		if _, ok := excludedDirs[seg]; ok {
			return true
		}
	}
	return false
}
