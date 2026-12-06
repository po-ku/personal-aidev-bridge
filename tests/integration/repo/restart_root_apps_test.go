package repo

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRestartRootApps(t *testing.T) {
	repo := repoRoot(t)
	script := filepath.Join(repo, "scripts/utils/restart_root_apps.sh")
	if _, err := os.Stat(script); err != nil {
		t.Fatalf("missing script: %v", err)
	}

	t.Run("dry_run", func(t *testing.T) {
		root := t.TempDir()
		cmd := exec.Command(script, "--dry-run")
		cmd.Env = append(os.Environ(), "ROOT="+root)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("dry-run: %v\n%s", err, out)
		}
		s := string(out)
		if !strings.Contains(s, "agentd") || !strings.Contains(s, "web") {
			t.Fatalf("dry-run output missing planned apps: %s", s)
		}
	})

	t.Run("starts_with_stubs", func(t *testing.T) {
		root := makeRestartRoot(t, false)
		cmd := exec.Command(script)
		cmd.Env = append(os.Environ(), "ROOT="+root)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("restart: %v\n%s", err, out)
		}
		assertAlivePID(t, filepath.Join(root, "tmp", "agentd.pid"))
		assertAlivePID(t, filepath.Join(root, "tmp", "web.pid"))
		marker := filepath.Join(root, "tmp", "web_env_seen")
		raw, err := os.ReadFile(marker)
		if err != nil {
			t.Fatalf("vapid marker: %v", err)
		}
		if !strings.Contains(string(raw), "PAB_VAPID_PUBLIC_KEY=test-public") {
			t.Fatalf("vapid not sourced: %s", raw)
		}
		// Cleanup stub processes.
		killPIDFile(t, filepath.Join(root, "tmp", "agentd.pid"))
		killPIDFile(t, filepath.Join(root, "tmp", "web.pid"))
	})

	t.Run("start_failure", func(t *testing.T) {
		root := makeRestartRoot(t, true)
		cmd := exec.Command(script)
		cmd.Env = append(os.Environ(), "ROOT="+root)
		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("expected failure, out=%s", out)
		}
	})
}

func makeRestartRoot(t *testing.T, failWeb bool) string {
	t.Helper()
	root := t.TempDir()
	for _, d := range []string{"bin", "tmp", "settings"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "settings", "agentd.yaml"), []byte("listen: 127.0.0.1:0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "settings", "web.yaml"), []byte("listen: 127.0.0.1:0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "tmp", "vapid.env"), []byte("export PAB_VAPID_PUBLIC_KEY=test-public\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	agentd := `#!/usr/bin/env bash
sleep 30
`
	web := `#!/usr/bin/env bash
echo "PAB_VAPID_PUBLIC_KEY=${PAB_VAPID_PUBLIC_KEY:-}" > "$(dirname "$0")/../tmp/web_env_seen"
sleep 30
`
	if failWeb {
		web = `#!/usr/bin/env bash
exit 1
`
	}
	if err := os.WriteFile(filepath.Join(root, "bin", "agentd"), []byte(agentd), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "bin", "web"), []byte(web), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

func assertAlivePID(t *testing.T, path string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read pid %s: %v", path, err)
	}
	pid := strings.TrimSpace(string(raw))
	if pid == "" {
		t.Fatalf("empty pid file %s", path)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		if err := exec.Command("kill", "-0", pid).Run(); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("pid %s from %s not alive", pid, path)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func killPIDFile(t *testing.T, path string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	_ = exec.Command("kill", strings.TrimSpace(string(raw))).Run()
}
