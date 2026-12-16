package markdown

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newHandler(registered ...string) http.Handler {
	return NewHandler(func(workDir string) (bool, error) {
		for _, r := range registered {
			if filepath.Clean(r) == filepath.Clean(workDir) {
				return true, nil
			}
		}
		return false, nil
	})
}

func do(h http.Handler, method, path string, q url.Values) *httptest.ResponseRecorder {
	target := path
	if q != nil {
		target += "?" + q.Encode()
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestHandler_GetOK(t *testing.T) {
	root, _ := newRoot(t)
	writeFile(t, filepath.Join(root, "docs", "日本語.md"), "# こんにちは\n")
	h := newHandler(root)

	rec := do(h, http.MethodGet, "/api/web/markdown", url.Values{"work_dir": {root}, "path": {"docs/a.md"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("Content-Type = %q", ct)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q", got)
	}
	var resp FileResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Path != "docs/a.md" || resp.Content != "# docs a\n" || resp.Size != int64(len("# docs a\n")) {
		t.Fatalf("resp = %+v", resp)
	}
	if _, err := time.Parse(time.RFC3339, resp.ModTime); err != nil {
		t.Fatalf("mod_time %q: %v", resp.ModTime, err)
	}

	rec = do(h, http.MethodGet, "/api/web/markdown", url.Values{"work_dir": {root}, "path": {"docs/日本語.md"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("utf8 status = %d", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.Content != "# こんにちは\n" {
		t.Fatalf("utf8 resp = %+v err=%v", resp, err)
	}
}

func TestHandler_ListOK(t *testing.T) {
	root, _ := newRoot(t)
	h := newHandler(root)

	rec := do(h, http.MethodGet, "/api/web/markdown/files", url.Values{"work_dir": {root}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}
	var res ListResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, p := range listPaths(res) {
		got[p] = true
	}
	for _, want := range []string{"a.md", "docs/a.md", "docs/UPPER.MD"} {
		if !got[want] {
			t.Fatalf("missing %q in %v", want, got)
		}
	}
	for _, bad := range []string{".git/x.md", "node_modules/p/README.md", "docs/notes.txt"} {
		if got[bad] {
			t.Fatalf("unexpected %q in %v", bad, got)
		}
	}
	if res.Truncated {
		t.Fatal("Truncated = true")
	}
}

func TestHandler_Errors(t *testing.T) {
	root, outside := newRoot(t)
	writeFile(t, filepath.Join(root, "big.md"), strings.Repeat("a", int(MaxFileBytes)+1))
	h := newHandler(root)

	tests := []struct {
		name   string
		method string
		path   string
		q      url.Values
		want   int
	}{
		{"missing_work_dir", http.MethodGet, "/api/web/markdown", url.Values{"path": {"a.md"}}, http.StatusBadRequest},
		{"relative_work_dir", http.MethodGet, "/api/web/markdown", url.Values{"work_dir": {"rel"}, "path": {"a.md"}}, http.StatusBadRequest},
		{"unregistered", http.MethodGet, "/api/web/markdown", url.Values{"work_dir": {outside}, "path": {"secret.md"}}, http.StatusForbidden},
		{"unregistered_list", http.MethodGet, "/api/web/markdown/files", url.Values{"work_dir": {outside}}, http.StatusForbidden},
		{"missing_path", http.MethodGet, "/api/web/markdown", url.Values{"work_dir": {root}}, http.StatusBadRequest},
		{"traversal", http.MethodGet, "/api/web/markdown", url.Values{"work_dir": {root}, "path": {"../x.md"}}, http.StatusBadRequest},
		{"absolute", http.MethodGet, "/api/web/markdown", url.Values{"work_dir": {root}, "path": {"/etc/passwd"}}, http.StatusBadRequest},
		{"git", http.MethodGet, "/api/web/markdown", url.Values{"work_dir": {root}, "path": {".git/x.md"}}, http.StatusBadRequest},
		{"not_md", http.MethodGet, "/api/web/markdown", url.Values{"work_dir": {root}, "path": {"docs/notes.txt"}}, http.StatusBadRequest},
		{"outside", http.MethodGet, "/api/web/markdown", url.Values{"work_dir": {root}, "path": {"link-out.md"}}, http.StatusForbidden},
		{"not_found", http.MethodGet, "/api/web/markdown", url.Values{"work_dir": {root}, "path": {"nope.md"}}, http.StatusNotFound},
		{"too_large", http.MethodGet, "/api/web/markdown", url.Values{"work_dir": {root}, "path": {"big.md"}}, http.StatusRequestEntityTooLarge},
		{"post_file", http.MethodPost, "/api/web/markdown", url.Values{"work_dir": {root}, "path": {"a.md"}}, http.StatusMethodNotAllowed},
		{"post_list", http.MethodPost, "/api/web/markdown/files", url.Values{"work_dir": {root}}, http.StatusMethodNotAllowed},
		{"unknown_path", http.MethodGet, "/api/web/markdown/other", url.Values{"work_dir": {root}}, http.StatusNotFound},
		{"trailing_slash", http.MethodGet, "/api/web/markdown/", url.Values{"work_dir": {root}, "path": {"a.md"}}, http.StatusNotFound},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(h, tc.method, tc.path, tc.q)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (body=%q)", rec.Code, tc.want, rec.Body.String())
			}
			body := rec.Body.String()
			if strings.Contains(body, root) || strings.Contains(body, outside) {
				t.Fatalf("body leaks an absolute path: %q", body)
			}
			if strings.Contains(body, "secret") {
				t.Fatalf("body leaks outside content: %q", body)
			}
			if tc.method == http.MethodPost && rec.Header().Get("Allow") != http.MethodGet {
				t.Fatalf("Allow = %q, want GET", rec.Header().Get("Allow"))
			}
		})
	}
}

func TestHandler_RegistryError(t *testing.T) {
	h := NewHandler(func(string) (bool, error) { return false, errors.New("boom") })
	rec := do(h, http.MethodGet, "/api/web/markdown/files", url.Values{"work_dir": {t.TempDir()}})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "boom") {
		t.Fatalf("internal error text leaked: %q", rec.Body.String())
	}
}

var errEndless = errors.New("endless reader hit its hard stop")

// endlessReader yields 'a' forever and fails once it has produced limit bytes,
// so an unbounded io.ReadAll ends with an error instead of exhausting memory.
type endlessReader struct {
	read  int64
	limit int64
}

func (r *endlessReader) Read(p []byte) (int, error) {
	if r.read >= r.limit {
		return 0, errEndless
	}
	n := int64(len(p))
	if remaining := r.limit - r.read; n > remaining {
		n = remaining
	}
	for i := int64(0); i < n; i++ {
		p[i] = 'a'
	}
	r.read += n
	return int(n), nil
}

func (r *endlessReader) Close() error { return nil }

// A file that grows after Resolve must be read only up to MaxFileBytes+1 bytes.
func TestHandler_BoundedRead(t *testing.T) {
	root, _ := newRoot(t)
	er := &endlessReader{limit: MaxFileBytes * 4}
	h := newHandlerWith(func(string) (bool, error) { return true, nil },
		func(string) (io.ReadCloser, error) { return er, nil })

	rec := do(h, http.MethodGet, "/api/web/markdown", url.Values{"work_dir": {root}, "path": {"a.md"}})

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413, body=%q", rec.Code, rec.Body.String())
	}
	if er.read > MaxFileBytes+1 {
		t.Fatalf("read %d bytes, want at most %d", er.read, MaxFileBytes+1)
	}
	body := rec.Body.String()
	if strings.Contains(body, root) || strings.Contains(body, "aaaa") {
		t.Fatalf("response leaks path or content: %q", body[:min(len(body), 80)])
	}
}

func TestHandler_OpenError(t *testing.T) {
	root, _ := newRoot(t)
	tests := []struct {
		name string
		err  error
		want int
	}{
		{"not_exist", os.ErrNotExist, http.StatusNotFound},
		{"other", errors.New("boom"), http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHandlerWith(func(string) (bool, error) { return true, nil },
				func(string) (io.ReadCloser, error) { return nil, tt.err })
			rec := do(h, http.MethodGet, "/api/web/markdown", url.Values{"work_dir": {root}, "path": {"a.md"}})
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d, body=%q", rec.Code, tt.want, rec.Body.String())
			}
		})
	}
}
