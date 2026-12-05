package history

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/axsh/arctic-tern/shared/libs/go/agentservice"
	"github.com/axsh/arctic-tern/shared/libs/go/codingagent"
	"github.com/axsh/arctic-tern/shared/libs/go/logger"
	"github.com/axsh/arctic-tern/shared/libs/go/wayfinder/session"
)

const (
	sessionsPrefix = "/api/v1/sessions/"
	messagesSuffix = "/messages"
)

type sessionStore interface {
	codingagent.SessionStore
	agentservice.WorkDirSessionLister
}

// Handler serves GET /api/v1/sessions/{id}/messages?work_dir=<abs> and delegates everything else.
type Handler struct {
	next  http.Handler
	store sessionStore
	log   logger.Logger
}

// Wrap returns a handler that intercepts session history GET requests before next.
func Wrap(next http.Handler, store sessionStore, log logger.Logger) http.Handler {
	return &Handler{next: next, store: store, log: log}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || !strings.HasPrefix(r.URL.Path, sessionsPrefix) || !strings.HasSuffix(r.URL.Path, messagesSuffix) {
		h.next.ServeHTTP(w, r)
		return
	}
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, sessionsPrefix), messagesSuffix)
	if id == "" || strings.Contains(id, "/") {
		h.next.ServeHTTP(w, r)
		return
	}

	workDir := r.URL.Query().Get("work_dir")
	if workDir == "" {
		http.Error(w, "work_dir is required", http.StatusBadRequest)
		return
	}
	root := filepath.Clean(workDir)
	if !filepath.IsAbs(root) {
		http.Error(w, "work_dir must be an absolute path", http.StatusBadRequest)
		return
	}

	if _, err := h.store.ListByStorageRoot(root); err != nil {
		h.log.Error("failed to load sessions for history", "work_dir", root, "error", err)
		http.Error(w, "failed to load sessions", http.StatusInternalServerError)
		return
	}

	rec, err := h.store.Get(id)
	if err != nil || filepath.Clean(rec.WorkDir) != root || filepath.Clean(agentservice.EffectiveStorageRoot(rec)) != root {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}

	msgs, err := session.OpenCanonical(rec.SessionDir).LoadHistoryFrom(0)
	if err != nil {
		h.log.Error("failed to load session history", "session_id", id, "work_dir", root, "error", err)
		http.Error(w, "failed to load history", http.StatusInternalServerError)
		return
	}
	if msgs == nil {
		msgs = []session.Message{}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(msgs)
}
