package web

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

type mdFixture struct {
	root    string
	outside string
	webURL  string
}

func writeMD(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// startMarkdownWeb creates a workspace tree, registers it, and starts bin/web.
func startMarkdownWeb(t *testing.T) mdFixture {
	t.Helper()
	base := t.TempDir()
	root := filepath.Join(base, "root")
	outside := filepath.Join(base, "outside")

	writeMD(t, filepath.Join(root, "README.md"), "# readme\n")
	writeMD(t, filepath.Join(root, "docs", "sample.md"), "# Sample\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n```mermaid\nflowchart LR; A-->B\n```\n")
	writeMD(t, filepath.Join(root, "docs", "old.md"), "# old\n")
	writeMD(t, filepath.Join(root, "notes.txt"), "plain\n")
	writeMD(t, filepath.Join(root, ".git", "hidden.md"), "git hidden\n")
	writeMD(t, filepath.Join(root, "node_modules", "p", "README.md"), "nm\n")
	writeMD(t, filepath.Join(root, "big.md"), strings.Repeat("a", 2<<20+1))
	writeMD(t, filepath.Join(outside, "secret.md"), "TOP-SECRET-CONTENT\n")
	writeMD(t, filepath.Join(outside, "sub", "s.md"), "TOP-SECRET-SUB\n")
	if err := os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(root, "link-out.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "sub"), filepath.Join(root, "linkdir")); err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	for rel, age := range map[string]time.Duration{
		"README.md":      -2 * time.Hour,
		"docs/sample.md": -1 * time.Hour,
		"docs/old.md":    -48 * time.Hour,
	} {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.Chtimes(p, now.Add(age), now.Add(age)); err != nil {
			t.Fatal(err)
		}
	}

	wsFile := filepath.Join(t.TempDir(), "workspaces.yaml")
	wsYAML := fmt.Sprintf("workspaces:\n  - name: ws\n    path: %q\n", root)
	if err := os.WriteFile(wsFile, []byte(wsYAML), 0o600); err != nil {
		t.Fatal(err)
	}

	fakeAgentd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`[]`))
	}))
	t.Cleanup(fakeAgentd.Close)

	webURL, _ := startWebWithWorkspacesFile(t, fakeAgentd.URL, wsFile)
	return mdFixture{root: root, outside: outside, webURL: webURL}
}

func (f mdFixture) fileURL(workDir, path string) string {
	q := url.Values{"work_dir": {workDir}}
	if path != "" {
		q.Set("path", path)
	}
	return f.webURL + "/api/web/markdown?" + q.Encode()
}

func (f mdFixture) listURL(workDir string) string {
	return f.webURL + "/api/web/markdown/files?" + url.Values{"work_dir": {workDir}}.Encode()
}

func TestWebMarkdownGetAndList(t *testing.T) {
	fx := startMarkdownWeb(t)
	client := loggedInClient(t, fx.webURL)

	resp, err := client.Get(fx.listURL(fx.root))
	if err != nil {
		t.Fatalf("GET files: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("files status = %d", resp.StatusCode)
	}
	var list struct {
		Files []struct {
			Path    string `json:"path"`
			Size    int64  `json:"size"`
			ModTime string `json:"mod_time"`
		} `json:"files"`
		Truncated bool `json:"truncated"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, f := range list.Files {
		paths = append(paths, f.Path)
	}
	// big.md is listed (the list does not enforce the size limit); everything
	// else excluded by the rules must be absent.
	idx := map[string]int{}
	for i, p := range paths {
		idx[p] = i
	}
	for _, want := range []string{"README.md", "docs/sample.md", "docs/old.md", "big.md"} {
		if _, ok := idx[want]; !ok {
			t.Fatalf("missing %q in %v", want, paths)
		}
	}
	for _, bad := range []string{".git/hidden.md", "node_modules/p/README.md", "notes.txt", "link-out.md", "linkdir/s.md"} {
		if _, ok := idx[bad]; ok {
			t.Fatalf("unexpected %q in %v", bad, paths)
		}
	}
	if !(idx["docs/sample.md"] < idx["README.md"] && idx["README.md"] < idx["docs/old.md"]) {
		t.Fatalf("want newest-first order sample < README < old, got %v", paths)
	}
	if list.Truncated {
		t.Fatal("truncated = true")
	}

	resp2, err := client.Get(fx.fileURL(fx.root, "docs/sample.md"))
	if err != nil {
		t.Fatalf("GET file: %v", err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("file status = %d", resp2.StatusCode)
	}
	var doc struct {
		Path    string `json:"path"`
		Content string `json:"content"`
		Size    int64  `json:"size"`
	}
	if err := json.NewDecoder(resp2.Body).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	disk, err := os.ReadFile(filepath.Join(fx.root, "docs", "sample.md"))
	if err != nil {
		t.Fatal(err)
	}
	if doc.Path != "docs/sample.md" || doc.Content != string(disk) || doc.Size != int64(len(disk)) {
		t.Fatalf("doc = %+v, want content %q", doc, string(disk))
	}
}

func TestWebMarkdownRejects(t *testing.T) {
	fx := startMarkdownWeb(t)
	client := loggedInClient(t, fx.webURL)

	// Unauthenticated requests get 401 and no body content.
	for _, u := range []string{fx.listURL(fx.root), fx.fileURL(fx.root, "README.md")} {
		resp, err := http.Get(u)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("unauth %s status = %d, want 401", u, resp.StatusCode)
		}
		if strings.Contains(string(body), "readme") {
			t.Fatalf("unauth body leaks content: %q", body)
		}
	}

	tests := []struct {
		name string
		url  string
		want int
	}{
		{"traversal", fx.fileURL(fx.root, "../outside/secret.md"), http.StatusBadRequest},
		{"absolute", fx.fileURL(fx.root, filepath.Join(fx.outside, "secret.md")), http.StatusBadRequest},
		{"git", fx.fileURL(fx.root, ".git/hidden.md"), http.StatusBadRequest},
		{"node_modules", fx.fileURL(fx.root, "node_modules/p/README.md"), http.StatusBadRequest},
		{"not_md", fx.fileURL(fx.root, "notes.txt"), http.StatusBadRequest},
		{"symlink_file_out", fx.fileURL(fx.root, "link-out.md"), http.StatusForbidden},
		{"symlink_dir_out", fx.fileURL(fx.root, "linkdir/s.md"), http.StatusForbidden},
		{"not_found", fx.fileURL(fx.root, "nope.md"), http.StatusNotFound},
		{"too_large", fx.fileURL(fx.root, "big.md"), http.StatusRequestEntityTooLarge},
		{"missing_path", fx.fileURL(fx.root, ""), http.StatusBadRequest},
		{"unregistered_file", fx.fileURL(fx.outside, "secret.md"), http.StatusForbidden},
		{"unregistered_list", fx.listURL(fx.outside), http.StatusForbidden},
		{"relative_work_dir", fx.fileURL("relative", "README.md"), http.StatusBadRequest},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := client.Get(tc.url)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != tc.want {
				t.Fatalf("status = %d, want %d (body=%q)", resp.StatusCode, tc.want, body)
			}
			if strings.Contains(string(body), "TOP-SECRET") {
				t.Fatalf("body leaks outside content: %q", body)
			}
		})
	}

	post, err := client.Post(fx.fileURL(fx.root, "README.md"), "text/plain", strings.NewReader(""))
	if err != nil {
		t.Fatal(err)
	}
	post.Body.Close()
	if post.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST status = %d, want 405", post.StatusCode)
	}
}

// TestWebMarkdownBundleSplit verifies REQ-M8: mermaid is shipped inside the build
// (no CDN) but only as lazily loaded chunks, never in the entry bundle.
func TestWebMarkdownBundleSplit(t *testing.T) {
	distDir := filepath.Join("..", "..", "..", "features", "web", "web", "dist")
	indexHTML, err := os.ReadFile(filepath.Join(distDir, "index.html"))
	if err != nil {
		t.Fatalf("frontend not built: run scripts/process/build.sh first (%v)", err)
	}
	html := string(indexHTML)

	// No external (CDN) scripts or stylesheets.
	for _, m := range regexp.MustCompile(`(?:src|href)="(https?:)?//[^"]+"`).FindAllString(html, -1) {
		t.Fatalf("index.html references an external resource: %s", m)
	}

	entryRe := regexp.MustCompile(`<script[^>]+type="module"[^>]+src="/(assets/[^"]+\.js)"`)
	m := entryRe.FindStringSubmatch(html)
	if m == nil {
		t.Fatalf("entry module script not found in index.html:\n%s", html)
	}
	entryRel := m[1]
	entry, err := os.ReadFile(filepath.Join(distDir, filepath.FromSlash(entryRel)))
	if err != nil {
		t.Fatal(err)
	}

	// "mermaidAPI" is a property of mermaid's core module (checked against the real
	// build output); it does not occur in this app's own code.
	const marker = "mermaidAPI"
	if strings.Contains(string(entry), marker) {
		t.Fatalf("entry bundle %s contains mermaid core (%q); it must be lazy-loaded", entryRel, marker)
	}

	chunks, err := filepath.Glob(filepath.Join(distDir, "assets", "*.js"))
	if err != nil {
		t.Fatal(err)
	}
	found := ""
	for _, c := range chunks {
		if filepath.ToSlash(c) == filepath.ToSlash(filepath.Join(distDir, filepath.FromSlash(entryRel))) {
			continue
		}
		b, err := os.ReadFile(c)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), marker) {
			found = filepath.Base(c)
			break
		}
	}
	if found == "" {
		t.Fatalf("mermaid core (%q) not found in any separate chunk of %d JS files", marker, len(chunks))
	}
}
