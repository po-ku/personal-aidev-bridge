package agentd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	v1 "github.com/axsh/arctic-tern/client/v1"
)

func TestAgentdClaudeCodeRegistration(t *testing.T) {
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

	t.Run("with_fake_claude", func(t *testing.T) {
		baseURL, logs, stop := startAgentdWithCLI(t, binPath, profilesPath, true)
		defer stop()

		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		client := v1.New(baseURL, v1.WithNoTimeout())

		names := agentNames(t, ctx, client)
		if !containsName(names, "cursor") {
			t.Fatalf("ListAgents missing cursor: %v\nlogs:\n%s", names, logs())
		}
		if !containsName(names, "claudecode") {
			t.Fatalf("ListAgents missing claudecode (blank import required): %v\nlogs:\n%s", names, logs())
		}
	})

	t.Run("without_claude", func(t *testing.T) {
		baseURL, logs, stop := startAgentdWithCLI(t, binPath, profilesPath, false)
		defer stop()

		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		client := v1.New(baseURL, v1.WithNoTimeout())

		names := agentNames(t, ctx, client)
		if !containsName(names, "cursor") {
			t.Fatalf("ListAgents missing cursor: %v\nlogs:\n%s", names, logs())
		}
		if containsName(names, "claudecode") {
			t.Fatalf("ListAgents unexpectedly includes claudecode without claude on PATH: %v\nlogs:\n%s", names, logs())
		}

		ws := t.TempDir()
		if _, err := client.CreateSession(ctx, v1.SessionRequest{Agent: "claudecode", WorkDir: ws}); err == nil {
			t.Fatal("CreateSession(claudecode) succeeded without claude on PATH; want error")
		}
		if _, err := client.CreateSession(ctx, v1.SessionRequest{Agent: "cursor", WorkDir: ws}); err != nil {
			t.Fatalf("CreateSession(cursor): %v\nlogs:\n%s", err, logs())
		}
	})
}

func startAgentdWithCLI(t *testing.T, binPath, profilesPath string, withClaude bool) (baseURL string, logs func() string, stop func()) {
	t.Helper()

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
	if withClaude {
		writeFakeClaude(t, fakeDir)
	}
	env := prependPath(os.Environ(), fakeDir)
	return startAgentd(t, binPath, cfgPath, listenAddr, env)
}

func writeFakeClaude(t *testing.T, dir string) {
	t.Helper()
	script := filepath.Join(dir, "claude")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("write fake claude: %v", err)
	}
}

func agentNames(t *testing.T, ctx context.Context, client *v1.Client) []string {
	t.Helper()
	agents, err := client.ListAgents(ctx)
	if err != nil {
		t.Fatalf("ListAgents: %v", err)
	}
	names := make([]string, 0, len(agents))
	for _, a := range agents {
		names = append(names, a.Name)
	}
	return names
}

func containsName(names []string, want string) bool {
	for _, n := range names {
		if n == want {
			return true
		}
	}
	return false
}
