package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
)

const cookieName = "pab_session"

const loginFormHTML = `<!doctype html>
<html lang="ja">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>ログイン</title></head>
<body>
<form method="post" action="/login">
  <label for="token">トークン</label>
  <input id="token" type="password" name="token" aria-label="トークン" required autofocus>
  <button type="submit">ログイン</button>
</form>
</body>
</html>
`

// Guard checks the shared token and the session cookie.
type Guard struct {
	token     []byte // never logged, never returned
	cookieVal string // HMAC-SHA256(token, "pab-web-session"), hex
}

// NewGuard returns a Guard. It fails when token is shorter than 16 bytes.
func NewGuard(token string) (*Guard, error) {
	if len(token) < 16 {
		return nil, errors.New("auth token must be at least 16 bytes")
	}
	tokBytes := []byte(token)
	mac := hmac.New(sha256.New, tokBytes)
	mac.Write([]byte("pab-web-session"))
	return &Guard{
		token:     tokBytes,
		cookieVal: hex.EncodeToString(mac.Sum(nil)),
	}, nil
}

// publicPaths are reachable without a session cookie.
// /sw.js and /manifest.webmanifest must stay open: browsers (especially iOS PWAs)
// often fetch the Service Worker script without credentials, and an auth redirect
// returns HTML that breaks registration — Push subscribe then never persists.
var publicPaths = map[string]struct{}{
	"/healthz":              {},
	"/login":                {},
	"/sw.js":                {},
	"/manifest.webmanifest": {},
}

// Middleware rejects requests without a valid cookie.
// API paths (/api/...) get 401; other paths get 303 to /login.
// Public paths (login, healthz, PWA assets) pass through.
func (g *Guard) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := publicPaths[r.URL.Path]; ok {
			next.ServeHTTP(w, r)
			return
		}
		if g.validSession(r) {
			next.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	})
}

// LoginHandler serves GET /login (form) and POST /login (checks token).
func (g *Guard) LoginHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(loginFormHTML))
		case http.MethodPost:
			if err := r.ParseForm(); err != nil {
				http.Error(w, "invalid form", http.StatusBadRequest)
				return
			}
			if !tokenMatches(r.FormValue("token"), g.token) {
				http.Error(w, "認証に失敗しました", http.StatusUnauthorized)
				return
			}
			http.SetCookie(w, &http.Cookie{
				Name:     cookieName,
				Value:    g.cookieVal,
				Path:     "/",
				HttpOnly: true,
				SameSite: http.SameSiteStrictMode,
				MaxAge:   604800,
			})
			http.Redirect(w, r, "/", http.StatusSeeOther)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})
}

func (g *Guard) validSession(r *http.Request) bool {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(c.Value), []byte(g.cookieVal)) == 1
}

// tokenMatches compares two tokens by SHA-256 digest with subtle.ConstantTimeCompare.
func tokenMatches(given string, want []byte) bool {
	gh := sha256.Sum256([]byte(given))
	wh := sha256.Sum256(want)
	return subtle.ConstantTimeCompare(gh[:], wh[:]) == 1
}
