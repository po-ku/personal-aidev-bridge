package cursor

import (
	"context"
	"errors"
	"sync"

	"github.com/axsh/arctic-tern/shared/libs/go/codingagent"
)

// ErrTurnInProgress is returned when Send is called while a turn is still streaming.
var ErrTurnInProgress = errors.New("cursor: a turn is already in progress")

// ErrSessionClosed is returned when Send is called after Close.
var ErrSessionClosed = errors.New("cursor: session is closed")

// cursorSession is a codingagent.Session. Each turn is one CLI process; the Cursor chat ID
// is kept so that the next turn resumes the same chat.
type cursorSession struct {
	adapter *CursorAdapter
	cfg     *codingagent.SessionConfig

	mu         sync.Mutex
	chatID     string             // Cursor chat ID; empty until the first turn reports it
	busy       bool               // true from Send until the turn's process has exited
	closed     bool               // true after Close
	cancelTurn context.CancelFunc // stops the running turn; nil when idle
}

// Send starts one turn. The returned channel is closed when the turn ends.
func (s *cursorSession) Send(ctx context.Context, message string) (<-chan codingagent.StreamEvent, error) {
	s.mu.Lock()
	switch {
	case s.closed:
		s.mu.Unlock()
		return nil, ErrSessionClosed
	case s.busy:
		s.mu.Unlock()
		return nil, ErrTurnInProgress
	}
	s.busy = true
	resumeID := s.chatID
	turnCtx, cancel := context.WithCancel(ctx)
	s.cancelTurn = cancel
	s.mu.Unlock()

	args := buildArgs(s.cfg, resumeID, message)
	ch, err := runTurn(turnCtx, s.adapter, s.cfg, args, s.onChatID, s.onDone)
	if err != nil {
		s.onDone()
		cancel()
		return nil, err
	}
	return ch, nil
}

// ID returns the Cursor chat ID (or the configured AgentSessionID before the first turn reports one).
func (s *cursorSession) ID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.chatID
}

// Close marks the session closed and stops a running turn. The turn's channel closes after the process ends.
func (s *cursorSession) Close() error {
	s.mu.Lock()
	s.closed = true
	cancel := s.cancelTurn
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return nil
}

// onChatID stores the chat ID the first time it is reported. A later turn never replaces it.
func (s *cursorSession) onChatID(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.chatID == "" {
		s.chatID = id
	}
}

// onDone marks the turn as finished and releases its context.
func (s *cursorSession) onDone() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.busy = false
	if s.cancelTurn != nil {
		s.cancelTurn()
		s.cancelTurn = nil
	}
}
