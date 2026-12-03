package server

import (
	"io/fs"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"strings"
)

// NewHandler serves the SPA from static and forwards /api/ to agentd.
// static must contain index.html at its root when the frontend is built.
func NewHandler(agentd *url.URL, static fs.FS) http.Handler {
	proxy := newProxy(agentd)
	fileServer := http.FileServerFS(static)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			proxy.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		serveSPA(static, fileServer, w, r)
	})
}

// newProxy returns a reverse proxy to agentd with FlushInterval -1 (immediate SSE flush).
func newProxy(agentd *url.URL) *httputil.ReverseProxy {
	p := httputil.NewSingleHostReverseProxy(agentd)
	p.FlushInterval = -1
	return p
}

// serveSPA serves an existing file, or index.html for any other GET path (client-side routes).
func serveSPA(static fs.FS, fileServer http.Handler, w http.ResponseWriter, r *http.Request) {
	indexData, err := fs.ReadFile(static, "index.html")
	if err != nil {
		http.Error(w, "frontend is not built: run scripts/process/build.sh", http.StatusServiceUnavailable)
		return
	}

	cleaned := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if cleaned != "" && cleaned != "." {
		if info, statErr := fs.Stat(static, cleaned); statErr == nil && !info.IsDir() {
			fileServer.ServeHTTP(w, r)
			return
		}
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(indexData)
}
