package workspaces

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestStore_EmptyWhenFileMissing(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "missing.yaml"))
	list, err := s.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("len(list) = %d, want 0", len(list))
	}
}

func TestStore_AddListRemovePersistsAcrossReload(t *testing.T) {
	p := filepath.Join(t.TempDir(), "nested", "workspaces.yaml")
	s := NewStore(p)

	added, err := s.Add(Workspace{Name: "proj-a", Path: "/tmp/ws-a/"})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if added.Path != "/tmp/ws-a" {
		t.Fatalf("cleaned path = %q, want /tmp/ws-a", added.Path)
	}

	// Reload from disk with a new Store instance.
	s2 := NewStore(p)
	list, err := s2.List()
	if err != nil {
		t.Fatalf("List after reload: %v", err)
	}
	if len(list) != 1 || list[0].Name != "proj-a" || list[0].Path != "/tmp/ws-a" {
		t.Fatalf("unexpected list: %+v", list)
	}

	if err := s2.Remove("proj-a"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	list, err = NewStore(p).List()
	if err != nil {
		t.Fatalf("List after remove: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("expected empty list after remove, got %+v", list)
	}
}

func TestStore_ValidationAndDuplicates(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "workspaces.yaml"))

	for _, bad := range []Workspace{
		{Name: "", Path: "/tmp/a"},
		{Name: "a/b", Path: "/tmp/a"},
		{Name: "rel", Path: "relative/path"},
	} {
		if _, err := s.Add(bad); !errors.Is(err, ErrInvalidWorkspace) {
			t.Fatalf("Add(%+v) err = %v, want ErrInvalidWorkspace", bad, err)
		}
	}

	if _, err := s.Add(Workspace{Name: "proj-a", Path: "/tmp/ws-a"}); err != nil {
		t.Fatalf("Add valid: %v", err)
	}
	if _, err := s.Add(Workspace{Name: "proj-a", Path: "/tmp/ws-b"}); !errors.Is(err, ErrDuplicateWorkspace) {
		t.Fatalf("duplicate name err = %v, want ErrDuplicateWorkspace", err)
	}
	if _, err := s.Add(Workspace{Name: "proj-b", Path: "/tmp/ws-a/"}); !errors.Is(err, ErrDuplicateWorkspace) {
		t.Fatalf("duplicate path err = %v, want ErrDuplicateWorkspace", err)
	}
	if err := s.Remove("nonexistent"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("remove nonexistent err = %v, want ErrNotFound", err)
	}
}
