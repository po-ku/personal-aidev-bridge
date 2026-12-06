package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestAppendDoesNotTouchWorktree(t *testing.T) {
	root := t.TempDir()
	wt := t.TempDir()
	target := filepath.Join(wt, "tmp", "vapid.env")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("export X=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	code := Main([]string{
		"append", "--branch", "feat-x", "--path", "tmp/vapid.env",
		"--category", "vapid_env", "--decision", "skip", "--root", root,
	}, &bytes.Buffer{}, &bytes.Buffer{})
	if code != 0 {
		t.Fatalf("append code=%d", code)
	}
	after, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("worktree file changed")
	}
}
