package front

import (
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
)

// Proxy returns a reverse proxy to target (e.g. "http://127.0.0.1:3100").
// FlushInterval is -1 so server-sent events are flushed as they arrive.
func Proxy(target string) http.Handler {
	u, err := url.Parse(target)
	if err != nil {
		log.Fatalf("invalid proxy target %q: %v", target, err)
	}
	p := httputil.NewSingleHostReverseProxy(u)
	p.FlushInterval = -1
	return p
}
