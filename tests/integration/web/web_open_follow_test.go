package web

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestWebOpenFollow_EventsSSEWhenActive checks that bin/web proxies an active-turn
// GET .../events SSE stream (open-path follow contract).
func TestWebOpenFollow_EventsSSEWhenActive(t *testing.T) {
	fakeAgentd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/messages") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"role":"user","content":"hi","seq":1}]`))
			return
		}
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/events") {
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("Cache-Control", "no-cache")
			flusher := w.(http.Flusher)
			fmt.Fprint(w, "data: {\"type\":\"text\",\"content\":\"followed\"}\n\n")
			flusher.Flush()
			fmt.Fprint(w, "data: {\"type\":\"result\",\"usage\":{\"input_tokens\":1,\"output_tokens\":1}}\n\n")
			flusher.Flush()
			return
		}
		http.NotFound(w, r)
	}))
	defer fakeAgentd.Close()

	webURL, stop := startWeb(t, fakeAgentd.URL)
	defer stop()

	client := loggedInClient(t, webURL)
	req, err := http.NewRequest(http.MethodGet, webURL+"/api/v1/sessions/S1/events?work_dir=%2Fws-a", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Accept", "text/event-stream")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET /events: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("GET /events status=%d body=%s", resp.StatusCode, string(b))
	}
	ct := resp.Header.Get("Content-Type")
	if !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("Content-Type=%q, want text/event-stream", ct)
	}

	var gotFollowed bool
	deadline := time.After(3 * time.Second)
	scanner := bufio.NewScanner(resp.Body)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for scanner.Scan() {
			if strings.Contains(scanner.Text(), "followed") {
				gotFollowed = true
				return
			}
		}
	}()
	select {
	case <-done:
	case <-deadline:
		t.Fatal("timed out waiting for followed SSE text")
	}
	if !gotFollowed {
		t.Fatal("SSE body did not include followed text event")
	}
}

// TestWebOpenFollow_Events409WhenIdle checks idle sessions return 409 on /events.
func TestWebOpenFollow_Events409WhenIdle(t *testing.T) {
	fakeAgentd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/events") {
			http.Error(w, "no active turn", http.StatusConflict)
			return
		}
		http.NotFound(w, r)
	}))
	defer fakeAgentd.Close()

	webURL, stop := startWeb(t, fakeAgentd.URL)
	defer stop()

	client := loggedInClient(t, webURL)
	resp, err := client.Get(webURL + "/api/v1/sessions/S1/events?work_dir=%2Fws-a")
	if err != nil {
		t.Fatalf("GET /events: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("GET /events status=%d body=%s, want 409", resp.StatusCode, string(body))
	}
}
