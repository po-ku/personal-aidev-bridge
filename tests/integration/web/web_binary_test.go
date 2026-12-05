package web

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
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

const testWebToken = "integration-test-web-token-012345"

type syncBuf struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuf) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuf) Tail(n int) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := b.buf.String()
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

func freePorts(t *testing.T, n int) []int {
	t.Helper()
	lns := make([]net.Listener, 0, n)
	ports := make([]int, 0, n)
	for i := 0; i < n; i++ {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			for _, l := range lns {
				_ = l.Close()
			}
			t.Fatalf("allocate port: %v", err)
		}
		lns = append(lns, ln)
		ports = append(ports, ln.Addr().(*net.TCPAddr).Port)
	}
	for _, l := range lns {
		_ = l.Close()
	}
	return ports
}

func requireBin(t *testing.T, rel string) string {
	t.Helper()
	p, err := filepath.Abs(rel)
	if err != nil {
		t.Fatalf("abs %s: %v", rel, err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("%s not found: run scripts/process/build.sh first (%v)", rel, err)
	}
	return p
}

type webOpts struct {
	extraYAML string
	extraEnv  []string
	logBuf    *syncBuf
}

func startWeb(t *testing.T, agentdURL string) (baseURL string, stop func()) {
	t.Helper()
	return startWebWith(t, agentdURL, webOpts{})
}

func startWebWith(t *testing.T, agentdURL string, opts webOpts) (baseURL string, stop func()) {
	t.Helper()
	binPath := requireBin(t, "../../../bin/web")
	if _, err := os.Stat(filepath.Join("..", "..", "..", "features", "web", "web", "dist", "index.html")); err != nil {
		t.Fatalf("frontend not built: run scripts/process/build.sh first (%v)", err)
	}

	port := freePorts(t, 1)[0]
	listenAddr := fmt.Sprintf("127.0.0.1:%d", port)
	cfgPath := filepath.Join(t.TempDir(), "web.yaml")
	cfg := fmt.Sprintf("listen_addr: %q\nagentd_url: %q\nauth_token_env: \"PAB_WEB_TOKEN\"\n", listenAddr, agentdURL)
	if opts.extraYAML != "" {
		cfg += opts.extraYAML
	}
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o600); err != nil {
		t.Fatalf("write web.yaml: %v", err)
	}

	cmd := exec.Command(binPath, "-config", cfgPath)
	env := append(os.Environ(), "PAB_WEB_TOKEN="+testWebToken)
	env = append(env, opts.extraEnv...)
	cmd.Env = env
	var owned syncBuf
	out := &owned
	if opts.logBuf != nil {
		out = opts.logBuf
	}
	cmd.Stdout = out
	cmd.Stderr = out
	if err := cmd.Start(); err != nil {
		t.Fatalf("start bin/web: %v", err)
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
			t.Fatalf("bin/web exited early (%v)\noutput:\n%s", err, out.Tail(4096))
		default:
		}
		resp, err := http.Get(baseURL + "/healthz")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return baseURL, stop
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	stop()
	t.Fatalf("bin/web did not become healthy\noutput:\n%s", out.Tail(4096))
	return "", nil
}

func loggedInClient(t *testing.T, webURL string) *http.Client {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{
		Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	form := url.Values{"token": {testWebToken}}.Encode()
	resp, err := client.Post(webURL+"/login", "application/x-www-form-urlencoded", strings.NewReader(form))
	if err != nil {
		t.Fatalf("POST /login: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("POST /login status = %d, want 303", resp.StatusCode)
	}
	client.CheckRedirect = nil
	return client
}

func startAgentd(t *testing.T, fakeAgentScript string) (baseURL string, cmd *exec.Cmd, stop func()) {
	t.Helper()
	binPath := requireBin(t, "../../../bin/agentd")
	profilesPath := requireBin(t, "../../../settings/model_profiles.yaml")

	fakeDir := t.TempDir()
	agentPath := filepath.Join(fakeDir, "agent")
	if err := os.WriteFile(agentPath, []byte(fakeAgentScript), 0o755); err != nil {
		t.Fatalf("write fake agent: %v", err)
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

	cmd = exec.Command(binPath, "-config", cfgPath, "-listen", listenAddr)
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
				return baseURL, cmd, stop
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	stop()
	t.Fatalf("bin/agentd did not become healthy\noutput:\n%s", out.Tail(4096))
	return "", nil, nil
}

func TestWebBinaryServesSPAAndProxies(t *testing.T) {
	fakeAgentd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/sessions" && r.URL.Query().Get("work_dir") == "/ws-a" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"id":"S1","agent_name":"cursor","status":"active","work_dir":"/ws-a"}]`))
			return
		}
		http.NotFound(w, r)
	}))
	defer fakeAgentd.Close()

	webURL, stop := startWeb(t, fakeAgentd.URL)
	defer stop()

	client := loggedInClient(t, webURL)

	resp, err := client.Get(webURL + "/")
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `id="root"`) {
		t.Fatalf("GET / status=%d body=%q", resp.StatusCode, string(body))
	}

	resp, err = client.Get(webURL + "/api/v1/sessions?work_dir=/ws-a")
	if err != nil {
		t.Fatalf("GET /api/v1/sessions: %v", err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"S1"`) {
		t.Fatalf("GET /api/v1/sessions status=%d body=%q", resp.StatusCode, string(body))
	}
}

func TestWebBinarySSEPassthrough(t *testing.T) {
	release := make(chan struct{})
	fakeAgentd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		fmt.Fprint(w, "data: first\n\n")
		flusher.Flush()
		<-release
		fmt.Fprint(w, "data: second\n\n")
		flusher.Flush()
	}))
	defer fakeAgentd.Close()

	webURL, stop := startWeb(t, fakeAgentd.URL)
	defer stop()

	client := loggedInClient(t, webURL)
	resp, err := client.Get(webURL + "/api/v1/events")
	if err != nil {
		t.Fatalf("GET /api/v1/events: %v", err)
	}
	defer resp.Body.Close()

	rd := bufio.NewReader(resp.Body)
	lineCh := make(chan string, 1)
	go func() {
		line, _ := rd.ReadString('\n')
		lineCh <- line
	}()

	select {
	case line := <-lineCh:
		if strings.TrimSpace(line) != "data: first" {
			close(release)
			t.Fatalf("first line = %q, want %q", line, "data: first")
		}
	case <-time.After(3 * time.Second):
		close(release)
		t.Fatal("timed out waiting for SSE event through bin/web")
	}
	close(release)
}

func TestWebBinaryRequiresLogin(t *testing.T) {
	fakeAgentd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`[]`))
	}))
	defer fakeAgentd.Close()

	webURL, stop := startWeb(t, fakeAgentd.URL)
	defer stop()

	// Unauthenticated API request must return 401.
	resp, err := http.Get(webURL + "/api/v1/sessions?work_dir=/ws-a")
	if err != nil {
		t.Fatalf("unauthenticated GET: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401", resp.StatusCode)
	}

	// Authenticated request succeeds.
	client := loggedInClient(t, webURL)
	resp, err = client.Get(webURL + "/api/v1/sessions?work_dir=/ws-a")
	if err != nil {
		t.Fatalf("authenticated GET: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("authenticated status = %d, want 200", resp.StatusCode)
	}
}

func TestWebSwitchKeepsAgentdRunning(t *testing.T) {
	agentdURL, agentdCmd, stopAgentd := startAgentd(t, "#!/bin/sh\nexit 0\n")
	defer stopAgentd()
	pidBefore := agentdCmd.Process.Pid

	webURL, stopWeb := startWeb(t, agentdURL)
	defer stopWeb()

	wsA := t.TempDir()
	wsB := t.TempDir()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	ternClient := v1.New(agentdURL, v1.WithNoTimeout())
	sessA, err := ternClient.CreateSession(ctx, v1.SessionRequest{Agent: "cursor", WorkDir: wsA})
	if err != nil {
		t.Fatalf("create wsA session: %v", err)
	}
	if _, err := ternClient.CreateSession(ctx, v1.SessionRequest{Agent: "cursor", WorkDir: wsB}); err != nil {
		t.Fatalf("create wsB session: %v", err)
	}

	client := loggedInClient(t, webURL)
	for _, wd := range []string{wsA, wsB} {
		resp, err := client.Get(webURL + "/api/v1/sessions?work_dir=" + url.QueryEscape(wd))
		if err != nil {
			t.Fatalf("list %s: %v", wd, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("list %s status = %d", wd, resp.StatusCode)
		}
	}

	delReq, _ := http.NewRequest(http.MethodDelete, webURL+"/api/v1/sessions/"+sessA.ID+"?work_dir="+url.QueryEscape(wsA), nil)
	delResp, err := client.Do(delReq)
	if err != nil {
		t.Fatalf("DELETE through web: %v", err)
	}
	delResp.Body.Close()
	if delResp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE status = %d, want 204", delResp.StatusCode)
	}

	if agentdCmd.Process.Pid != pidBefore || agentdCmd.ProcessState != nil {
		t.Fatalf("agentd PID changed or exited: pid=%d (was %d), state=%v", agentdCmd.Process.Pid, pidBefore, agentdCmd.ProcessState)
	}
}
