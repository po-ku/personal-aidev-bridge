package notify

import (
	"context"
	"testing"
	"time"
)

func TestEvent_TitleAndBody(t *testing.T) {
	completed := Event{
		Kind:       EventTurnCompleted,
		SessionID:  "S1",
		Summary:    "done",
		OccurredAt: time.Now().UTC(),
	}
	if got := completed.Title(); got != "Turn completed" {
		t.Fatalf("Title() = %q, want %q", got, "Turn completed")
	}
	if got := completed.Body(); got != "Session S1: done" {
		t.Fatalf("Body() = %q, want %q", got, "Session S1: done")
	}

	failed := Event{Kind: EventTurnFailed, SessionID: "S2"}
	if got := failed.Title(); got != "Turn failed" {
		t.Fatalf("Title() = %q, want %q", got, "Turn failed")
	}
	if got := failed.Body(); got != "Session S2" {
		t.Fatalf("Body() = %q, want %q", got, "Session S2")
	}
}

func TestNopNotifier_Notify(t *testing.T) {
	var n NopNotifier
	if err := n.Notify(context.Background(), Event{Kind: EventTurnCompleted, SessionID: "S1"}); err != nil {
		t.Fatalf("NopNotifier.Notify: %v", err)
	}
}
