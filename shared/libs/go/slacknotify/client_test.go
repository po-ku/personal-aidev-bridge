package slacknotify

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestClient_PostMessage_ParentAndReply(t *testing.T) {
	const token = "xoxb-test-token"
	var gotAuth string
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("unmarshal body: %v", err)
		}
		bodies = append(bodies, body)
		_, _ = w.Write([]byte(`{"ok":true,"ts":"111.222"}`))
	}))
	defer srv.Close()

	c := &Client{Token: token, APIURL: srv.URL, HTTPClient: srv.Client()}
	ts, err := c.PostMessage(context.Background(), "C1", "hello parent", "")
	if err != nil {
		t.Fatalf("parent: %v", err)
	}
	if ts != "111.222" {
		t.Fatalf("ts = %q", ts)
	}
	if gotAuth != "Bearer "+token {
		t.Fatalf("Authorization = %q", gotAuth)
	}
	if bodies[0]["channel"] != "C1" || bodies[0]["text"] != "hello parent" {
		t.Fatalf("parent body = %#v", bodies[0])
	}
	if _, ok := bodies[0]["thread_ts"]; ok {
		t.Fatalf("parent must not include thread_ts: %#v", bodies[0])
	}

	_, err = c.PostMessage(context.Background(), "C1", "reply", "111.222")
	if err != nil {
		t.Fatalf("reply: %v", err)
	}
	if bodies[1]["thread_ts"] != "111.222" {
		t.Fatalf("reply body = %#v", bodies[1])
	}
}

func TestClient_PostMessage_ErrorsOmitToken(t *testing.T) {
	const token = "super-secret-token"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":false,"error":"channel_not_found"}`))
	}))
	defer srv.Close()

	c := &Client{Token: token, APIURL: srv.URL, HTTPClient: srv.Client()}
	_, err := c.PostMessage(context.Background(), "C1", "x", "")
	if err == nil {
		t.Fatal("expected error")
	}
	msg := err.Error()
	if strings.Contains(msg, token) {
		t.Fatalf("error leaked token: %q", msg)
	}
	if !strings.Contains(msg, "channel_not_found") {
		t.Fatalf("want slack error in message: %q", msg)
	}

	srv5 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("boom"))
	}))
	defer srv5.Close()
	c.APIURL = srv5.URL
	_, err = c.PostMessage(context.Background(), "C1", "x", "")
	if err == nil {
		t.Fatal("expected 5xx error")
	}
	if strings.Contains(err.Error(), token) {
		t.Fatalf("5xx error leaked token: %q", err)
	}
	_ = fmt.Sprintf("%v", err) // ensure fmt path also safe
}

func TestClient_DefaultAPIURL(t *testing.T) {
	c := &Client{}
	if got := c.postURL(); got != defaultPostMessageURL {
		t.Fatalf("postURL = %q, want %q", got, defaultPostMessageURL)
	}
}

func TestClient_MonotonicTSInTests(t *testing.T) {
	var n atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ts := fmt.Sprintf("%d.000", n.Add(1))
		_, _ = fmt.Fprintf(w, `{"ok":true,"ts":%q}`, ts)
	}))
	defer srv.Close()
	c := &Client{Token: "t", APIURL: srv.URL, HTTPClient: srv.Client()}
	ts1, _ := c.PostMessage(context.Background(), "C", "a", "")
	ts2, _ := c.PostMessage(context.Background(), "C", "b", ts1)
	if ts1 == ts2 {
		t.Fatalf("expected distinct ts, both %q", ts1)
	}
}
