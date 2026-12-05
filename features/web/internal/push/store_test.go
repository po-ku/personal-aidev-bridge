package push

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
		t.Fatalf("len = %d, want 0", len(list))
	}
}

func TestStore_AddListRemovePersists(t *testing.T) {
	p := filepath.Join(t.TempDir(), "subs.yaml")
	s := NewStore(p)

	sub := Subscription{
		Endpoint: "https://push.example/abc",
		Keys:     Keys{P256dh: "p256", Auth: "auth"},
	}
	if err := s.Add(sub); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := s.Add(sub); err != nil { // duplicate endpoint replaces
		t.Fatalf("Add duplicate: %v", err)
	}

	reloaded := NewStore(p)
	list, err := reloaded.List()
	if err != nil || len(list) != 1 || list[0].Endpoint != sub.Endpoint {
		t.Fatalf("reload list = %+v err=%v", list, err)
	}

	if err := reloaded.RemoveByEndpoint(sub.Endpoint); err != nil {
		t.Fatalf("RemoveByEndpoint: %v", err)
	}
	list, err = NewStore(p).List()
	if err != nil || len(list) != 0 {
		t.Fatalf("after remove list = %+v err=%v", list, err)
	}
}

func TestStore_Validation(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "subs.yaml"))
	if err := s.Add(Subscription{}); !errors.Is(err, ErrInvalidSubscription) {
		t.Fatalf("empty err = %v, want ErrInvalidSubscription", err)
	}
	if err := s.RemoveByEndpoint("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing remove err = %v, want ErrNotFound", err)
	}
}
