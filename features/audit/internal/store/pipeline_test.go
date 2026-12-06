package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuditPipelineStatusDistillPack(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	st, err := s.Status()
	if err != nil {
		t.Fatal(err)
	}
	if st.Dirty {
		t.Fatalf("empty should be clean: %+v", st)
	}
	ev, err := s.Append(AuditEvent{
		Branch:   "feat-x",
		Path:     "tmp/vapid.env",
		Category: "vapid_env",
		Decision: "skip",
	})
	if err != nil {
		t.Fatal(err)
	}
	st, err = s.Status()
	if err != nil || !st.Dirty {
		t.Fatalf("dirty after append: %+v err=%v", st, err)
	}
	if err := s.Distill(); err != nil {
		t.Fatal(err)
	}
	if err := s.Pack(); err != nil {
		t.Fatal(err)
	}
	st, err = s.Status()
	if err != nil || st.Dirty {
		t.Fatalf("clean after pack: %+v err=%v", st, err)
	}
	man, err := os.ReadFile(filepath.Join(root, "corpus", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(man), "placeholder") {
		t.Fatalf("placeholder: %s", man)
	}
	chunk, err := os.ReadFile(filepath.Join(root, "corpus", "events", "chunk-0000.json"))
	if err != nil {
		t.Fatal(err)
	}
	var list []AuditEvent
	if err := json.Unmarshal(chunk, &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].UUID != ev.UUID {
		t.Fatalf("list=%+v", list)
	}
}

func TestAuditDistillRequiresData(t *testing.T) {
	t.Parallel()
	s, _ := Open(t.TempDir())
	if err := s.Distill(); err == nil {
		t.Fatal("expected error")
	}
}
