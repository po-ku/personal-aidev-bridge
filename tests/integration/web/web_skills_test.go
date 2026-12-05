package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestWebSkillsList(t *testing.T) {
	fakeAgentd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`[]`))
	}))
	defer fakeAgentd.Close()

	wsRoot := t.TempDir()
	skillDir := filepath.Join(wsRoot, ".cursor", "skills", "demo-skill")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("---\ndescription: Demo skill\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	wsFile := filepath.Join(t.TempDir(), "workspaces.yaml")
	webURL, _ := startWebWithWorkspacesFile(t, fakeAgentd.URL, wsFile)
	client := loggedInClient(t, webURL)

	resp, err := client.Get(webURL + "/api/web/skills?work_dir=" + url.QueryEscape(wsRoot))
	if err != nil {
		t.Fatalf("GET skills: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	var got []struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "demo-skill" || got[0].Description != "Demo skill" {
		t.Fatalf("got %+v", got)
	}

	bad, err := client.Get(webURL + "/api/web/skills?work_dir=relative")
	if err != nil {
		t.Fatalf("GET bad: %v", err)
	}
	bad.Body.Close()
	if bad.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad status=%d", bad.StatusCode)
	}
}
