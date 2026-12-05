package cursor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/axsh/arctic-tern/shared/libs/go/codingagent"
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
