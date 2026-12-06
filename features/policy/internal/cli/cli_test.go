package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHelp(t *testing.T) {
	var out bytes.Buffer
	code := Main([]string{"help"}, &out, &bytes.Buffer{})
	if code != 0 {
		t.Fatalf("code=%d", code)
	}
	for _, want := range []string{"Purpose", "When to use", "Exit codes", "Read next"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in help", want)
		}
	}
}

func TestLookupUpsertRoundTrip(t *testing.T) {
	root := t.TempDir()
	var out, errBuf bytes.Buffer
	code := Main([]string{"lookup", "--category", "vapid_env", "--root", root}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("lookup empty: code=%d err=%s", code, errBuf.String())
	}
	var empty map[string]any
	if err := json.Unmarshal(out.Bytes(), &empty); err != nil {
		t.Fatal(err)
	}
	if empty["found"] != false {
		t.Fatalf("found=%v", empty["found"])
	}

	out.Reset()
	errBuf.Reset()
	code = Main([]string{
		"upsert", "--category", "vapid_env", "--path-glob", "tmp/vapid.env",
		"--action", "ask", "--reason", "r", "--root", root,
	}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("upsert: code=%d err=%s", code, errBuf.String())
	}

	out.Reset()
	code = Main([]string{"lookup", "--category", "vapid_env", "--root", root}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("lookup: %d %s", code, errBuf.String())
	}
	var hit map[string]any
	if err := json.Unmarshal(out.Bytes(), &hit); err != nil {
		t.Fatal(err)
	}
	if hit["found"] != true {
		t.Fatalf("expected found")
	}
}

func TestUpsertInvalidAction(t *testing.T) {
	root := t.TempDir()
	var errBuf bytes.Buffer
	code := Main([]string{
		"upsert", "--category", "x", "--action", "nope", "--root", root,
	}, &bytes.Buffer{}, &errBuf)
	if code == 0 {
		t.Fatal("expected failure")
	}
}

func TestStatusDistillPackRoundTrip(t *testing.T) {
	root := t.TempDir()
	chunkDir := filepath.Join(root, "corpus", "policies")
	if err := os.MkdirAll(chunkDir, 0o755); err != nil {
		t.Fatal(err)
	}
	seed := `[{"uuid":"471b9eb6-52d6-4cac-8a2d-414e73b65f4d","category":"vapid_env","path_glob":"tmp/vapid.env","action":"ask","reason":"seed","updated_at":"2026-12-06T00:00:00Z"}]`
	if err := os.WriteFile(filepath.Join(chunkDir, "chunk-0000.json"), []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	code := Main([]string{
		"upsert", "--category", "vapid_env", "--path-glob", "tmp/vapid.env",
		"--action", "auto_copy", "--reason", "r", "--root", root,
	}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("upsert: %d %s", code, errBuf.String())
	}
	out.Reset()
	errBuf.Reset()
	code = Main([]string{"status", "--root", root}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("status: %d %s", code, errBuf.String())
	}
	var st map[string]any
	if err := json.Unmarshal(out.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st["dirty"] != true {
		t.Fatalf("want dirty: %s", out.String())
	}
	for _, cmd := range []string{"distill", "pack"} {
		out.Reset()
		errBuf.Reset()
		code = Main([]string{cmd, "--root", root}, &out, &errBuf)
		if code != 0 {
			t.Fatalf("%s: %d %s", cmd, code, errBuf.String())
		}
	}
	out.Reset()
	code = Main([]string{"status", "--root", root}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("status2: %d %s", code, errBuf.String())
	}
	if err := json.Unmarshal(out.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st["dirty"] != false {
		t.Fatalf("want clean: %s", out.String())
	}
}

func TestNoSideEffectOnWorktree(t *testing.T) {
	root := t.TempDir()
	wt := t.TempDir()
	target := filepath.Join(wt, "tmp", "vapid.env")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("export X=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(target)
	Main([]string{
		"upsert", "--category", "vapid_env", "--path-glob", "tmp/vapid.env",
		"--action", "ask", "--reason", "r", "--root", root,
	}, &bytes.Buffer{}, &bytes.Buffer{})
	Main([]string{"lookup", "--category", "vapid_env", "--root", root}, &bytes.Buffer{}, &bytes.Buffer{})
	after, _ := os.ReadFile(target)
	if !bytes.Equal(before, after) {
		t.Fatal("worktree file changed")
	}
}
