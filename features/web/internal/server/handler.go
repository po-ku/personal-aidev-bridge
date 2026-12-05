package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/po-ku/personal-aidev-bridge/shared/libs/go/notify"
)

// NewHandler serves the SPA from static and forwards /api/ to agentd.
// static must contain index.html at its root when the frontend is built.
// notifier receives turn completion/failure events observed on message SSE streams.
func NewHandler(agentd *url.URL, static fs.FS, notifier notify.Notifier) http.Handler {
	if notifier == nil {
		notifier = notify.NopNotifier{}
	}
	proxy := newProxy(agentd, notifier)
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
func newProxy(agentd *url.URL, notifier notify.Notifier) *httputil.ReverseProxy {
	p := httputil.NewSingleHostReverseProxy(agentd)
	p.FlushInterval = -1
	p.ModifyResponse = func(resp *http.Response) error {
		if resp.Request == nil {
			return nil
		}
		path := resp.Request.URL.Path
		method := resp.Request.Method
		isMessages := method == http.MethodPost &&
			strings.HasPrefix(path, "/api/v1/sessions/") &&
			strings.HasSuffix(path, "/messages")
		isEvents := method == http.MethodGet &&
			strings.HasPrefix(path, "/api/v1/sessions/") &&
			strings.HasSuffix(path, "/events")
		if !isMessages && !isEvents {
			return nil
		}

		body := resp.Body
		if isMessages {
			sessionID := strings.TrimSuffix(strings.TrimPrefix(path, "/api/v1/sessions/"), "/messages")
			if sessionID == "" || strings.Contains(sessionID, "/") {
				return nil
			}
			workDir := resp.Request.URL.Query().Get("work_dir")
			body = &sseNotifyReader{
				ReadCloser: body,
				notifier:   notifier,
				sessionID:  sessionID,
				workDir:    workDir,
			}
		}
		resp.Body = wrapSSEKeepAlive(body, sseKeepAliveInterval)
		return nil
	}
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

type sseNotifyReader struct {
	io.ReadCloser
	notifier  notify.Notifier
	sessionID string
	workDir   string
	buf       []byte
	fired     bool
}

func (r *sseNotifyReader) Read(p []byte) (int, error) {
	n, err := r.ReadCloser.Read(p)
	if n > 0 && !r.fired {
		r.buf = append(r.buf, p[:n]...)
		r.scan()
	}
	return n, err
}

func (r *sseNotifyReader) scan() {
	for {
		idx := bytes.Index(r.buf, []byte("\n\n"))
		if idx < 0 {
			return
		}
		frame := string(r.buf[:idx])
		r.buf = r.buf[idx+2:]

		var dataLines []string
		for _, line := range strings.Split(frame, "\n") {
			if strings.HasPrefix(line, "data:") {
				dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
			}
		}
		if len(dataLines) == 0 {
			continue
		}
		payload := strings.Join(dataLines, "\n")
		var ev struct {
			Type    string `json:"type"`
			Content string `json:"content"`
		}
		if json.Unmarshal([]byte(payload), &ev) != nil {
			continue
		}
		var kind notify.EventKind
		switch ev.Type {
		case "result":
			kind = notify.EventTurnCompleted
		case "error":
			kind = notify.EventTurnFailed
		default:
			continue
		}
		r.fired = true
		summary := ev.Content
		if summary == "" {
			if kind == notify.EventTurnCompleted {
				summary = "completed"
			} else {
				summary = "error"
			}
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_ = r.notifier.Notify(ctx, notify.Event{
				Kind:       kind,
				SessionID:  r.sessionID,
				WorkDir:    r.workDir,
				Summary:    summary,
				OccurredAt: time.Now().UTC(),
			})
		}()
		return
	}
}
