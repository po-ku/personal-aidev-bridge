package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanFindsVapid(t *testing.T) {
	wt := t.TempDir()
	path := filepath.Join(wt, "tmp", "vapid.env")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("export X=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cands, err := Scan(wt)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range cands {
		if c.Category == "vapid_env" && c.Exists {
			found = true
		}
	}
	if !found {
		t.Fatalf("candidates=%v", cands)
	}
}
