package agentd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	v1 "github.com/axsh/arctic-tern/client/v1"
)

// TestAgentdWorkspaceIsolationAndDiscard runs bin/agentd with a fake "agent" CLI on PATH
// and verifies workspace isolation, cross-workspace discard rejection, disk deletion, and
// persistence across agentd restart.
func TestAgentdWorkspaceIsolationAndDiscard(t *testing.T) {
	binPath, err := filepath.Abs("../../../bin/agentd")
	if err != nil {
		t.Fatalf("resolve bin/agentd: %v", err)
	}
	if _, err := os.Stat(binPath); err != nil {
		t.Fatalf("bin/agentd not found: run scripts/process/build.sh first (%v)", err)
	}

	profilesPath, err := filepath.Abs("../../../settings/model_profiles.yaml")
	if err != nil {
		t.Fatalf("resolve model_profiles.yaml: %v", err)
	}

	wsA := t.TempDir()
	wsB := t.TempDir()

	ports := freePorts(t, 3)
	llmPort, agentPort, listenPort := ports[0], ports[1], ports[2]
	listenAddr := fmt.Sprintf("127.0.0.1:%d", listenPort)

	cfgPath := filepath.Join(t.TempDir(), "agentd.yaml")
	cfgYAML := fmt.Sprintf(`llm_gateway:
  port: %d
  model_profiles_path: %q

vault:
  backends: [env]

agent_service:
  port: %d

log:
  level: "info"
  outputs:
    - type: "stdout"
`, llmPort, profilesPath, agentPort)
	if err := os.WriteFile(cfgPath, []byte(cfgYAML), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	fakeDir := writeFakeAgent(t, t.TempDir())
	env := prependPath(os.Environ(), fakeDir)

	baseURL, logs, stop := startAgentd(t, binPath, cfgPath, listenAddr, env)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	client := v1.New(baseURL, v1.WithNoTimeout())

	sessA, err := client.CreateSession(ctx, v1.SessionRequest{Agent: "cursor", WorkDir: wsA})
	if err != nil {
		stop()
		t.Fatalf("create session in wsA: %v\nlogs:\n%s", err, logs())
	}
	idA := sessA.ID

	sessB, err := client.CreateSession(ctx, v1.SessionRequest{Agent: "cursor", WorkDir: wsB})
	if err != nil {
		stop()
		t.Fatalf("create session in wsB: %v\nlogs:\n%s", err, logs())
	}
	idB := sessB.ID

	// Verify startup logs did not fail to create cursor coding agent.
	if out := logs(); strings.Contains(out, "failed to create coding agent") && strings.Contains(out, "cursor") {
		stop()
		t.Fatalf("startup logs reported cursor adapter failure:\n%s", out)
	}

	// Verify workspace isolation in ListSessions.
	assertSessionIDs(t, ctx, client, wsA, []string{idA})
	assertSessionIDs(t, ctx, client, wsB, []string{idB})

	// Cross-workspace discard must return 404 and leave wsA's record intact.
	status := deleteSession(t, baseURL, idA, wsB)
	if status != http.StatusNotFound {
		stop()
		t.Fatalf("cross-workspace DELETE status = %d, want 404", status)
	}
	if !fileExists(t, filepath.Join(wsA, ".tern", idA, "record.json")) {
		stop()
		t.Fatal("cross-workspace DELETE removed wsA session record")
	}

	// Normal discard must return 204, remove wsA/.tern/{idA}, and leave wsB untouched.
	status = deleteSession(t, baseURL, idA, wsA)
	if status != http.StatusNoContent {
		stop()
		t.Fatalf("DELETE status = %d, want 204", status)
	}
	if fileExists(t, filepath.Join(wsA, ".tern", idA)) {
		stop()
		t.Fatal("session directory still exists on disk after DELETE")
	}
	assertSessionIDs(t, ctx, client, wsA, nil)
	assertSessionIDs(t, ctx, client, wsB, []string{idB})

	// Stop and restart agentd with the same config; wsB's session must still be listed.
	stop()

	baseURL2, _, stop2 := startAgentd(t, binPath, cfgPath, listenAddr, env)
	defer stop2()

	client2 := v1.New(baseURL2, v1.WithNoTimeout())
	assertSessionIDs(t, ctx, client2, wsB, []string{idB})
}

func assertSessionIDs(t *testing.T, ctx context.Context, client *v1.Client, workDir string, want []string) {
	t.Helper()
	sessions, err := client.ListSessions(ctx, workDir)
	if err != nil {
		t.Fatalf("ListSessions(%s): %v", workDir, err)
	}
	if len(sessions) != len(want) {
		t.Fatalf("ListSessions(%s) returned %d sessions, want %d: %+v", workDir, len(sessions), len(want), sessions)
	}
	for i, w := range want {
		if sessions[i].ID != w {
			t.Fatalf("ListSessions(%s)[%d].ID = %q, want %q", workDir, i, sessions[i].ID, w)
		}
	}
}

func deleteSession(t *testing.T, baseURL, id, workDir string) int {
	t.Helper()
	u := fmt.Sprintf("%s/api/v1/sessions/%s?work_dir=%s", baseURL, url.PathEscape(id), url.QueryEscape(workDir))
	req, err := http.NewRequest(http.MethodDelete, u, nil)
	if err != nil {
		t.Fatalf("new DELETE request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("DELETE %s: %v", u, err)
	}
	defer resp.Body.Close()
	return resp.StatusCode
}

func fileExists(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Stat(path)
	if err == nil {
		return true
	}
	if errors.Is(err, os.ErrNotExist) {
		return false
	}
	t.Fatalf("stat %s: %v", path, err)
	return false
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) Tail(maxBytes int) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := b.buf.String()
	if len(s) <= maxBytes {
		return s
	}
	return s[len(s)-maxBytes:]
}

// startAgentd starts bin/agentd with the given config and listen address, waiting until
// GET /health returns 200 (bounded by 10s).
func startAgentd(t *testing.T, binPath, configPath, listenAddr string, env []string) (baseURL string, logs func() string, stop func()) {
	t.Helper()

	cmd := exec.Command(binPath, "-config", configPath, "-listen", listenAddr)
	cmd.Env = env
	var out syncBuffer
	cmd.Stdout = &out
	cmd.Stderr = &out

	if err := cmd.Start(); err != nil {
		t.Fatalf("start agentd: %v", err)
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	var stopOnce sync.Once
	stop = func() {
		stopOnce.Do(func() {
			_ = cmd.Process.Signal(syscall.SIGTERM)
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				_ = cmd.Process.Kill()
				<-done
			}
		})
	}
	t.Cleanup(stop)

	baseURL = "http://" + listenAddr
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-done:
			t.Fatalf("agentd exited early (%v)\noutput tail:\n%s", err, out.Tail(4096))
		default:
		}

		resp, err := http.Get(baseURL + "/health")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return baseURL, func() string { return out.Tail(4096) }, stop
			}
		}
		time.Sleep(100 * time.Millisecond)
	}

	stop()
	t.Fatalf("agentd did not become healthy at %s within 10s\noutput tail:\n%s", baseURL, out.Tail(4096))
	return "", nil, nil
}

// writeFakeAgent writes an executable named "agent" that exits 0 for any argument.
func writeFakeAgent(t *testing.T, dir string) string {
	t.Helper()
	script := filepath.Join(dir, "agent")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("write fake agent: %v", err)
	}
	return dir
}

func prependPath(env []string, dir string) []string {
	out := make([]string, 0, len(env)+1)
	found := false
	for _, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			out = append(out, "PATH="+dir+string(os.PathListSeparator)+strings.TrimPrefix(kv, "PATH="))
			found = true
		} else {
			out = append(out, kv)
		}
	}
	if !found {
		out = append(out, "PATH="+dir)
	}
	return out
}

// freePorts returns n free TCP ports on 127.0.0.1.
func freePorts(t *testing.T, n int) []int {
	t.Helper()
	listeners := make([]net.Listener, 0, n)
	ports := make([]int, 0, n)
	for i := 0; i < n; i++ {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			for _, l := range listeners {
				_ = l.Close()
			}
			t.Fatalf("allocate free port: %v", err)
		}
		listeners = append(listeners, ln)
		ports = append(ports, ln.Addr().(*net.TCPAddr).Port)
	}
	for _, l := range listeners {
		_ = l.Close()
	}
	return ports
}
