package push

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestHandler_VAPIDDisabled(t *testing.T) {
	h := NewHandler(NewStore(filepath.Join(t.TempDir(), "s.yaml")), "", false)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/web/push/vapid-public-key", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"enabled":false`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandler_SubscriptionCRUD(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "s.yaml"))
	h := NewHandler(store, "public-key", true)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/web/push/vapid-public-key", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"enabled":true`) {
		t.Fatalf("vapid status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/web/push/subscriptions", strings.NewReader(`{}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid POST status=%d", rec.Code)
	}

	body := `{"endpoint":"https://push.example/1","keys":{"p256dh":"p","auth":"a"}}`
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/web/push/subscriptions", strings.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/web/push/subscriptions", strings.NewReader(`{"endpoint":"https://push.example/1"}`)))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE status=%d", rec.Code)
	}

	list, _ := store.List()
	if len(list) != 0 {
		t.Fatalf("expected empty store, got %+v", list)
	}
}

func TestHandler_JSONRoundTrip(t *testing.T) {
	var keys Keys
	if err := json.Unmarshal([]byte(`{"p256dh":"x","auth":"y"}`), &keys); err != nil {
		t.Fatal(err)
	}
	if keys.P256dh != "x" || keys.Auth != "y" {
		t.Fatalf("keys = %+v", keys)
	}
}
