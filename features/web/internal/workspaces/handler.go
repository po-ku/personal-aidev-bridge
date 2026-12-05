package workspaces

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

const basePath = "/api/web/workspaces"

// NewHandler serves GET/POST /api/web/workspaces and DELETE /api/web/workspaces/{name}.
func NewHandler(store *Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == basePath {
			switch r.Method {
			case http.MethodGet:
				items, err := store.List()
				if err != nil {
					http.Error(w, "failed to load workspaces", http.StatusInternalServerError)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_ = json.NewEncoder(w).Encode(items)
			case http.MethodPost:
				var req Workspace
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					http.Error(w, "invalid json", http.StatusBadRequest)
					return
				}
				added, err := store.Add(req)
				if err != nil {
					switch {
					case errors.Is(err, ErrInvalidWorkspace):
						http.Error(w, err.Error(), http.StatusBadRequest)
					case errors.Is(err, ErrDuplicateWorkspace):
						http.Error(w, err.Error(), http.StatusConflict)
					default:
						http.Error(w, "failed to save workspace", http.StatusInternalServerError)
					}
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusCreated)
				_ = json.NewEncoder(w).Encode(added)
			default:
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			}
			return
		}

		if strings.HasPrefix(r.URL.Path, basePath+"/") {
			name := strings.TrimPrefix(r.URL.Path, basePath+"/")
			if r.Method != http.MethodDelete || name == "" || strings.Contains(name, "/") {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if err := store.Remove(name); err != nil {
				if errors.Is(err, ErrNotFound) {
					http.Error(w, "workspace not found", http.StatusNotFound)
					return
				}
				http.Error(w, "failed to remove workspace", http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}

		http.NotFound(w, r)
	})
}
