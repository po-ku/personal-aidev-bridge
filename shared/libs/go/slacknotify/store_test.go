package slacknotify

import (
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestStore_GetPutReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "threads.yaml")
	s := NewStore(path)

	if _, ok, err := s.Get("/ws", "S1"); err != nil || ok {
		t.Fatalf("missing file: ok=%v err=%v", ok, err)
	}

	rec := ThreadRecord{WorkDir: "/ws", SessionID: "S1", Channel: "C1", ThreadTS: "1.1"}
	if err := s.Put(rec); err != nil {
		t.Fatalf("Put: %v", err)
	}
	got, ok, err := s.Get("/ws", "S1")
	if err != nil || !ok {
		t.Fatalf("Get: ok=%v err=%v", ok, err)
	}
	if got != rec {
		t.Fatalf("got %+v want %+v", got, rec)
	}

	if err := s.Put(ThreadRecord{WorkDir: "/ws", SessionID: "S2", Channel: "C1", ThreadTS: "2.2"}); err != nil {
		t.Fatalf("Put S2: %v", err)
	}
	if _, ok, _ := s.Get("/ws", "S2"); !ok {
		t.Fatal("S2 missing")
	}
	if got, _, _ := s.Get("/ws", "S1"); got.ThreadTS != "1.1" {
		t.Fatalf("S1 changed: %+v", got)
	}

	if err := s.Put(ThreadRecord{WorkDir: "/ws", SessionID: "S1", Channel: "C1", ThreadTS: "9.9"}); err != nil {
		t.Fatalf("overwrite: %v", err)
	}
	if got, _, _ := s.Get("/ws", "S1"); got.ThreadTS != "9.9" {
		t.Fatalf("overwrite failed: %+v", got)
	}

	s2 := NewStore(path)
	got, ok, err = s2.Get("/ws", "S1")
	if err != nil || !ok || got.ThreadTS != "9.9" {
		t.Fatalf("reload: %+v ok=%v err=%v", got, ok, err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var fd fileData
	if err := yaml.Unmarshal(raw, &fd); err != nil {
		t.Fatalf("parse yaml: %v", err)
	}
	if len(fd.Threads) != 2 {
		t.Fatalf("threads = %d", len(fd.Threads))
	}
}
