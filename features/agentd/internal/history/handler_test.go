package history

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/axsh/arctic-tern/shared/libs/go/agentservice"
	"github.com/axsh/arctic-tern/shared/libs/go/codingagent"
	"github.com/axsh/arctic-tern/shared/libs/go/logger"
	"github.com/axsh/arctic-tern/shared/libs/go/wayfinder/session"
)

type passThrough struct{ called bool }

func (p *passThrough) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	p.called = true
	w.WriteHeader(http.StatusOK)
}

func createSessionWithMessages(t *testing.T, root, id string, msgs []session.Message) {
	t.Helper()
	store := agentservice.NewWorkspaceSessionStore()
	dir := agentservice.CanonicalSessionDir(root, id)
	rec := &codingagent.SessionRecord{
		ID:          id,
		AgentName:   "cursor",
		Status:      codingagent.StatusActive,
		WorkDir:     root,
		StorageRoot: root,
		SessionDir:  dir,
	}
	if err := store.Create(rec); err != nil {
		t.Fatalf("create session %s: %v", id, err)
	}
	for _, m := range msgs {
		if err := agentservice.AppendSessionMessage(dir, m); err != nil {
			t.Fatalf("append message: %v", err)
		}
	}
}

func TestHistoryHandlerRouting(t *testing.T) {
	root := t.TempDir()
	cases := []struct {
		name   string
		method string
		target string
	}{
		{name: "POST messages is passed through", method: http.MethodPost, target: "/api/v1/sessions/S1/messages"},
		{name: "GET session is passed through", method: http.MethodGet, target: "/api/v1/sessions/S1?work_dir=" + root},
		{name: "DELETE session is passed through", method: http.MethodDelete, target: "/api/v1/sessions/S1?work_dir=" + root},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			next := &passThrough{}
			h := Wrap(next, agentservice.NewWorkspaceSessionStore(), logger.NewDefault(logger.LevelError))
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.target, nil))
			if !next.called {
				t.Fatalf("expected pass-through for %s %s", tc.method, tc.target)
			}
		})
	}
}

func TestHistoryHandlerValidationAndIsolation(t *testing.T) {
	root := t.TempDir()
	createSessionWithMessages(t, root, "S1", nil)

	cases := []struct {
		name   string
		target string
		want   int
	}{
		{name: "missing work_dir", target: "/api/v1/sessions/S1/messages", want: http.StatusBadRequest},
		{name: "relative work_dir", target: "/api/v1/sessions/S1/messages?work_dir=ws-a", want: http.StatusBadRequest},
		{name: "unknown session", target: "/api/v1/sessions/S9/messages?work_dir=" + root, want: http.StatusNotFound},
		{name: "other workspace", target: "/api/v1/sessions/S1/messages?work_dir=" + t.TempDir(), want: http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := Wrap(&passThrough{}, agentservice.NewWorkspaceSessionStore(), logger.NewDefault(logger.LevelError))
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.target, nil))
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}

func TestHistoryHandlerReturnsMessages(t *testing.T) {
	root := t.TempDir()
	createSessionWithMessages(t, root, "S1", []session.Message{
		{Role: "user", Content: "hello", Timestamp: time.Now().UTC()},
		{Role: "assistant", Content: "hi there", Timestamp: time.Now().UTC()},
	})

	h := Wrap(&passThrough{}, agentservice.NewWorkspaceSessionStore(), logger.NewDefault(logger.LevelError))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/sessions/S1/messages?work_dir="+root, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}

	var msgs []session.Message
	if err := json.Unmarshal(rec.Body.Bytes(), &msgs); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(msgs) != 2 || msgs[0].Content != "hello" || msgs[1].Content != "hi there" {
		t.Fatalf("unexpected messages: %+v", msgs)
	}
}
