package front

import (
	"bufio"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestProxyFlushesSSEImmediately verifies that the reverse proxy flushes the first
// SSE event to the client before the upstream sends the second event.
func TestProxyFlushesSSEImmediately(t *testing.T) {
	releaseSecond := make(chan struct{})

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}
		fmt.Fprint(w, "data: first\n\n")
		flusher.Flush()

		<-releaseSecond

		fmt.Fprint(w, "data: second\n\n")
		flusher.Flush()
	}))
	defer upstream.Close()

	proxySrv := httptest.NewServer(Proxy(upstream.URL))
	defer proxySrv.Close()

	resp, err := http.Get(proxySrv.URL + "/events")
	if err != nil {
		t.Fatalf("GET /events: %v", err)
	}
	defer resp.Body.Close()

	scanner := bufio.NewScanner(resp.Body)
	gotFirst := make(chan string, 1)
	go func() {
		for scanner.Scan() {
			if line := scanner.Text(); line != "" {
				gotFirst <- line
				return
			}
		}
		gotFirst <- ""
	}()

	select {
	case line := <-gotFirst:
		if line != "data: first" {
			t.Fatalf("first event = %q, want %q", line, "data: first")
		}
	case <-time.After(3 * time.Second):
		close(releaseSecond)
		t.Fatal("timed out waiting for first SSE event before second event was sent")
	}

	close(releaseSecond)

	var second string
	for scanner.Scan() {
		if line := scanner.Text(); line != "" {
			second = line
			break
		}
	}
	if second != "data: second" {
		t.Fatalf("second event = %q, want %q", second, "data: second")
	}
}
