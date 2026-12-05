package auth

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

const validToken = "0123456789abcdef" // 16 bytes

func TestNewGuard_RejectsShortToken(t *testing.T) {
	if _, err := NewGuard("short-15-bytes!"); err == nil {
		t.Fatal("expected error for 15-byte token, got nil")
	}
}

func TestMiddleware_APIWithoutCookieIs401(t *testing.T) {
	g, err := NewGuard(validToken)
	if err != nil {
		t.Fatalf("NewGuard: %v", err)
	}
	nextCalled := false
	h := g.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusOK)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/sessions", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	if nextCalled {
		t.Fatal("next handler should not be called without cookie")
	}
}

func TestMiddleware_PageWithoutCookieRedirectsToLogin(t *testing.T) {
	g, err := NewGuard(validToken)
	if err != nil {
		t.Fatalf("NewGuard: %v", err)
	}
	h := g.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "/login" {
		t.Fatalf("Location = %q, want /login", loc)
	}
}

func TestLogin_WrongTokenRejected(t *testing.T) {
	g, err := NewGuard(validToken)
	if err != nil {
		t.Fatalf("NewGuard: %v", err)
	}
	form := url.Values{"token": {"wrong-token-value"}}.Encode()
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	g.LoginHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Fatal("Set-Cookie should not be sent on wrong token")
	}
}

func TestLogin_CorrectTokenSetsHardenedCookie(t *testing.T) {
	g, err := NewGuard(validToken)
	if err != nil {
		t.Fatalf("NewGuard: %v", err)
	}
	form := url.Values{"token": {validToken}}.Encode()
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	g.LoginHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303", rec.Code)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected 1 cookie, got %d", len(cookies))
	}
	c := cookies[0]
	if c.Name != cookieName || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("unexpected cookie attributes: %+v", c)
	}
}

func TestMiddleware_ValidCookieReachesNext(t *testing.T) {
	g, err := NewGuard(validToken)
	if err != nil {
		t.Fatalf("NewGuard: %v", err)
	}
	form := url.Values{"token": {validToken}}.Encode()
	loginReq := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form))
	loginReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	loginRec := httptest.NewRecorder()
	g.LoginHandler().ServeHTTP(loginRec, loginReq)
	cookie := loginRec.Result().Cookies()[0]

	nextCalled := false
	h := g.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/sessions", nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !nextCalled {
		t.Fatalf("status=%d nextCalled=%v, want 200 and true", rec.Code, nextCalled)
	}
}

func TestMiddleware_ForgedCookieIs401(t *testing.T) {
	g, err := NewGuard(validToken)
	if err != nil {
		t.Fatalf("NewGuard: %v", err)
	}
	h := g.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/sessions", nil)
	req.AddCookie(&http.Cookie{Name: cookieName, Value: "forged"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestMiddleware_HealthzAndLoginAreOpen(t *testing.T) {
	g, err := NewGuard(validToken)
	if err != nil {
		t.Fatalf("NewGuard: %v", err)
	}
	h := g.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	for _, path := range []string{"/healthz", "/login", "/sw.js", "/manifest.webmanifest"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", path, rec.Code)
		}
	}
}
