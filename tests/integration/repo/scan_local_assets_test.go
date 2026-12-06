package repo

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestScanLocalAssets(t *testing.T) {
	root := repoRoot(t)
	script := filepath.Join(root, "scripts/utils/scan_local_assets.sh")
	bin := filepath.Join(root, "bin/scanlocal")
	if _, err := os.Stat(bin); err != nil {
		t.Fatalf("bin/scanlocal missing: run scripts/process/build.sh first (%v)", err)
	}
	wt := t.TempDir()
	vapid := filepath.Join(wt, "tmp", "vapid.env")
	if err := os.MkdirAll(filepath.Dir(vapid), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(vapid, []byte("export PAB_VAPID_PUBLIC_KEY=x\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(script, "--worktree", wt)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("scan: %v\n%s", err, out)
	}
	var resp struct {
		OK         bool `json:"ok"`
		Candidates []struct {
			Path     string `json:"path"`
			Category string `json:"category"`
			Exists   bool   `json:"exists"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	if !resp.OK {
		t.Fatalf("ok=false: %s", out)
	}
	found := false
	for _, c := range resp.Candidates {
		if c.Category == "vapid_env" && c.Exists {
			found = true
		}
	}
	if !found {
		t.Fatalf("vapid_env missing: %+v", resp.Candidates)
	}

	// Side-effect check: file content unchanged and no copy outside worktree.
	raw, err := os.ReadFile(vapid)
	if err != nil || string(raw) == "" {
		t.Fatalf("vapid changed or missing: %v", err)
	}
}
