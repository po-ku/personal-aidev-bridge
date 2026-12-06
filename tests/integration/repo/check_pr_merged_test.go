package repo

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestCheckPRMerged(t *testing.T) {
	root := repoRoot(t)
	script := filepath.Join(root, "scripts/utils/check_pr_merged.sh")
	if _, err := os.Stat(script); err != nil {
		t.Fatalf("missing script: %v", err)
	}

	t.Run("merged", func(t *testing.T) {
		gh := fakeGH(t, "MERGED")
		cmd := exec.Command(script, "feat-x")
		cmd.Env = append(os.Environ(), "GH_BIN="+gh)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("exit err=%v out=%s", err, out)
		}
		var resp map[string]any
		if err := json.Unmarshal(out, &resp); err != nil {
			t.Fatalf("json: %v\n%s", err, out)
		}
		if resp["ok"] != true || resp["state"] != "MERGED" {
			t.Fatalf("resp=%v", resp)
		}
	})

	t.Run("open", func(t *testing.T) {
		gh := fakeGH(t, "OPEN")
		cmd := exec.Command(script, "feat-x")
		cmd.Env = append(os.Environ(), "GH_BIN="+gh)
		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("expected non-zero, out=%s", out)
		}
		ee, ok := err.(*exec.ExitError)
		if !ok || ee.ExitCode() != 1 {
			t.Fatalf("want exit 1, got %v out=%s", err, out)
		}
		var resp map[string]any
		if err := json.Unmarshal(out, &resp); err != nil {
			t.Fatalf("json: %v\n%s", err, out)
		}
		if resp["ok"] != false {
			t.Fatalf("resp=%v", resp)
		}
	})

	t.Run("usage", func(t *testing.T) {
		cmd := exec.Command(script)
		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("expected usage failure, out=%s", out)
		}
		ee, ok := err.(*exec.ExitError)
		if !ok || ee.ExitCode() != 2 {
			t.Fatalf("want exit 2, got %v out=%s", err, out)
		}
	})
}

func fakeGH(t *testing.T, state string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "gh")
	body := "#!/usr/bin/env bash\necho '" + state + "'\n"
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}
