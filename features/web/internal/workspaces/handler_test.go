package workspaces

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestHandler_CRUDAndErrors(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "workspaces.yaml"))
	h := NewHandler(store)

	// Empty list
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/web/workspaces", nil))
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("GET empty: status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Add valid
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/web/workspaces", strings.NewReader(`{"name":"proj-a","path":"/tmp/ws-a"}`)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST valid: status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Add relative -> 400
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/web/workspaces", strings.NewReader(`{"name":"bad","path":"ws-a"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST relative: status=%d, want 400", rec.Code)
	}

	// Add duplicate -> 409
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/web/workspaces", strings.NewReader(`{"name":"proj-a","path":"/tmp/ws-b"}`)))
	if rec.Code != http.StatusConflict {
		t.Fatalf("POST duplicate: status=%d, want 409", rec.Code)
	}

	// List has 1 item
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/web/workspaces", nil))
	var got []Workspace
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got) != 1 || got[0].Name != "proj-a" {
		t.Fatalf("GET list: err=%v got=%+v", err, got)
	}

	// Delete -> 204
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/web/workspaces/proj-a", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE: status=%d, want 204", rec.Code)
	}

	// Delete again -> 404
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/web/workspaces/proj-a", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("DELETE missing: status=%d, want 404", rec.Code)
	}
}
