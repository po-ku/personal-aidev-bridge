package cursor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/axsh/arctic-tern/shared/libs/go/codingagent"
)

// turnTimeout is the case-C limit from the testing rules (3 seconds).
const turnTimeout = 3 * time.Second

// writeFakeCLI writes an executable shell script that stands in for the agent CLI.
// body runs after the "#!/bin/sh" line and receives the CLI arguments as "$@".
func writeFakeCLI(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "agent")
	script := "#!/bin/sh\n" + body + "\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake CLI: %v", err)
	}
	return path
}

// replayFixture returns a fake CLI body that prints a captured stream-json file.
func replayFixture(t *testing.T, name string) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("testdata", "stream", name))
	if err != nil {
		t.Fatalf("resolve fixture %s: %v", name, err)
	}
	return "cat " + abs
}

// drainTurn reads one turn until its channel closes. It fails the test if the turn takes longer than limit.
func drainTurn(t *testing.T, ch <-chan codingagent.StreamEvent, limit time.Duration) []codingagent.StreamEvent {
	t.Helper()
	var events []codingagent.StreamEvent
	deadline := time.After(limit)
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				return events
			}
			events = append(events, ev)
		case <-deadline:
			t.Fatalf("turn did not finish within %s; events so far: %+v", limit, events)
		}
	}
}

// eventKinds returns the types of the events in order.
func eventKinds(events []codingagent.StreamEvent) []codingagent.EventType {
	kinds := make([]codingagent.EventType, 0, len(events))
	for _, ev := range events {
		kinds = append(kinds, ev.Type)
	}
	return kinds
}

// newSession creates a session through the public API, with the given CLI and work dir.
func newSession(t *testing.T, cliPath, workDir string) (*CursorAdapter, codingagent.Session) {
	t.Helper()
	adapter := New(&codingagent.AdapterConfig{}, cliPath)
	t.Cleanup(func() { _ = adapter.Close() })
	sess, err := adapter.CreateSession(context.Background(), codingagent.WithWorkDir(workDir))
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	return adapter, sess
}

// TestSession_SendStreamsEvents checks that a turn streams the events of the captured output
// and that the chat ID reported by the stream becomes the session ID.
func TestSession_SendStreamsEvents(t *testing.T) {
	cli := writeFakeCLI(t, replayFixture(t, "text_only.jsonl"))
	_, sess := newSession(t, cli, t.TempDir())

	ch, err := sess.Send(context.Background(), "Reply with exactly the word PONG.")
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	events := drainTurn(t, ch, turnTimeout)

	want := []codingagent.EventType{
		codingagent.EventSystem, codingagent.EventText, codingagent.EventText, codingagent.EventResult,
	}
	if got := eventKinds(events); !slices.Equal(got, want) {
		t.Fatalf("event kinds = %v, want %v", got, want)
	}
	if got, want := sess.ID(), "69d53f9e-a1ae-4371-ad98-cb823ae459bd"; got != want {
		t.Fatalf("session ID after the turn = %q, want the chat ID %q", got, want)
	}
}

// TestSession_SecondTurnResumes checks the state transition: the first turn stores the chat ID,
// and the second turn passes it to the CLI with --resume.
func TestSession_SecondTurnResumes(t *testing.T) {
	argsLog := filepath.Join(t.TempDir(), "args.log")
	body := fmt.Sprintf("for a in \"$@\"; do printf '%%s\\n' \"$a\"; done >> %q\necho END >> %q\n%s",
		argsLog, argsLog, replayFixture(t, "text_only.jsonl"))
	cli := writeFakeCLI(t, body)
	_, sess := newSession(t, cli, t.TempDir())

	for _, msg := range []string{"first", "second"} {
		ch, err := sess.Send(context.Background(), msg)
		if err != nil {
			t.Fatalf("Send(%q): %v", msg, err)
		}
		drainTurn(t, ch, turnTimeout)
	}

	raw, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatalf("read args log: %v", err)
	}
	// The fake CLI writes one argument per line, then END, for each run.
	turns := strings.Split(string(raw), "END\n")
	turns = turns[:len(turns)-1] // the text after the last END is empty
	if len(turns) != 2 {
		t.Fatalf("CLI ran %d times, want 2", len(turns))
	}
	first := strings.Fields(turns[0])
	second := strings.Fields(turns[1])
	if slices.Contains(first, "--resume") {
		t.Errorf("first turn passed --resume: %q", first)
	}
	i := slices.Index(second, "--resume")
	if i < 0 || i+1 >= len(second) || second[i+1] != "69d53f9e-a1ae-4371-ad98-cb823ae459bd" {
		t.Errorf("second turn args %q do not resume the chat ID", second)
	}
}

// TestSession_ConcurrentSendRejected checks that a second Send during a running turn is refused.
func TestSession_ConcurrentSendRejected(t *testing.T) {
	// exec replaces the shell with sleep, so killing the process stops the turn at once.
	cli := writeFakeCLI(t, "exec sleep 30")
	adapter, sess := newSession(t, cli, t.TempDir())

	ch, err := sess.Send(context.Background(), "long")
	if err != nil {
		t.Fatalf("first Send: %v", err)
	}
	if _, err := sess.Send(context.Background(), "again"); !errors.Is(err, ErrTurnInProgress) {
		t.Fatalf("second Send error = %v, want ErrTurnInProgress", err)
	}

	_ = adapter.Close()
	drainTurn(t, ch, turnTimeout)
}

// TestAdapter_CloseKillsRunningTurn checks that Close stops a running turn: the stream ends
// with an error event and the channel closes within the case-C limit.
func TestAdapter_CloseKillsRunningTurn(t *testing.T) {
	cli := writeFakeCLI(t, "exec sleep 30")
	adapter, sess := newSession(t, cli, t.TempDir())

	ch, err := sess.Send(context.Background(), "long")
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	start := time.Now()
	if err := adapter.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	events := drainTurn(t, ch, turnTimeout)

	if elapsed := time.Since(start); elapsed > turnTimeout {
		t.Fatalf("turn ended after %s, want within %s", elapsed, turnTimeout)
	}
	if len(events) == 0 || events[len(events)-1].Type != codingagent.EventError {
		t.Fatalf("events = %v, want the last one to be an error", eventKinds(events))
	}
}

// TestSession_WorkDirRequired checks that a turn without a work directory is refused before any process starts.
func TestSession_WorkDirRequired(t *testing.T) {
	cli := writeFakeCLI(t, "echo should-not-run; exit 1")
	adapter := New(&codingagent.AdapterConfig{}, cli)
	t.Cleanup(func() { _ = adapter.Close() })
	sess, err := adapter.CreateSession(context.Background())
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	if _, err := sess.Send(context.Background(), "hi"); err == nil || !strings.Contains(err.Error(), "work dir is required") {
		t.Fatalf("Send error = %v, want work dir is required", err)
	}
}
