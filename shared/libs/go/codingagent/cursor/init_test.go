package cursor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/axsh/arctic-tern/shared/libs/go/codingagent"
	"github.com/axsh/arctic-tern/shared/libs/go/logger"
)

// TestRegister_CLIAbsentIsSkipped checks that no cursor agent is created when the CLI is not on PATH.
func TestRegister_CLIAbsentIsSkipped(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	for _, agent := range codingagent.CreateAll(&codingagent.AdapterConfig{}) {
		if agent.Name() == agentName {
			t.Fatalf("cursor agent was created without the CLI on PATH")
		}
	}
}

// warnRecorder is a logger.Logger that records Warn messages only.
type warnRecorder struct {
	warns []string
}

func (w *warnRecorder) Trace(string, ...any)                    {}
func (w *warnRecorder) Debug(string, ...any)                    {}
func (w *warnRecorder) Info(string, ...any)                     {}
func (w *warnRecorder) Warn(msg string, _ ...any)               { w.warns = append(w.warns, msg) }
func (w *warnRecorder) Error(string, ...any)                    {}
func (w *warnRecorder) WithFields(map[string]any) logger.Logger { return w }
func (w *warnRecorder) WithComponent(string) logger.Logger      { return w }

// TestRegister_CLIAbsentLogsWarning checks that a skipped cursor agent leaves a warning,
// so that "unknown agent: cursor" can be traced back to a missing CLI on PATH.
func TestRegister_CLIAbsentLogsWarning(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	rec := &warnRecorder{}

	codingagent.CreateAll(&codingagent.AdapterConfig{Logger: rec})

	if len(rec.warns) == 0 {
		t.Fatal("expected a warning when the Cursor CLI is not on PATH")
	}
}

// TestRegister_CLIPresentCreatesAgent checks that the registered factory creates the adapter
// when an executable named "agent" is on PATH. This also proves the init() registration happened.
func TestRegister_CLIPresentCreatesAgent(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "agent"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("write fake agent: %v", err)
	}
	t.Setenv("PATH", dir)

	var found codingagent.CodingAgent
	for _, agent := range codingagent.CreateAll(&codingagent.AdapterConfig{}) {
		if agent.Name() == agentName {
			found = agent
		}
	}
	if found == nil {
		t.Fatal("cursor agent was not created although agent is on PATH")
	}
}
