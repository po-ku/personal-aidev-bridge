package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPipelineStatusDistillPack(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	chunkDir := filepath.Join(root, "corpus", "policies")
	if err := os.MkdirAll(chunkDir, 0o755); err != nil {
		t.Fatal(err)
	}
	seed := []PolicyRecord{{
		UUID:      "471b9eb6-52d6-4cac-8a2d-414e73b65f4d",
		Category:  "vapid_env",
		PathGlob:  "tmp/vapid.env",
		Action:    ActionAsk,
		Reason:    "seed",
		UpdatedAt: "2026-12-06T00:00:00Z",
	}}
	raw, _ := json.Marshal(seed)
	if err := os.WriteFile(filepath.Join(chunkDir, "chunk-0000.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}

	st, err := s.Status()
	if err != nil {
		t.Fatal(err)
	}
	if st.Dirty {
		t.Fatalf("corpus-only should be clean: %+v", st)
	}

	if _, err := s.Upsert(PolicyRecord{
		Category: "vapid_env",
		PathGlob: "tmp/vapid.env",
		Action:   ActionAutoCopy,
		Reason:   "next auto",
	}); err != nil {
		t.Fatal(err)
	}
	st, err = s.Status()
	if err != nil {
		t.Fatal(err)
	}
	if !st.Dirty || len(st.Reasons) == 0 {
		t.Fatalf("expected dirty after upsert: %+v", st)
	}

	if err := s.Distill(); err != nil {
		t.Fatal(err)
	}
	chunkRaw, err := os.ReadFile(filepath.Join(chunkDir, "chunk-0000.json"))
	if err != nil {
		t.Fatal(err)
	}
	var distilled []PolicyRecord
	if err := json.Unmarshal(chunkRaw, &distilled); err != nil {
		t.Fatal(err)
	}
	if len(distilled) != 1 || distilled[0].Action != ActionAutoCopy {
		t.Fatalf("distilled=%+v", distilled)
	}
	if distilled[0].UUID != seed[0].UUID {
		t.Fatalf("uuid changed: %s", distilled[0].UUID)
	}

	if err := s.Pack(); err != nil {
		t.Fatal(err)
	}
	manRaw, err := os.ReadFile(filepath.Join(root, "corpus", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(manRaw), "placeholder") {
		t.Fatalf("manifest still placeholder: %s", manRaw)
	}
	var man struct {
		ContentHash string `json:"content_hash"`
		Chunks      []struct {
			SHA256 string `json:"sha256"`
			Count  int    `json:"count"`
		} `json:"chunks"`
	}
	if err := json.Unmarshal(manRaw, &man); err != nil {
		t.Fatal(err)
	}
	if man.ContentHash == "" || len(man.Chunks) != 1 || man.Chunks[0].Count != 1 || man.Chunks[0].SHA256 == "" {
		t.Fatalf("manifest=%+v", man)
	}

	st, err = s.Status()
	if err != nil {
		t.Fatal(err)
	}
	if st.Dirty {
		t.Fatalf("expected clean after pack: %+v", st)
	}

	before := string(chunkRaw)
	if err := s.Distill(); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(filepath.Join(chunkDir, "chunk-0000.json"))
	var a, b []PolicyRecord
	_ = json.Unmarshal([]byte(before), &a)
	_ = json.Unmarshal(after, &b)
	if canonicalHash(a) != canonicalHash(b) {
		t.Fatal("distill not idempotent")
	}
}

func TestDistillRequiresData(t *testing.T) {
	t.Parallel()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Distill(); err == nil {
		t.Fatal("expected error")
	}
}
