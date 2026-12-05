package skills

import (
	"encoding/json"
	"net/http"
	"path/filepath"
)

const basePath = "/api/web/skills"

// NewHandler serves GET /api/web/skills?work_dir=<abs>.
func NewHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != basePath {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		workDir := r.URL.Query().Get("work_dir")
		if workDir == "" || !filepath.IsAbs(workDir) {
			http.Error(w, "work_dir must be an absolute path", http.StatusBadRequest)
			return
		}
		items, err := List(workDir)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(items)
	})
}
