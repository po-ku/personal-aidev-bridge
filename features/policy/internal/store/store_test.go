package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreLookupEmpty(t *testing.T) {
	t.Parallel()
	s := openTemp(t)
	_, found, err := s.Lookup("vapid_env")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if found {
		t.Fatal("expected not found")
	}
}

func TestStoreUpsertAndLookup(t *testing.T) {
	t.Parallel()
	s := openTemp(t)
	got, err := s.Upsert(PolicyRecord{
		Category: "vapid_env",
		PathGlob: "tmp/vapid.env",
		Action:   ActionAsk,
		Reason:   "test",
	})
	if err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	if got.UUID == "" || got.UpdatedAt == "" {
		t.Fatalf("missing uuid/updated_at: %+v", got)
	}
	look, found, err := s.Lookup("vapid_env")
	if err != nil || !found {
		t.Fatalf("Lookup: found=%v err=%v", found, err)
	}
	if look.UUID != got.UUID || look.Action != ActionAsk {
		t.Fatalf("lookup mismatch: %+v", look)
	}
	updated, err := s.Upsert(PolicyRecord{
		Category: "vapid_env",
		PathGlob: "tmp/vapid.env",
		Action:   ActionAutoCopy,
		Reason:   "next auto",
	})
	if err != nil {
		t.Fatalf("Upsert update: %v", err)
	}
	if updated.UUID != got.UUID {
		t.Fatalf("uuid changed: %s -> %s", got.UUID, updated.UUID)
	}
	if updated.Action != ActionAutoCopy {
		t.Fatalf("action=%s", updated.Action)
	}
}

func TestStoreInvalidAction(t *testing.T) {
	t.Parallel()
	s := openTemp(t)
	_, err := s.Upsert(PolicyRecord{Category: "x", Action: "copy"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestEnsureDataFromCorpus(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	chunkDir := filepath.Join(root, "corpus", "policies")
	if err := os.MkdirAll(chunkDir, 0o755); err != nil {
		t.Fatal(err)
	}
	chunk := `[{"uuid":"471b9eb6-52d6-4cac-8a2d-414e73b65f4d","category":"vapid_env","path_glob":"tmp/vapid.env","action":"ask","reason":"seed","updated_at":"2026-12-06T00:00:00Z"}]`
	if err := os.WriteFile(filepath.Join(chunkDir, "chunk-0000.json"), []byte(chunk), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	p, found, err := s.Lookup("vapid_env")
	if err != nil || !found {
		t.Fatalf("Lookup seed: found=%v err=%v", found, err)
	}
	if p.Action != ActionAsk {
		t.Fatalf("action=%s", p.Action)
	}
}

func openTemp(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}
