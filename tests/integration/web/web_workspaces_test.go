package web

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func startWebWithWorkspacesFile(t *testing.T, agentdURL, wsFile string) (baseURL string, stop func()) {
	t.Helper()
	binPath := requireBin(t, "../../../bin/web")
	port := freePorts(t, 1)[0]
	listenAddr := fmt.Sprintf("127.0.0.1:%d", port)
	cfgPath := filepath.Join(t.TempDir(), "web.yaml")
	cfg := fmt.Sprintf(
		"listen_addr: %q\nagentd_url: %q\nauth_token_env: \"PAB_WEB_TOKEN\"\nworkspaces_path: %q\n",
		listenAddr, agentdURL, wsFile,
	)
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o600); err != nil {
		t.Fatalf("write web.yaml: %v", err)
	}

	cmd := exec.Command(binPath, "-config", cfgPath)
	cmd.Env = append(os.Environ(), "PAB_WEB_TOKEN="+testWebToken)
	var out syncBuf
	cmd.Stdout = &out
	cmd.Stderr = &out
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

func TestWebWorkspacesCRUDAndPersistence(t *testing.T) {
	fakeAgentd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`[]`))
	}))
	defer fakeAgentd.Close()

	wsFile := filepath.Join(t.TempDir(), "workspaces.yaml")
	projectDir := t.TempDir()

	webURL, stop := startWebWithWorkspacesFile(t, fakeAgentd.URL, wsFile)

	// Unauthenticated request -> 401
	unauthResp, err := http.Get(webURL + "/api/web/workspaces")
	if err != nil {
		t.Fatalf("unauth GET: %v", err)
	}
	unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauth status = %d, want 401", unauthResp.StatusCode)
	}

	client := loggedInClient(t, webURL)

	// Register proj-a -> 201
	body := fmt.Sprintf(`{"name":"proj-a","path":%q}`, projectDir)
	resp, err := client.Post(webURL+"/api/web/workspaces", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST workspace: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST status = %d, want 201", resp.StatusCode)
	}

	// Relative path -> 400
	badResp, err := client.Post(webURL+"/api/web/workspaces", "application/json", strings.NewReader(`{"name":"bad","path":"rel/path"}`))
	if err != nil {
		t.Fatalf("POST relative: %v", err)
	}
	badResp.Body.Close()
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST relative status = %d, want 400", badResp.StatusCode)
	}

	// Duplicate -> 409
	dupResp, err := client.Post(webURL+"/api/web/workspaces", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST duplicate: %v", err)
	}
	dupResp.Body.Close()
	if dupResp.StatusCode != http.StatusConflict {
		t.Fatalf("POST duplicate status = %d, want 409", dupResp.StatusCode)
	}

	// Restart bin/web and confirm proj-a persists.
	stop()
	webURL2, stop2 := startWebWithWorkspacesFile(t, fakeAgentd.URL, wsFile)
	defer stop2()

	client2 := loggedInClient(t, webURL2)
	listResp, err := client2.Get(webURL2 + "/api/web/workspaces")
	if err != nil {
		t.Fatalf("GET after restart: %v", err)
	}
	raw, _ := io.ReadAll(listResp.Body)
	listResp.Body.Close()
	var items []struct {
		Name string `json:"name"`
		Path string `json:"path"`
	}
	if err := json.Unmarshal(raw, &items); err != nil || len(items) != 1 || items[0].Name != "proj-a" || items[0].Path != projectDir {
		t.Fatalf("after restart list = %s (err=%v)", string(raw), err)
	}

	// Delete proj-a -> 204, projectDir must remain on disk.
	delReq, _ := http.NewRequest(http.MethodDelete, webURL2+"/api/web/workspaces/proj-a", nil)
	delResp, err := client2.Do(delReq)
	if err != nil {
		t.Fatalf("DELETE workspace: %v", err)
	}
	delResp.Body.Close()
	if delResp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE status = %d, want 204", delResp.StatusCode)
	}
	if _, err := os.Stat(projectDir); err != nil {
		t.Fatalf("project directory should not be removed on unregister: %v", err)
	}
}
