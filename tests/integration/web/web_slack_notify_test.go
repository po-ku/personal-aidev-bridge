package web

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

type slackPostRecord struct {
	Body map[string]any
}

func TestWebSlackNotify_DisabledWithoutToken(t *testing.T) {
	var mu sync.Mutex
	var hits int
	slackSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits++
		mu.Unlock()
		_, _ = w.Write([]byte(`{"ok":true,"ts":"1.0"}`))
	}))
	defer slackSrv.Close()

	agentdURL, _, stopAgentd := startAgentd(t, fakeStreamAgentScript)
	defer stopAgentd()

	threadsPath := filepath.Join(t.TempDir(), "slack_threads.yaml")
	var logs syncBuf
	webURL, stopWeb := startWebWith(t, agentdURL, webOpts{
		logBuf: &logs,
		extraYAML: "slack_channel_id: \"C1\"\n" +
			"slack_threads_path: " + mustYAMLString(t, threadsPath) + "\n" +
			"slack_api_url: " + mustYAMLString(t, slackSrv.URL) + "\n",
		extraEnv: []string{
			"PAB_SLACK_BOT_TOKEN=",
			"PAB_VAPID_PUBLIC_KEY=",
			"PAB_VAPID_PRIVATE_KEY=",
		},
	})
	defer stopWeb()

	if !strings.Contains(logs.Tail(8192), "slack notify disabled") {
		t.Fatalf("expected disabled log, got:\n%s", logs.Tail(8192))
	}

	client := loggedInClient(t, webURL)
	ws := t.TempDir()
	sessionID := createChatSession(t, client, webURL, ws)
	drainMessageStream(t, client, webURL, sessionID, ws)
	time.Sleep(300 * time.Millisecond)

	mu.Lock()
	got := hits
	mu.Unlock()
	if got != 0 {
		t.Fatalf("slack hits = %d, want 0", got)
	}
}

func TestWebSlackNotify_MentionsOnParentAndReply(t *testing.T) {
	var mu sync.Mutex
	var posts []slackPostRecord
	var n int
	slackSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		mu.Lock()
		posts = append(posts, slackPostRecord{Body: body})
		n++
		ts := fmt.Sprintf("%d.000", n)
		mu.Unlock()
		_, _ = fmt.Fprintf(w, `{"ok":true,"ts":%q}`, ts)
	}))
	defer slackSrv.Close()

	agentdURL, _, stopAgentd := startAgentd(t, fakeStreamAgentScript)
	defer stopAgentd()

	threadsPath := filepath.Join(t.TempDir(), "slack_threads.yaml")
	webURL, stopWeb := startWebWith(t, agentdURL, webOpts{
		extraYAML: "slack_channel_id: \"C0123\"\n" +
			"slack_threads_path: " + mustYAMLString(t, threadsPath) + "\n" +
			"slack_api_url: " + mustYAMLString(t, slackSrv.URL) + "\n" +
			"slack_mention_user_ids: [\"U111AAA\", \"U222BBB\"]\n",
		extraEnv: []string{
			"PAB_SLACK_BOT_TOKEN=test-token",
			"PAB_VAPID_PUBLIC_KEY=",
			"PAB_VAPID_PRIVATE_KEY=",
		},
	})
	defer stopWeb()

	client := loggedInClient(t, webURL)
	ws := t.TempDir()
	sessionID := createChatSession(t, client, webURL, ws)
	drainMessageStream(t, client, webURL, sessionID, ws)
	waitFor(t, 5*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(posts) >= 2
	})

	mu.Lock()
	defer mu.Unlock()
	if len(posts) < 2 {
		t.Fatalf("posts = %d, want >= 2", len(posts))
	}
	wantPrefix := "<@U111AAA> <@U222BBB>\n"
	parentText, _ := posts[0].Body["text"].(string)
	replyText, _ := posts[1].Body["text"].(string)
	if !strings.HasPrefix(parentText, wantPrefix) {
		t.Fatalf("parent missing mention prefix: %q", parentText)
	}
	if !strings.HasPrefix(replyText, wantPrefix) {
		t.Fatalf("reply missing mention prefix: %q", replyText)
	}
}

func TestWebSlackNotify_MentionsDoNotEnableWithoutToken(t *testing.T) {
	var mu sync.Mutex
	var hits int
	slackSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits++
		mu.Unlock()
		_, _ = w.Write([]byte(`{"ok":true,"ts":"1.0"}`))
	}))
	defer slackSrv.Close()

	agentdURL, _, stopAgentd := startAgentd(t, fakeStreamAgentScript)
	defer stopAgentd()

	threadsPath := filepath.Join(t.TempDir(), "slack_threads.yaml")
	var logs syncBuf
	webURL, stopWeb := startWebWith(t, agentdURL, webOpts{
		logBuf: &logs,
		extraYAML: "slack_channel_id: \"C1\"\n" +
			"slack_threads_path: " + mustYAMLString(t, threadsPath) + "\n" +
			"slack_api_url: " + mustYAMLString(t, slackSrv.URL) + "\n" +
			"slack_mention_user_ids: [\"U111AAA\"]\n",
		extraEnv: []string{
			"PAB_SLACK_BOT_TOKEN=",
			"PAB_VAPID_PUBLIC_KEY=",
			"PAB_VAPID_PRIVATE_KEY=",
		},
	})
	defer stopWeb()

	if !strings.Contains(logs.Tail(8192), "slack notify disabled") {
		t.Fatalf("expected disabled log, got:\n%s", logs.Tail(8192))
	}

	client := loggedInClient(t, webURL)
	ws := t.TempDir()
	sessionID := createChatSession(t, client, webURL, ws)
	drainMessageStream(t, client, webURL, sessionID, ws)
	time.Sleep(300 * time.Millisecond)

	mu.Lock()
	got := hits
	mu.Unlock()
	if got != 0 {
		t.Fatalf("slack hits = %d, want 0", got)
	}
}

func TestWebSlackNotify_SessionThreadAndReuse(t *testing.T) {
	var mu sync.Mutex
	var posts []slackPostRecord
	var n int
	slackSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		mu.Lock()
		posts = append(posts, slackPostRecord{Body: body})
		n++
		ts := fmt.Sprintf("%d.000", n)
		mu.Unlock()
		_, _ = fmt.Fprintf(w, `{"ok":true,"ts":%q}`, ts)
	}))
	defer slackSrv.Close()

	agentdURL, _, stopAgentd := startAgentd(t, fakeStreamAgentScript)
	defer stopAgentd()

	threadsPath := filepath.Join(t.TempDir(), "slack_threads.yaml")
	opts := webOpts{
		extraYAML: "slack_channel_id: \"C0123\"\n" +
			"slack_threads_path: " + mustYAMLString(t, threadsPath) + "\n" +
			"slack_api_url: " + mustYAMLString(t, slackSrv.URL) + "\n",
		extraEnv: []string{
			"PAB_SLACK_BOT_TOKEN=test-token",
			"PAB_VAPID_PUBLIC_KEY=",
			"PAB_VAPID_PRIVATE_KEY=",
		},
	}

	var logs syncBuf
	opts.logBuf = &logs
	webURL, stopWeb := startWebWith(t, agentdURL, opts)
	if !strings.Contains(logs.Tail(8192), "slack notify enabled") {
		t.Fatalf("expected enabled log, got:\n%s", logs.Tail(8192))
	}
	if strings.Contains(logs.Tail(8192), "test-token") {
		t.Fatalf("token leaked in logs:\n%s", logs.Tail(8192))
	}

	client := loggedInClient(t, webURL)
	ws := t.TempDir()
	sessionID := createChatSession(t, client, webURL, ws)
	drainMessageStream(t, client, webURL, sessionID, ws)
	waitFor(t, 5*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(posts) >= 2
	})

	mu.Lock()
	first := append([]slackPostRecord(nil), posts...)
	mu.Unlock()
	if len(first) != 2 {
		t.Fatalf("first turn posts = %d, want 2 (%#v)", len(first), first)
	}
	if _, ok := first[0].Body["thread_ts"]; ok {
		t.Fatalf("parent must not have thread_ts: %#v", first[0].Body)
	}
	if first[1].Body["thread_ts"] != "1.000" {
		t.Fatalf("reply thread_ts = %#v", first[1].Body["thread_ts"])
	}
	if countSlackThreads(t, threadsPath) != 1 {
		t.Fatalf("threads file count = %d", countSlackThreads(t, threadsPath))
	}

	drainMessageStream(t, client, webURL, sessionID, ws)
	waitFor(t, 5*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(posts) >= 3
	})
	mu.Lock()
	if len(posts) != 3 {
		mu.Unlock()
		t.Fatalf("after second turn posts = %d, want 3", len(posts))
	}
	third := posts[2]
	mu.Unlock()
	if third.Body["thread_ts"] != "1.000" {
		t.Fatalf("second turn should reuse thread, got %#v", third.Body)
	}

	stopWeb()

	mu.Lock()
	beforeRestart := len(posts)
	mu.Unlock()
	webURL, stopWeb = startWebWith(t, agentdURL, opts)
	defer stopWeb()
	client = loggedInClient(t, webURL)
	drainMessageStream(t, client, webURL, sessionID, ws)
	waitFor(t, 5*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(posts) > beforeRestart
	})
	mu.Lock()
	defer mu.Unlock()
	if len(posts) != beforeRestart+1 {
		t.Fatalf("after restart posts = %d, want %d", len(posts), beforeRestart+1)
	}
	last := posts[len(posts)-1]
	if _, ok := last.Body["thread_ts"]; !ok {
		t.Fatalf("restart turn must be a reply: %#v", last.Body)
	}
}

func createChatSession(t *testing.T, client *http.Client, webURL, workDir string) string {
	t.Helper()
	createBody := `{"agent":"cursor","work_dir":` + mustJSON(t, workDir) + `,"sandbox_mode":"read-only"}`
	createResp, err := client.Post(webURL+"/api/v1/sessions", "application/json", strings.NewReader(createBody))
	if err != nil {
		t.Fatalf("POST /api/v1/sessions: %v", err)
	}
	createRaw, _ := io.ReadAll(createResp.Body)
	createResp.Body.Close()
	if createResp.StatusCode != http.StatusCreated && createResp.StatusCode != http.StatusOK {
		t.Fatalf("create session status=%d body=%s", createResp.StatusCode, string(createRaw))
	}
	var created struct {
		SessionID string `json:"session_id"`
	}
	if err := json.Unmarshal(createRaw, &created); err != nil || created.SessionID == "" {
		t.Fatalf("parse created session: %v (raw=%s)", err, string(createRaw))
	}
	return created.SessionID
}

func countSlackThreads(t *testing.T, path string) int {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return 0
		}
		t.Fatalf("read %s: %v", path, err)
	}
	var fd struct {
		Threads []any `yaml:"threads"`
	}
	if err := yaml.Unmarshal(data, &fd); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return len(fd.Threads)
}
