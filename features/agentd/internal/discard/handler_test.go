package discard

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/axsh/arctic-tern/shared/libs/go/agentservice"
	"github.com/axsh/arctic-tern/shared/libs/go/codingagent"
	"github.com/axsh/arctic-tern/shared/libs/go/logger"
)

// fakeCtl records the calls that stop a running turn.
type fakeCtl struct {
	cancelled    []string
	unregistered []string
}

func (f *fakeCtl) CancelExecution(id string) bool {
	f.cancelled = append(f.cancelled, id)
	return true
}

func (f *fakeCtl) UnregisterActiveSession(id string) {
	f.unregistered = append(f.unregistered, id)
}

// passThrough is the next handler. It records that it was called and answers 200.
type passThrough struct{ called bool }

func (p *passThrough) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	p.called = true
	w.WriteHeader(http.StatusOK)
}

// createSession stores a session the way arctic-tern does: record.json under {root}/.tern/{id}/.
func createSession(t *testing.T, root, id string) {
	t.Helper()
	store := agentservice.NewWorkspaceSessionStore()
	rec := &codingagent.SessionRecord{
		ID:          id,
		AgentName:   "cursor",
		Status:      codingagent.StatusActive,
		WorkDir:     root,
		StorageRoot: root,
		SessionDir:  agentservice.CanonicalSessionDir(root, id),
	}
	if err := store.Create(rec); err != nil {
		t.Fatalf("create session %s: %v", id, err)
	}
}

// newStore returns a store that knows nothing yet, as after an agentd restart.
func newStore() *agentservice.WorkspaceSessionStore {
	return agentservice.NewWorkspaceSessionStore()
}

// serve sends one request through the handler and returns the response recorder.
func serve(h http.Handler, method, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func testLogger() logger.Logger { return logger.NewDefault(logger.LevelError) }

func exists(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Stat(path)
	if err == nil {
		return true
	}
	if errors.Is(err, os.ErrNotExist) {
		return false
	}
	t.Fatalf("stat %s: %v", path, err)
	return false
}

// TestDiscardHandlerRouting checks which requests the handler takes and which it passes on.
func TestDiscardHandlerRouting(t *testing.T) {
	root := t.TempDir()
	createSession(t, root, "S1")

	cases := []struct {
		name       string
		method     string
		target     string
		wantNext   bool
		wantStatus int
	}{
		{name: "GET is passed through", method: http.MethodGet, target: "/api/v1/sessions/S1?work_dir=" + root, wantNext: true, wantStatus: http.StatusOK},
		{name: "child path is passed through", method: http.MethodDelete, target: "/api/v1/sessions/S1/terminate", wantNext: true, wantStatus: http.StatusOK},
		{name: "other API path is passed through", method: http.MethodGet, target: "/api/v1/sessions?work_dir=" + root, wantNext: true, wantStatus: http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			next := &passThrough{}
			ctl := &fakeCtl{}
			h := Wrap(next, ctl, newStore(), testLogger())
			rec := serve(h, tc.method, tc.target)
			if next.called != tc.wantNext {
				t.Fatalf("next called = %v, want %v", next.called, tc.wantNext)
			}
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if len(ctl.cancelled) != 0 {
				t.Fatalf("pass-through request cancelled %v", ctl.cancelled)
			}
		})
	}
}

// TestDiscardHandlerRejectsBadRequests checks the 400 and 404 answers for bad input.
func TestDiscardHandlerRejectsBadRequests(t *testing.T) {
	root := t.TempDir()
	createSession(t, root, "S1")

	cases := []struct {
		name   string
		target string
		want   int
	}{
		{name: "work_dir missing", target: "/api/v1/sessions/S1", want: http.StatusBadRequest},
		{name: "work_dir relative", target: "/api/v1/sessions/S1?work_dir=ws-a", want: http.StatusBadRequest},
		{name: "empty id", target: "/api/v1/sessions/?work_dir=" + root, want: http.StatusNotFound},
		{name: "unknown id", target: "/api/v1/sessions/S9?work_dir=" + root, want: http.StatusNotFound},
		{name: "id from another workspace", target: "/api/v1/sessions/S1?work_dir=" + t.TempDir(), want: http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctl := &fakeCtl{}
			h := Wrap(&passThrough{}, ctl, newStore(), testLogger())
			rec := serve(h, http.MethodDelete, tc.target)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
			if len(ctl.cancelled) != 0 {
				t.Fatalf("rejected request cancelled %v", ctl.cancelled)
			}
			if !exists(t, filepath.Join(root, ".tern", "S1", "record.json")) {
				t.Fatal("rejected request removed the session on disk")
			}
		})
	}
}

// TestDiscardHandlerDeletesSession checks the normal path: the disk, the cache, and the running turn.
func TestDiscardHandlerDeletesSession(t *testing.T) {
	root := t.TempDir()
	createSession(t, root, "S1")
	createSession(t, root, "S2") // a sibling session must survive

	store := newStore() // fresh store: the handler reloads the record from disk
	ctl := &fakeCtl{}
	h := Wrap(&passThrough{}, ctl, store, testLogger())

	rec := serve(h, http.MethodDelete, "/api/v1/sessions/S1?work_dir="+root)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body %q", rec.Code, rec.Body.String())
	}
	if exists(t, filepath.Join(root, ".tern", "S1")) {
		t.Error("session directory still exists on disk")
	}
	if !exists(t, filepath.Join(root, ".tern", "S2", "record.json")) {
		t.Error("sibling session was removed")
	}
	if _, err := store.Get("S1"); err == nil {
		t.Error("session is still in the store cache")
	}
	if len(ctl.cancelled) != 1 || ctl.cancelled[0] != "S1" {
		t.Errorf("cancelled = %v, want [S1]", ctl.cancelled)
	}
	if len(ctl.unregistered) != 1 || ctl.unregistered[0] != "S1" {
		t.Errorf("unregistered = %v, want [S1]", ctl.unregistered)
	}
}

// TestDiscardHandlerRefusesSessionDirOutsideWayfinder checks that a record pointing outside
// {root}/.tern is refused: nothing is removed, and the running turn is not stopped.
func TestDiscardHandlerRefusesSessionDirOutsideWayfinder(t *testing.T) {
	root := t.TempDir()
	createSession(t, root, "S1")

	outside := t.TempDir()
	keep := filepath.Join(outside, "keep.txt")
	if err := os.WriteFile(keep, []byte("keep"), 0o644); err != nil {
		t.Fatalf("write keep file: %v", err)
	}
	// Tamper with record.json so that session_dir points outside the workspace.
	recPath := filepath.Join(root, ".tern", "S1", "record.json")
	rec := &codingagent.SessionRecord{}
	data, err := os.ReadFile(recPath)
	if err != nil {
		t.Fatalf("read record: %v", err)
	}
	if err := json.Unmarshal(data, rec); err != nil {
		t.Fatalf("parse record: %v", err)
	}
	rec.SessionDir = outside
	tampered, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		t.Fatalf("marshal tampered record: %v", err)
	}
	if err := os.WriteFile(recPath, tampered, 0o644); err != nil {
		t.Fatalf("write tampered record: %v", err)
	}

	ctl := &fakeCtl{}
	h := Wrap(&passThrough{}, ctl, newStore(), testLogger())
	resp := serve(h, http.MethodDelete, "/api/v1/sessions/S1?work_dir="+root)
	if resp.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", resp.Code)
	}
	if !exists(t, keep) {
		t.Error("file outside the workspace was removed")
	}
	if !exists(t, recPath) {
		t.Error("record was removed although deletion was refused")
	}
	if len(ctl.cancelled) != 0 {
		t.Errorf("running turn was cancelled (%v) although deletion was refused", ctl.cancelled)
	}
}

// TestDiscardHandlerKeepsCacheWhenRemoveFails checks that a failed disk removal leaves the
// session in place, so the caller can retry.
func TestDiscardHandlerKeepsCacheWhenRemoveFails(t *testing.T) {
	root := t.TempDir()
	createSession(t, root, "S1")

	original := removeAll
	removeAll = func(string) error { return errors.New("injected removal failure") }
	t.Cleanup(func() { removeAll = original })

	store := newStore()
	h := Wrap(&passThrough{}, &fakeCtl{}, store, testLogger())
	rec := serve(h, http.MethodDelete, "/api/v1/sessions/S1?work_dir="+root)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if !exists(t, filepath.Join(root, ".tern", "S1", "record.json")) {
		t.Error("record was removed although the directory could not be removed")
	}
	if _, err := store.Get("S1"); err != nil {
		t.Errorf("session left the cache although deletion failed: %v", err)
	}
}

// TestWithinDir checks the containment rule used before any removal.
func TestWithinDir(t *testing.T) {
	cases := []struct {
		child, parent string
		want          bool
	}{
		{"/ws/.tern/S1", "/ws/.tern", true},
		{"/ws/.tern", "/ws/.tern", false},
		{"/ws/.tern/../S1", "/ws/.tern", false},
		{"/ws/other/S1", "/ws/.tern", false},
		{"/ws/.tern2/S1", "/ws/.tern", false},
	}
	for _, tc := range cases {
		if got := withinDir(tc.child, tc.parent); got != tc.want {
			t.Errorf("withinDir(%q, %q) = %v, want %v", tc.child, tc.parent, got, tc.want)
		}
	}
}
