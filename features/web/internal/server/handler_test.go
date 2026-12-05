package server

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/po-ku/personal-aidev-bridge/shared/libs/go/notify"
)

func mustParseURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse url %q: %v", raw, err)
	}
	return u
}

func TestHandler_ProxiesSSEWithoutBuffering(t *testing.T) {
	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "no flusher", http.StatusInternalServerError)
			return
		}
		fmt.Fprint(w, "data: first\n\n")
		flusher.Flush()
		<-release
		fmt.Fprint(w, "data: second\n\n")
		flusher.Flush()
	}))
	defer upstream.Close()

	srv := httptest.NewServer(NewHandler(mustParseURL(t, upstream.URL), fstest.MapFS{}, nil))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/events")
	if err != nil {
		t.Fatalf("GET /api/v1/events: %v", err)
	}
	defer resp.Body.Close()

	rd := bufio.NewReader(resp.Body)
	lineCh := make(chan string, 1)
	go func() {
		line, _ := rd.ReadString('\n')
		lineCh <- line
	}()

	select {
	case line := <-lineCh:
		if strings.TrimSpace(line) != "data: first" {
			close(release)
			t.Fatalf("first line = %q, want %q", line, "data: first")
		}
	case <-time.After(3 * time.Second):
		close(release)
		t.Fatal("timed out waiting for first SSE event")
	}
	close(release)
}

func TestHandler_ForwardsAPIPathAndQuery(t *testing.T) {
	var gotPath, gotQuery string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`[]`))
	}))
	defer upstream.Close()

	h := NewHandler(mustParseURL(t, upstream.URL), fstest.MapFS{}, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/sessions?work_dir=%2Fws-a", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if gotPath != "/api/v1/sessions" || gotQuery != "work_dir=%2Fws-a" {
		t.Fatalf("upstream got path=%q query=%q", gotPath, gotQuery)
	}
}

func TestHandler_ServesIndexForClientRoute(t *testing.T) {
	static := fstest.MapFS{
		"index.html": {Data: []byte(`<html><body><div id="root"></div></body></html>`)},
	}
	h := NewHandler(mustParseURL(t, "http://127.0.0.1:8787"), static, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/tasks/x", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `id="root"`) {
		t.Fatalf("body = %q, want index.html", rec.Body.String())
	}
}

func TestHandler_ServesStaticAsset(t *testing.T) {
	static := fstest.MapFS{
		"index.html":    {Data: []byte(`<html></html>`)},
		"assets/app.js": {Data: []byte(`console.log("ok");`)},
	}
	h := NewHandler(mustParseURL(t, "http://127.0.0.1:8787"), static, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/app.js", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body, _ := io.ReadAll(rec.Result().Body)
	if string(body) != `console.log("ok");` {
		t.Fatalf("body = %q, want JS asset", string(body))
	}
}

func TestHandler_Returns503WhenNotBuilt(t *testing.T) {
	h := NewHandler(mustParseURL(t, "http://127.0.0.1:8787"), fstest.MapFS{}, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "scripts/process/build.sh") {
		t.Fatalf("body = %q, want build hint", rec.Body.String())
	}
}

func TestHandler_RejectsPOSTOutsideAPI(t *testing.T) {
	h := NewHandler(mustParseURL(t, "http://127.0.0.1:8787"), fstest.MapFS{}, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
}

type recordingNotifier struct {
	ch chan notify.Event
}

func (r *recordingNotifier) Notify(_ context.Context, ev notify.Event) error {
	r.ch <- ev
	return nil
}

func TestHandler_NotifiesOnMessageSSEResult(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"type\":\"text\",\"content\":\"hi\"}\n\n")
		flusher.Flush()
		fmt.Fprint(w, "data: {\"type\":\"result\",\"content\":\"done\"}\n\n")
		flusher.Flush()
	}))
	defer upstream.Close()

	recN := &recordingNotifier{ch: make(chan notify.Event, 1)}
	srv := httptest.NewServer(NewHandler(mustParseURL(t, upstream.URL), fstest.MapFS{}, recN))
	defer srv.Close()

	resp, err := http.Post(srv.URL+"/api/v1/sessions/S1/messages?work_dir=%2Fws-a", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("POST messages: %v", err)
	}
	_, _ = io.ReadAll(resp.Body)
	resp.Body.Close()

	select {
	case got := <-recN.ch:
		if got.Kind != notify.EventTurnCompleted || got.SessionID != "S1" || got.WorkDir != "/ws-a" {
			t.Fatalf("notify = %+v, want kind=turn_completed session=S1 work_dir=/ws-a", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for notify")
	}
}
