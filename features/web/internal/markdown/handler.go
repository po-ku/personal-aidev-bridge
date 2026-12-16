package markdown

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const (
	filePath = "/api/web/markdown"
	listPath = "/api/web/markdown/files"
)

// RegisteredFunc reports whether workDir is a registered workspace.
type RegisteredFunc func(workDir string) (bool, error)

// FileResponse is the response body of GET /api/web/markdown.
type FileResponse struct {
	Path    string `json:"path"`    // requested path, cleaned, slash-separated
	Content string `json:"content"` // raw markdown text
	Size    int64  `json:"size"`
	ModTime string `json:"mod_time"` // RFC3339 (UTC)
}

// openFunc opens a resolved absolute path for reading. It is a test seam;
// production uses os.Open.
type openFunc func(abs string) (io.ReadCloser, error)

// NewHandler serves GET /api/web/markdown and GET /api/web/markdown/files.
// Only registered workspaces are readable; see Resolve for path rules.
func NewHandler(registered RegisteredFunc) http.Handler {
	return newHandlerWith(registered, func(abs string) (io.ReadCloser, error) { return os.Open(abs) })
}

func newHandlerWith(registered RegisteredFunc, open openFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != filePath && r.URL.Path != listPath {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		workDir := r.URL.Query().Get("work_dir")
		if workDir == "" || !filepath.IsAbs(workDir) {
			http.Error(w, "work_dir must be an absolute path", http.StatusBadRequest)
			return
		}
		ok, err := registered(workDir)
		if err != nil {
			log.Printf("markdown: registry lookup failed: %v", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if !ok {
			http.Error(w, "work_dir is not a registered workspace", http.StatusForbidden)
			return
		}

		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")

		if r.URL.Path == listPath {
			serveList(w, workDir)
			return
		}
		serveFile(w, open, workDir, r.URL.Query().Get("path"))
	})
}

func serveList(w http.ResponseWriter, workDir string) {
	res, err := List(workDir)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, res)
}

func serveFile(w http.ResponseWriter, open openFunc, workDir, rel string) {
	if rel == "" {
		http.Error(w, "path is required", http.StatusBadRequest)
		return
	}
	t, err := Resolve(workDir, rel)
	if err != nil {
		writeError(w, err)
		return
	}
	f, err := open(t.Abs)
	if err != nil {
		writeError(w, err)
		return
	}
	defer f.Close()
	// Bounded read: a file that grew after Resolve must not exhaust memory.
	data, err := io.ReadAll(io.LimitReader(f, MaxFileBytes+1))
	if err != nil {
		writeError(w, err)
		return
	}
	if int64(len(data)) > MaxFileBytes {
		writeError(w, ErrTooLarge)
		return
	}
	writeJSON(w, FileResponse{
		Path:    filepath.ToSlash(filepath.Clean(filepath.FromSlash(rel))),
		Content: string(data),
		Size:    int64(len(data)),
		ModTime: t.ModTime.UTC().Format(time.RFC3339),
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError maps sentinel errors to HTTP statuses. Responses carry only the
// fixed sentinel text so absolute paths and file contents never leak.
func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidPath):
		http.Error(w, ErrInvalidPath.Error(), http.StatusBadRequest)
	case errors.Is(err, ErrOutsideRoot):
		http.Error(w, ErrOutsideRoot.Error(), http.StatusForbidden)
	case errors.Is(err, ErrNotFound), errors.Is(err, os.ErrNotExist):
		http.Error(w, ErrNotFound.Error(), http.StatusNotFound)
	case errors.Is(err, ErrTooLarge):
		http.Error(w, ErrTooLarge.Error(), http.StatusRequestEntityTooLarge)
	default:
		log.Printf("markdown: request failed: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}
