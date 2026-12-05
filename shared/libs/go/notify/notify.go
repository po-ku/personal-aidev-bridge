package notify

import (
	"context"
	"fmt"
	"time"
)

// EventKind is the kind of notification event.
type EventKind string

const (
	EventTurnCompleted EventKind = "turn_completed"
	EventTurnFailed    EventKind = "turn_failed"
)

// Event is a cross-feature notification payload shared by web and future slack.
type Event struct {
	Kind       EventKind `json:"kind"`
	SessionID  string    `json:"session_id"`
	WorkDir    string    `json:"work_dir,omitempty"`
	Summary    string    `json:"summary,omitempty"`
	OccurredAt time.Time `json:"occurred_at"`
}

// Title returns a short notification title for the event kind.
func (e Event) Title() string {
	switch e.Kind {
	case EventTurnCompleted:
		return "Turn completed"
	case EventTurnFailed:
		return "Turn failed"
	default:
		return "Notification"
	}
}

// Body returns a short notification body for the event.
func (e Event) Body() string {
	if e.Summary != "" {
		return fmt.Sprintf("Session %s: %s", e.SessionID, e.Summary)
	}
	return fmt.Sprintf("Session %s", e.SessionID)
}

// Notifier delivers notification events to one or more channels.
type Notifier interface {
	Notify(ctx context.Context, ev Event) error
}

// NopNotifier discards all events.
type NopNotifier struct{}

// Notify implements Notifier.
func (NopNotifier) Notify(context.Context, Event) error { return nil }
