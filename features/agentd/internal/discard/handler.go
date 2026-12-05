package discard

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/axsh/arctic-tern/shared/libs/go/agentservice"
	"github.com/axsh/arctic-tern/shared/libs/go/codingagent"
	"github.com/axsh/arctic-tern/shared/libs/go/logger"
)

const sessionsPrefix = "/api/v1/sessions/"

// removeAll is overridden in tests to inject disk-removal failures.
var removeAll = os.RemoveAll

// sessionStore is what discard needs from the session store.
// *agentservice.WorkspaceSessionStore satisfies it.
type sessionStore interface {
	codingagent.SessionStore
	agentservice.WorkDirSessionLister
}

// execControl is the subset of *agentservice.Server used to stop a running turn.
type execControl interface {
	CancelExecution(id string) bool
	UnregisterActiveSession(id string)
}

// Handler serves DELETE /api/v1/sessions/{id} and delegates everything else.
type Handler struct {
	next  http.Handler
	ctl   execControl
	store sessionStore
	log   logger.Logger
}

// Wrap returns a handler that intercepts session deletion before next.
func Wrap(next http.Handler, ctl execControl, store sessionStore, log logger.Logger) http.Handler {
	return &Handler{
		next:  next,
		ctl:   ctl,
		store: store,
		log:   log,
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete || !strings.HasPrefix(r.URL.Path, sessionsPrefix) {
		h.next.ServeHTTP(w, r)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, sessionsPrefix)
	if strings.Contains(id, "/") {
		h.next.ServeHTTP(w, r)
		return
	}
	if id == "" {
		http.Error(w, "session not found", http.StatusNotFound)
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
		h.log.Error("failed to load sessions for work_dir", "work_dir", root, "error", err)
		http.Error(w, "failed to load sessions", http.StatusInternalServerError)
		return
	}

	rec, err := h.store.Get(id)
	if err != nil || filepath.Clean(rec.WorkDir) != root || filepath.Clean(agentservice.EffectiveStorageRoot(rec)) != root {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}

	dir := filepath.Clean(rec.SessionDir)
	wayfinderDir := agentservice.WayfinderDir(root)
	if !withinDir(dir, wayfinderDir) {
		h.log.Error("refusing to remove session_dir outside wayfinder dir", "session_id", id, "work_dir", root)
		http.Error(w, "invalid session directory", http.StatusInternalServerError)
		return
	}

	h.ctl.CancelExecution(id)
	h.ctl.UnregisterActiveSession(id)

	if err := removeAll(dir); err != nil {
		h.log.Error("failed to remove session directory", "session_id", id, "work_dir", root, "error", err)
		http.Error(w, "failed to remove session directory", http.StatusInternalServerError)
		return
	}

	if err := h.store.Delete(id); err != nil {
		h.log.Error("failed to delete session from store", "session_id", id, "work_dir", root, "error", err)
		http.Error(w, "failed to delete session", http.StatusInternalServerError)
		return
	}

	h.log.Info("discarded session", "session_id", id, "work_dir", root)
	w.WriteHeader(http.StatusNoContent)
}

// withinDir reports whether child is strictly inside parent (after Clean).
func withinDir(child, parent string) bool {
	c := filepath.Clean(child)
	p := filepath.Clean(parent)
	rel, err := filepath.Rel(p, c)
	if err != nil || rel == "." || filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
