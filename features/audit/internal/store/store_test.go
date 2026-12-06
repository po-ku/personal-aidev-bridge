package store

import "testing"

func TestAppendAndList(t *testing.T) {
	t.Parallel()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ev, err := s.Append(AuditEvent{
		Branch:   "feat-x",
		Path:     "tmp/vapid.env",
		Category: "vapid_env",
		Decision: "copy",
		Copied:   true,
		Note:     "n",
	})
	if err != nil {
		t.Fatal(err)
	}
	if ev.UUID == "" || ev.At == "" {
		t.Fatalf("missing fields: %+v", ev)
	}
	all, err := s.List("")
	if err != nil || len(all) != 1 {
		t.Fatalf("List all: %v len=%d", err, len(all))
	}
	filt, err := s.List("feat-x")
	if err != nil || len(filt) != 1 {
		t.Fatalf("List branch: %v", err)
	}
	none, err := s.List("other")
	if err != nil || len(none) != 0 {
		t.Fatalf("List other: %v len=%d", err, len(none))
	}
}

func TestAppendRequiresFields(t *testing.T) {
	t.Parallel()
	s, _ := Open(t.TempDir())
	_, err := s.Append(AuditEvent{Branch: "b"})
	if err == nil {
		t.Fatal("expected error")
	}
}
