package web

import (
	"bufio"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
	"gopkg.in/yaml.v3"
)

func TestWebPushPWAAssetsAndGracefulDisabled(t *testing.T) {
	fakeAgentd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer fakeAgentd.Close()

	var logs syncBuf
	// Clear host VAPID env so this process cannot inherit an enabled Push config.
	webURL, stop := startWebWith(t, fakeAgentd.URL, webOpts{
		logBuf: &logs,
		extraEnv: []string{
			"PAB_VAPID_PUBLIC_KEY=",
			"PAB_VAPID_PRIVATE_KEY=",
		},
	})
	defer stop()

	// PWA assets must be public (no session). Auth redirects break SW registration on devices.
	for _, path := range []string{"/manifest.webmanifest", "/sw.js"} {
		resp, err := http.Get(webURL + path)
		if err != nil {
			t.Fatalf("GET %s (no cookie): %v", path, err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s (no cookie) status=%d body=%s", path, resp.StatusCode, string(body))
		}
		if len(body) == 0 {
			t.Fatalf("GET %s returned empty body", path)
		}
		if path == "/sw.js" {
			text := string(body)
			for _, needle := range []string{"work_dir", "notificationclick", "openWindow"} {
				if !strings.Contains(text, needle) {
					t.Fatalf("sw.js missing %q", needle)
				}
			}
		}
	}

	client := loggedInClient(t, webURL)

	resp, err := client.Get(webURL + "/api/web/push/vapid-public-key")
	if err != nil {
		t.Fatalf("GET vapid-public-key: %v", err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("vapid-public-key status=%d body=%s", resp.StatusCode, string(raw))
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("parse vapid config: %v", err)
	}
	if cfg["enabled"] != false {
		t.Fatalf("enabled = %v, want false", cfg["enabled"])
	}

	tail := logs.Tail(8192)
	if strings.Contains(tail, "panic") {
		t.Fatalf("web log contains panic:\n%s", tail)
	}
	if !strings.Contains(tail, "web push disabled") {
		t.Fatalf("expected disabled push log, got:\n%s", tail)
	}
}

func TestWebPushSubscriptionPersistenceAndTrigger(t *testing.T) {
	vapidPriv, vapidPub, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatalf("GenerateVAPIDKeys: %v", err)
	}

	var pushHits atomic.Int32
	var pushStatus atomic.Int32
	pushStatus.Store(http.StatusCreated)
	pushSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pushHits.Add(1)
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(int(pushStatus.Load()))
	}))
	defer pushSrv.Close()

	agentdURL, _, stopAgentd := startAgentd(t, fakeStreamAgentScript)
	defer stopAgentd()

	subsPath := filepath.Join(t.TempDir(), "push_subscriptions.yaml")
	opts := webOpts{
		extraYAML: "push_subscriptions_path: " + mustYAMLString(t, subsPath) + "\n",
		extraEnv: []string{
			"PAB_VAPID_PUBLIC_KEY=" + vapidPub,
			"PAB_VAPID_PRIVATE_KEY=" + vapidPriv,
		},
	}

	webURL, stopWeb := startWebWith(t, agentdURL, opts)
	client := loggedInClient(t, webURL)

	p256dh, auth := mustSubscriptionKeys(t)
	subBody, _ := json.Marshal(map[string]any{
		"endpoint": pushSrv.URL + "/push",
		"keys":     map[string]string{"p256dh": p256dh, "auth": auth},
	})
	resp, err := client.Post(webURL+"/api/web/push/subscriptions", "application/json", strings.NewReader(string(subBody)))
	if err != nil {
		t.Fatalf("POST subscriptions: %v", err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST subscriptions status=%d body=%s", resp.StatusCode, string(raw))
	}

	stopWeb()

	// Restart and confirm persistence, then trigger a turn-complete push.
	webURL, stopWeb = startWebWith(t, agentdURL, opts)
	defer stopWeb()
	client = loggedInClient(t, webURL)

	if got := countSubscriptions(t, subsPath); got != 1 {
		t.Fatalf("subscriptions after restart = %d, want 1", got)
	}

	vapidResp, err := client.Get(webURL + "/api/web/push/vapid-public-key")
	if err != nil {
		t.Fatalf("GET vapid-public-key: %v", err)
	}
	vapidRaw, _ := io.ReadAll(vapidResp.Body)
	vapidResp.Body.Close()
	var vapidCfg struct {
		Enabled   bool   `json:"enabled"`
		PublicKey string `json:"public_key"`
	}
	if err := json.Unmarshal(vapidRaw, &vapidCfg); err != nil || !vapidCfg.Enabled || vapidCfg.PublicKey != vapidPub {
		t.Fatalf("vapid cfg = %+v raw=%s err=%v", vapidCfg, string(vapidRaw), err)
	}

	ws := t.TempDir()
	createBody := `{"agent":"cursor","work_dir":` + mustJSON(t, ws) + `,"sandbox_mode":"read-only"}`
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

	drainMessageStream(t, client, webURL, created.SessionID, ws)
	waitFor(t, 5*time.Second, func() bool { return pushHits.Load() >= 1 })
	if pushHits.Load() < 1 {
		t.Fatalf("expected push service hit after turn complete, hits=%d", pushHits.Load())
	}

	pushStatus.Store(http.StatusGone)
	before := pushHits.Load()
	drainMessageStream(t, client, webURL, created.SessionID, ws)
	waitFor(t, 5*time.Second, func() bool { return pushHits.Load() > before && countSubscriptions(t, subsPath) == 0 })
	if countSubscriptions(t, subsPath) != 0 {
		t.Fatalf("expected subscription removed after 410, still have %d", countSubscriptions(t, subsPath))
	}
}

func drainMessageStream(t *testing.T, client *http.Client, webURL, sessionID, workDir string) {
	t.Helper()
	msgReq, _ := http.NewRequest(
		http.MethodPost,
		webURL+"/api/v1/sessions/"+sessionID+"/messages?work_dir="+mustQueryEscape(workDir),
		strings.NewReader(`{"content":[{"type":"text","text":"ping"}]}`),
	)
	msgReq.Header.Set("Content-Type", "application/json")
	msgReq.Header.Set("Accept", "text/event-stream")
	msgResp, err := client.Do(msgReq)
	if err != nil {
		t.Fatalf("POST /messages: %v", err)
	}
	defer msgResp.Body.Close()
	if msgResp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(msgResp.Body)
		t.Fatalf("POST /messages status=%d body=%s", msgResp.StatusCode, string(b))
	}
	scanner := bufio.NewScanner(msgResp.Body)
	for scanner.Scan() {
		// drain until EOF so sseNotifyReader observes the result frame
	}
}

func mustSubscriptionKeys(t *testing.T) (p256dh, auth string) {
	t.Helper()
	curve := elliptic.P256()
	_, x, y, err := elliptic.GenerateKey(curve, rand.Reader)
	if err != nil {
		t.Fatalf("generate subscription key: %v", err)
	}
	pub := elliptic.Marshal(curve, x, y)
	authBytes := make([]byte, 16)
	if _, err := rand.Read(authBytes); err != nil {
		t.Fatalf("generate auth: %v", err)
	}
	return base64.RawURLEncoding.EncodeToString(pub), base64.RawURLEncoding.EncodeToString(authBytes)
}

func countSubscriptions(t *testing.T, path string) int {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return 0
		}
		t.Fatalf("read %s: %v", path, err)
	}
	var fd struct {
		Subscriptions []any `yaml:"subscriptions"`
	}
	if err := yaml.Unmarshal(data, &fd); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return len(fd.Subscriptions)
}

func mustYAMLString(t *testing.T, s string) string {
	t.Helper()
	b, err := yaml.Marshal(s)
	if err != nil {
		t.Fatalf("yaml marshal: %v", err)
	}
	return strings.TrimSpace(string(b))
}

func mustQueryEscape(s string) string {
	return url.QueryEscape(s)
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}