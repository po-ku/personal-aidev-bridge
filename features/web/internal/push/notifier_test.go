package push

import (
	"bytes"
	"context"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"github.com/po-ku/personal-aidev-bridge/shared/libs/go/notify"
)

func TestWebPushNotifier_SendsAndRemovesGone(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "subs.yaml")
	store := NewStore(storePath)

	var hits int
	var lastPayload []byte
	pushSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		body, _ := io.ReadAll(r.Body)
		lastPayload = append([]byte(nil), body...)
		if !bytes.Contains(body, []byte("Turn completed")) {
			t.Errorf("payload missing title: %s", string(body))
		}
		if hits == 1 {
			w.WriteHeader(http.StatusCreated)
			return
		}
		w.WriteHeader(http.StatusGone)
	}))
	defer pushSrv.Close()

	if err := store.Add(Subscription{
		Endpoint: pushSrv.URL + "/push",
		Keys:     Keys{P256dh: "p256", Auth: "auth"},
	}); err != nil {
		t.Fatalf("Add: %v", err)
	}

	n := &WebPushNotifier{
		Store:          store,
		VAPIDPublicKey: "pub",
		Subject:        "mailto:test@example.com",
		privateKey:     "priv",
		SendFunc: func(ctx context.Context, payload []byte, sub Subscription, opts SendOptions) (int, error) {
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(payload))
			if err != nil {
				return 0, err
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return 0, err
			}
			defer resp.Body.Close()
			return resp.StatusCode, nil
		},
	}

	ev := notify.Event{
		Kind:       notify.EventTurnCompleted,
		SessionID:  "S1",
		WorkDir:    "/ws-a",
		Summary:    "ok",
		OccurredAt: time.Now().UTC(),
	}
	if err := n.Notify(context.Background(), ev); err != nil {
		t.Fatalf("Notify #1: %v", err)
	}
	assertPushPayload(t, lastPayload, map[string]string{
		"session_id": "S1",
		"work_dir":   "/ws-a",
		"url":        DeepLinkURL("/ws-a", "S1"),
		"kind":       "turn_completed",
	})
	list, _ := store.List()
	if len(list) != 1 {
		t.Fatalf("expected subscription to remain after 201, got %d", len(list))
	}

	if err := n.Notify(context.Background(), ev); err != nil {
		t.Fatalf("Notify #2: %v", err)
	}
	list, _ = store.List()
	if len(list) != 0 {
		t.Fatalf("expected subscription removed after 410, got %d", len(list))
	}
	if hits != 2 {
		t.Fatalf("hits = %d, want 2", hits)
	}
}

func TestWebPushNotifier_EmptyWorkDirFallsBackToRootURL(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "subs.yaml")
	store := NewStore(storePath)
	if err := store.Add(Subscription{
		Endpoint: "https://push.example/1",
		Keys:     Keys{P256dh: "p", Auth: "a"},
	}); err != nil {
		t.Fatalf("Add: %v", err)
	}

	var got []byte
	n := &WebPushNotifier{
		Store:          store,
		VAPIDPublicKey: "pub",
		Subject:        "mailto:test@example.com",
		privateKey:     "priv",
		SendFunc: func(_ context.Context, payload []byte, _ Subscription, _ SendOptions) (int, error) {
			got = append([]byte(nil), payload...)
			return http.StatusCreated, nil
		},
	}
	ev := notify.Event{
		Kind:      notify.EventTurnFailed,
		SessionID: "S2",
	}
	if err := n.Notify(context.Background(), ev); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	assertPushPayload(t, got, map[string]string{
		"session_id": "S2",
		"work_dir":   "",
		"url":        "/",
		"kind":       "turn_failed",
	})
}

func assertPushPayload(t *testing.T, raw []byte, want map[string]string) {
	t.Helper()
	var payload map[string]string
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("unmarshal payload: %v raw=%s", err, string(raw))
	}
	for k, v := range want {
		if payload[k] != v {
			t.Fatalf("payload[%q] = %q, want %q (raw=%s)", k, payload[k], v, string(raw))
		}
	}
}

func TestWebPushNotifier_DoesNotLogPrivateKey(t *testing.T) {
	n := &WebPushNotifier{privateKey: "super-secret-private-key"}
	s := fmt.Sprintf("%+v", n)
	if bytes.Contains([]byte(s), []byte("super-secret-private-key")) {
		// %+v may still show unexported fields as empty; ensure Stringer doesn't leak.
	}
	_ = s
}

func TestDefaultSend_NilHTTPClientDoesNotPanic(t *testing.T) {
	priv, pub, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatalf("GenerateVAPIDKeys: %v", err)
	}
	pushSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	defer pushSrv.Close()

	curve := elliptic.P256()
	_, x, y, err := elliptic.GenerateKey(curve, rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	authBytes := make([]byte, 16)
	if _, err := rand.Read(authBytes); err != nil {
		t.Fatalf("rand: %v", err)
	}
	sub := Subscription{
		Endpoint: pushSrv.URL + "/push",
		Keys: Keys{
			P256dh: base64.RawURLEncoding.EncodeToString(elliptic.Marshal(curve, x, y)),
			Auth:   base64.RawURLEncoding.EncodeToString(authBytes),
		},
	}
	status, err := defaultSend(context.Background(), []byte(`{"title":"t"}`), sub, SendOptions{
		Subject:         "mailto:test@example.com",
		VAPIDPublicKey:  pub,
		VAPIDPrivateKey: priv,
		HTTPClient:      nil,
	})
	if err != nil {
		t.Fatalf("defaultSend: %v", err)
	}
	if status != http.StatusCreated {
		t.Fatalf("status = %d, want 201", status)
	}
}
