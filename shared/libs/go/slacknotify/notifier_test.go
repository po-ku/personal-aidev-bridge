package slacknotify

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/po-ku/personal-aidev-bridge/shared/libs/go/notify"
)

type capturedPost struct {
	Body map[string]any
}

func mockSlack(t *testing.T) (apiURL string, posts *[]capturedPost, closeFn func()) {
	t.Helper()
	var mu sync.Mutex
	var list []capturedPost
	var n int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		mu.Lock()
		list = append(list, capturedPost{Body: body})
		n++
		ts := fmt.Sprintf("%d.000", n)
		mu.Unlock()
		_, _ = fmt.Fprintf(w, `{"ok":true,"ts":%q}`, ts)
	}))
	return srv.URL, &list, srv.Close
}

func newTestNotifier(t *testing.T, apiURL, token, channel, storePath string) *Notifier {
	t.Helper()
	return &Notifier{
		Client:  &Client{Token: token, APIURL: apiURL, HTTPClient: http.DefaultClient},
		Store:   NewStore(storePath),
		Channel: channel,
	}
}

func TestNotifier_AbsoluteDeepLinkOnParentAndReply(t *testing.T) {
	apiURL, posts, closeFn := mockSlack(t)
	defer closeFn()
	path := filepath.Join(t.TempDir(), "threads.yaml")
	n := newTestNotifier(t, apiURL, "tok", "C1", path)
	n.BaseURL = "https://pf-poc-dev.tail46268b.ts.net/"

	ev := notify.Event{
		Kind:       notify.EventTurnCompleted,
		SessionID:  "S1",
		WorkDir:    "/ws-a",
		Summary:    "done",
		OccurredAt: time.Now().UTC(),
	}
	if err := n.Notify(context.Background(), ev); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if len(*posts) != 2 {
		t.Fatalf("posts = %d, want 2", len(*posts))
	}
	wantPrefix := "https://pf-poc-dev.tail46268b.ts.net/?"
	parentText, _ := (*posts)[0].Body["text"].(string)
	replyText, _ := (*posts)[1].Body["text"].(string)
	for _, label := range []struct {
		name string
		text string
	}{
		{"parent", parentText},
		{"reply", replyText},
	} {
		if !strings.Contains(label.text, wantPrefix) {
			t.Fatalf("%s missing absolute origin %q: %q", label.name, wantPrefix, label.text)
		}
		if !strings.Contains(label.text, "work_dir=%2Fws-a") || !strings.Contains(label.text, "session=S1") {
			t.Fatalf("%s missing deeplink query: %q", label.name, label.text)
		}
		if strings.Contains(label.text, "\n/?") {
			t.Fatalf("%s still has relative deeplink: %q", label.name, label.text)
		}
	}
}

func TestNotifier_MentionPrefixOnParentAndReply(t *testing.T) {
	apiURL, posts, closeFn := mockSlack(t)
	defer closeFn()
	path := filepath.Join(t.TempDir(), "threads.yaml")
	n := newTestNotifier(t, apiURL, "tok", "C1", path)
	n.MentionUserIDs = []string{"U111", "U222"}

	ev := notify.Event{
		Kind:       notify.EventTurnCompleted,
		SessionID:  "S1",
		WorkDir:    "/ws-a",
		Summary:    "done",
		OccurredAt: time.Now().UTC(),
	}
	if err := n.Notify(context.Background(), ev); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if len(*posts) != 2 {
		t.Fatalf("posts = %d, want 2", len(*posts))
	}
	wantPrefix := "<@U111> <@U222>\n"
	parentText, _ := (*posts)[0].Body["text"].(string)
	replyText, _ := (*posts)[1].Body["text"].(string)
	for _, label := range []struct {
		name string
		text string
	}{
		{"parent", parentText},
		{"reply", replyText},
	} {
		if !strings.HasPrefix(label.text, wantPrefix) {
			t.Fatalf("%s missing mention prefix %q: %q", label.name, wantPrefix, label.text)
		}
	}
	if !strings.Contains(parentText, "Session S1") || !strings.Contains(parentText, "/ws-a") {
		t.Fatalf("parent body missing session fields: %q", parentText)
	}
	if !strings.Contains(replyText, "Turn completed") {
		t.Fatalf("reply body missing title: %q", replyText)
	}
}

func TestNotifier_NoMentionWhenEmpty(t *testing.T) {
	apiURL, posts, closeFn := mockSlack(t)
	defer closeFn()
	path := filepath.Join(t.TempDir(), "threads.yaml")
	n := newTestNotifier(t, apiURL, "tok", "C1", path)

	ev := notify.Event{
		Kind:       notify.EventTurnCompleted,
		SessionID:  "S1",
		WorkDir:    "/ws-a",
		Summary:    "done",
		OccurredAt: time.Now().UTC(),
	}
	if err := n.Notify(context.Background(), ev); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if len(*posts) != 2 {
		t.Fatalf("posts = %d, want 2", len(*posts))
	}
	parentText, _ := (*posts)[0].Body["text"].(string)
	replyText, _ := (*posts)[1].Body["text"].(string)
	for _, label := range []struct {
		name string
		text string
	}{
		{"parent", parentText},
		{"reply", replyText},
	} {
		if strings.Contains(label.text, "<@") {
			t.Fatalf("%s unexpectedly contains mention: %q", label.name, label.text)
		}
	}
}

func TestNotifier_FirstTurnCreatesThreadThenReply(t *testing.T) {
	apiURL, posts, closeFn := mockSlack(t)
	defer closeFn()
	path := filepath.Join(t.TempDir(), "threads.yaml")
	n := newTestNotifier(t, apiURL, "tok", "C1", path)

	ev := notify.Event{
		Kind:       notify.EventTurnCompleted,
		SessionID:  "S1",
		WorkDir:    "/ws-a",
		Summary:    "done",
		OccurredAt: time.Now().UTC(),
	}
	if err := n.Notify(context.Background(), ev); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if len(*posts) != 2 {
		t.Fatalf("posts = %d, want 2", len(*posts))
	}
	parent, reply := (*posts)[0].Body, (*posts)[1].Body
	if _, ok := parent["thread_ts"]; ok {
		t.Fatalf("parent has thread_ts: %#v", parent)
	}
	parentText, _ := parent["text"].(string)
	for _, needle := range []string{"S1", "/ws-a", "work_dir=", "session="} {
		if !strings.Contains(parentText, needle) {
			t.Fatalf("parent text missing %q: %q", needle, parentText)
		}
	}
	if reply["thread_ts"] != "1.000" {
		t.Fatalf("reply thread_ts = %#v", reply["thread_ts"])
	}
	replyText, _ := reply["text"].(string)
	if !strings.Contains(replyText, "Turn completed") {
		t.Fatalf("reply text = %q", replyText)
	}
	for _, needle := range []string{"work_dir=", "session="} {
		if !strings.Contains(replyText, needle) {
			t.Fatalf("reply text missing deeplink %q: %q", needle, replyText)
		}
	}
	rec, ok, err := n.Store.Get("/ws-a", "S1")
	if err != nil || !ok || rec.ThreadTS != "1.000" {
		t.Fatalf("store: %+v ok=%v err=%v", rec, ok, err)
	}
}

func TestNotifier_SecondTurnReusesThread(t *testing.T) {
	apiURL, posts, closeFn := mockSlack(t)
	defer closeFn()
	path := filepath.Join(t.TempDir(), "threads.yaml")
	n := newTestNotifier(t, apiURL, "tok", "C1", path)
	ev := notify.Event{Kind: notify.EventTurnCompleted, SessionID: "S1", WorkDir: "/ws"}
	_ = n.Notify(context.Background(), ev)
	*posts = (*posts)[:0]
	if err := n.Notify(context.Background(), ev); err != nil {
		t.Fatalf("second Notify: %v", err)
	}
	if len(*posts) != 1 {
		t.Fatalf("posts = %d, want 1", len(*posts))
	}
	if (*posts)[0].Body["thread_ts"] != "1.000" {
		t.Fatalf("expected reuse of 1.000, got %#v", (*posts)[0].Body)
	}
}

func TestNotifier_ReloadContinuesThread(t *testing.T) {
	apiURL, posts, closeFn := mockSlack(t)
	defer closeFn()
	path := filepath.Join(t.TempDir(), "threads.yaml")
	n1 := newTestNotifier(t, apiURL, "tok", "C1", path)
	ev := notify.Event{Kind: notify.EventTurnCompleted, SessionID: "S1", WorkDir: "/ws"}
	_ = n1.Notify(context.Background(), ev)
	*posts = (*posts)[:0]

	n2 := newTestNotifier(t, apiURL, "tok", "C1", path)
	if err := n2.Notify(context.Background(), ev); err != nil {
		t.Fatalf("reload Notify: %v", err)
	}
	if len(*posts) != 1 {
		t.Fatalf("posts = %d, want 1", len(*posts))
	}
	if _, ok := (*posts)[0].Body["thread_ts"]; !ok {
		t.Fatal("expected reply with thread_ts")
	}
}

func TestNotifier_TurnFailedVisible(t *testing.T) {
	apiURL, posts, closeFn := mockSlack(t)
	defer closeFn()
	n := newTestNotifier(t, apiURL, "tok", "C1", filepath.Join(t.TempDir(), "t.yaml"))
	ev := notify.Event{Kind: notify.EventTurnFailed, SessionID: "S1", WorkDir: "/ws", Summary: "boom"}
	if err := n.Notify(context.Background(), ev); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	replyText, _ := (*posts)[1].Body["text"].(string)
	if !strings.Contains(replyText, "Turn failed") {
		t.Fatalf("reply = %q", replyText)
	}
}

func TestNotifier_ErrorOmitsToken(t *testing.T) {
	const token = "super-secret-token"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":false,"error":"invalid_auth"}`))
	}))
	defer srv.Close()
	n := newTestNotifier(t, srv.URL, token, "C1", filepath.Join(t.TempDir(), "t.yaml"))
	err := n.Notify(context.Background(), notify.Event{Kind: notify.EventTurnCompleted, SessionID: "S1", WorkDir: "/ws"})
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), token) {
		t.Fatalf("leaked token: %v", err)
	}
}

func TestNotifier_EmptySessionID(t *testing.T) {
	apiURL, posts, closeFn := mockSlack(t)
	defer closeFn()
	n := newTestNotifier(t, apiURL, "tok", "C1", filepath.Join(t.TempDir(), "t.yaml"))
	err := n.Notify(context.Background(), notify.Event{Kind: notify.EventTurnCompleted, SessionID: "", WorkDir: "/ws"})
	if err == nil {
		t.Fatal("expected error")
	}
	if len(*posts) != 0 {
		t.Fatalf("must not post when session empty, got %d", len(*posts))
	}
}

func TestNotifier_ChannelChangeCreatesNewThread(t *testing.T) {
	apiURL, posts, closeFn := mockSlack(t)
	defer closeFn()
	path := filepath.Join(t.TempDir(), "threads.yaml")
	n1 := newTestNotifier(t, apiURL, "tok", "C-OLD", path)
	ev := notify.Event{Kind: notify.EventTurnCompleted, SessionID: "S1", WorkDir: "/ws"}
	if err := n1.Notify(context.Background(), ev); err != nil {
		t.Fatalf("first Notify: %v", err)
	}
	if len(*posts) != 2 {
		t.Fatalf("posts after first = %d, want 2", len(*posts))
	}
	*posts = (*posts)[:0]

	n2 := newTestNotifier(t, apiURL, "tok", "C-NEW", path)
	if err := n2.Notify(context.Background(), ev); err != nil {
		t.Fatalf("Notify after channel change: %v", err)
	}
	if len(*posts) != 2 {
		t.Fatalf("posts after channel change = %d, want 2 (new parent+reply)", len(*posts))
	}
	parent, reply := (*posts)[0].Body, (*posts)[1].Body
	if parent["channel"] != "C-NEW" {
		t.Fatalf("parent channel = %#v, want C-NEW", parent["channel"])
	}
	if _, ok := parent["thread_ts"]; ok {
		t.Fatalf("new parent must not have thread_ts: %#v", parent)
	}
	if reply["channel"] != "C-NEW" || reply["thread_ts"] != "3.000" {
		t.Fatalf("reply = %#v", reply)
	}
	rec, ok, err := n2.Store.Get("/ws", "S1")
	if err != nil || !ok || rec.Channel != "C-NEW" || rec.ThreadTS != "3.000" {
		t.Fatalf("store after change: %+v ok=%v err=%v", rec, ok, err)
	}
}
