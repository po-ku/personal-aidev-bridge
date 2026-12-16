package repo

import (
	"fmt"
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
		env := newRestartEnv(t, root, false, "")
		cmd := exec.Command(script, "--dry-run")
		cmd.Env = env.environ()
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("dry-run: %v\n%s", err, out)
		}
		s := string(out)
		if !strings.Contains(s, "agentd") || !strings.Contains(s, "web") {
			t.Fatalf("dry-run output missing planned apps: %s", s)
		}
		env.assertNoLaunchctlCalls(t)
	})

	t.Run("starts_with_stubs", func(t *testing.T) {
		root := makeRestartRoot(t, false)
		env := newRestartEnv(t, root, false, "")
		cmd := exec.Command(script)
		cmd.Env = env.environ()
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("restart: %v\n%s", err, out)
		}
		env.assertNoLaunchctlCalls(t)
		assertAlivePID(t, filepath.Join(root, "tmp", "agentd.pid"))
		assertAlivePID(t, filepath.Join(root, "tmp", "web.pid"))
		marker := filepath.Join(root, "tmp", "web_env_seen")
		raw := waitForFile(t, marker)
		if !strings.Contains(string(raw), "PAB_VAPID_PUBLIC_KEY=test-public") {
			t.Fatalf("vapid not sourced: %s", raw)
		}
		// Cleanup stub processes.
		killPIDFile(t, filepath.Join(root, "tmp", "agentd.pid"))
		killPIDFile(t, filepath.Join(root, "tmp", "web.pid"))
	})

	t.Run("start_failure", func(t *testing.T) {
		root := makeRestartRoot(t, true)
		env := newRestartEnv(t, root, false, "")
		cmd := exec.Command(script)
		cmd.Env = env.environ()
		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("expected failure, out=%s", out)
		}
		env.assertNoLaunchctlCalls(t)
	})

	t.Run("launchd_dry_run", func(t *testing.T) {
		env := newRestartEnv(t, t.TempDir(), true, "")
		cmd := exec.Command(script, "--dry-run")
		cmd.Env = env.environ()
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("dry-run: %v\n%s", err, out)
		}
		for _, job := range []string{"pab.agentd", "pab.web"} {
			want := fmt.Sprintf("launchctl kickstart -k gui/%d/%s", os.Getuid(), job)
			if !strings.Contains(string(out), want) {
				t.Fatalf("dry-run output missing %q:\n%s", want, out)
			}
		}
		env.assertNoLaunchctlCalls(t)
	})

	t.Run("launchd_kickstarts_both_jobs", func(t *testing.T) {
		env := newRestartEnv(t, t.TempDir(), true, "12345")
		cmd := exec.Command(script)
		cmd.Env = env.environ()
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("restart via launchd: %v\n%s", err, out)
		}
		for _, want := range []string{`"ok":true`, `"agentd_pid":12345`, `"web_pid":12345`} {
			if !strings.Contains(string(out), want) {
				t.Fatalf("output missing %s:\n%s", want, out)
			}
		}
		calls := env.launchctlCalls(t)
		agentd := fmt.Sprintf("kickstart -k gui/%d/pab.agentd", os.Getuid())
		web := fmt.Sprintf("kickstart -k gui/%d/pab.web", os.Getuid())
		ia, iw := indexOf(calls, agentd), indexOf(calls, web)
		if ia < 0 || iw < 0 || ia > iw {
			t.Fatalf("want %q then %q in launchctl calls, got %q", agentd, web, calls)
		}
		for _, want := range []string{"list pab.agentd", "list pab.web"} {
			if indexOf(calls, want) < 0 {
				t.Fatalf("launchctl calls missing %q: %q", want, calls)
			}
		}
	})

	t.Run("launchd_job_not_running", func(t *testing.T) {
		env := newRestartEnv(t, t.TempDir(), true, "")
		cmd := exec.Command(script)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		cmd.Env = env.environ()
		if err := cmd.Run(); err == nil {
			t.Fatal("expected failure when launchd reports no pid")
		}
		if !strings.Contains(stderr.String(), "launchd job not running") {
			t.Fatalf("stderr missing failure reason: %s", stderr.String())
		}
		calls := env.launchctlCalls(t)
		if indexOf(calls, fmt.Sprintf("kickstart -k gui/%d/pab.agentd", os.Getuid())) < 0 ||
			indexOf(calls, fmt.Sprintf("kickstart -k gui/%d/pab.web", os.Getuid())) < 0 {
			t.Fatalf("kickstart not attempted for both jobs: %q", calls)
		}
	})
}

// restartEnv isolates restart_root_apps.sh from the host's launchd:
//   - LAUNCH_AGENTS_DIR points at a temp dir (empty, or holding fake plists), so
//     the script never sees the host's real LaunchAgents.
//   - PATH starts with a recording stub launchctl, so even a regression in the
//     isolation can only reach the stub, never the host's real launchd jobs.
type restartEnv struct {
	root            string
	launchAgentsDir string
	fakeBin         string
	logPath         string
	fakePID         string
}

const fakeLaunchctl = `#!/usr/bin/env bash
echo "$@" >> "$FAKE_LAUNCHCTL_LOG"
case "${1:-}" in
  list)
    if [[ -n "${FAKE_LAUNCHCTL_PID:-}" ]]; then
      printf '{\n\t"PID" = %s;\n};\n' "$FAKE_LAUNCHCTL_PID"
    fi
    ;;
esac
exit 0
`

func newRestartEnv(t *testing.T, root string, installPlists bool, fakePID string) restartEnv {
	t.Helper()
	base := t.TempDir()
	e := restartEnv{
		root:            root,
		launchAgentsDir: filepath.Join(base, "LaunchAgents"),
		fakeBin:         filepath.Join(base, "fakebin"),
		logPath:         filepath.Join(base, "launchctl.log"),
		fakePID:         fakePID,
	}
	for _, d := range []string{e.launchAgentsDir, e.fakeBin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(e.fakeBin, "launchctl"), []byte(fakeLaunchctl), 0o755); err != nil {
		t.Fatal(err)
	}
	if installPlists {
		for _, name := range []string{"pab.agentd.plist", "pab.web.plist"} {
			if err := os.WriteFile(filepath.Join(e.launchAgentsDir, name), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	return e
}

func (e restartEnv) environ() []string {
	return append(os.Environ(),
		"ROOT="+e.root,
		"LAUNCH_AGENTS_DIR="+e.launchAgentsDir,
		"PATH="+e.fakeBin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"FAKE_LAUNCHCTL_LOG="+e.logPath,
		"FAKE_LAUNCHCTL_PID="+e.fakePID,
	)
}

// launchctlCalls returns the recorded stub launchctl invocations (one per line).
func (e restartEnv) launchctlCalls(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(e.logPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(raw)), "\n")
}

func (e restartEnv) assertNoLaunchctlCalls(t *testing.T) {
	t.Helper()
	if calls := e.launchctlCalls(t); len(calls) > 0 {
		t.Fatalf("script called launchctl although the host's launchd must stay untouched: %q", calls)
	}
}

func indexOf(lines []string, want string) int {
	for i, l := range lines {
		if l == want {
			return i
		}
	}
	return -1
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

// waitForFile polls for path: the stub web process writes its marker after the
// script has already returned, so a loaded host can make the file appear late.
func waitForFile(t *testing.T, path string) []byte {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		raw, err := os.ReadFile(path)
		if err == nil && len(raw) > 0 {
			return raw
		}
		if time.Now().After(deadline) {
			t.Fatalf("marker %s not written: %v", path, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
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
