package notify

import (
	"context"
	"errors"
	"sync"
	"testing"
)

type recordingNotifier struct {
	mu   sync.Mutex
	evs  []Event
	err  error
	name string
}

func (r *recordingNotifier) Notify(_ context.Context, ev Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.evs = append(r.evs, ev)
	return r.err
}

func TestFanOut_DeliversToAllAndJoinsErrors(t *testing.T) {
	ev := Event{Kind: EventTurnCompleted, SessionID: "S1"}

	a := &recordingNotifier{name: "a"}
	b := &recordingNotifier{name: "b"}
	f := FanOut{a, b}
	if err := f.Notify(context.Background(), ev); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if len(a.evs) != 1 || a.evs[0].SessionID != "S1" {
		t.Fatalf("a received %+v", a.evs)
	}
	if len(b.evs) != 1 || b.evs[0].SessionID != "S1" {
		t.Fatalf("b received %+v", b.evs)
	}

	a.err = errors.New("a-fail")
	b.err = errors.New("b-fail")
	a.evs, b.evs = nil, nil
	err := f.Notify(context.Background(), ev)
	if err == nil {
		t.Fatal("expected joined error")
	}
	if !errors.Is(err, a.err) || !errors.Is(err, b.err) {
		t.Fatalf("joined error missing parts: %v", err)
	}
	if len(a.evs) != 1 || len(b.evs) != 1 {
		t.Fatalf("both notifiers must be called despite errors: a=%d b=%d", len(a.evs), len(b.evs))
	}
}

func TestFanOut_SkipsNilAndEmpty(t *testing.T) {
	a := &recordingNotifier{}
	f := FanOut{nil, a, nil}
	if err := f.Notify(context.Background(), Event{SessionID: "S1"}); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if len(a.evs) != 1 {
		t.Fatalf("got %d events, want 1", len(a.evs))
	}

	var empty FanOut
	if err := empty.Notify(context.Background(), Event{SessionID: "S1"}); err != nil {
		t.Fatalf("empty FanOut: %v", err)
	}
}
