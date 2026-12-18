package web

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func TestWebProxiesAgentsList(t *testing.T) {
	agentdURL, stopAgentd := startAgentdWithClaude(t)
	defer stopAgentd()

	webURL, stopWeb := startWeb(t, agentdURL)
	defer stopWeb()

	client := loggedInClient(t, webURL)
	resp, err := client.Get(webURL + "/api/v1/agents")
	if err != nil {
		t.Fatalf("GET /api/v1/agents: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read agents body: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/agents status = %d, body = %s", resp.StatusCode, body)
	}

	var agents []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(body, &agents); err != nil {
		t.Fatalf("decode agents: %v\nbody: %s", err, body)
	}
	names := make(map[string]bool, len(agents))
	for _, a := range agents {
		if a.Name == "" {
			t.Fatalf("agent entry missing name: %+v", a)
		}
		names[a.Name] = true
	}
	if !names["cursor"] {
		t.Fatalf("agents missing cursor: %v", names)
	}
	if !names["claudecode"] {
		t.Fatalf("agents missing claudecode: %v", names)
	}
}

// startAgentdWithClaude starts bin/agentd with fake "agent" and "claude" on PATH.
func startAgentdWithClaude(t *testing.T) (baseURL string, stop func()) {
	t.Helper()
	binPath := requireBin(t, "../../../bin/agentd")
	profilesPath := requireBin(t, "../../../settings/model_profiles.yaml")

	fakeDir := t.TempDir()
	for _, name := range []string{"agent", "claude"} {
		path := filepath.Join(fakeDir, name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatalf("write fake %s: %v", name, err)
		}
	}

	ports := freePorts(t, 3)
	listenAddr := fmt.Sprintf("127.0.0.1:%d", ports[2])
	cfgPath := filepath.Join(t.TempDir(), "agentd.yaml")
	cfg := fmt.Sprintf(`llm_gateway:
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
`, ports[0], profilesPath, ports[1])
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o600); err != nil {
		t.Fatalf("write agentd.yaml: %v", err)
	}

	cmd := exec.Command(binPath, "-config", cfgPath, "-listen", listenAddr)
	env := make([]string, 0, len(os.Environ())+1)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "PATH=") {
			env = append(env, "PATH="+fakeDir+string(os.PathListSeparator)+strings.TrimPrefix(kv, "PATH="))
		} else {
			env = append(env, kv)
		}
	}
	cmd.Env = env
	var out syncBuf
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Start(); err != nil {
		t.Fatalf("start bin/agentd: %v", err)
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	var once sync.Once
	stop = func() {
		once.Do(func() {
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
			t.Fatalf("bin/agentd exited early (%v)\noutput:\n%s", err, out.Tail(4096))
		default:
		}
		resp, err := http.Get(baseURL + "/health")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return baseURL, stop
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	stop()
	t.Fatalf("bin/agentd did not become healthy\noutput:\n%s", out.Tail(4096))
	return "", nil
}
