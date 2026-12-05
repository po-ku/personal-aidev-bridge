// Package cursor adapts the Cursor Headless CLI (`agent -p`) to the arctic-tern
// codingagent interfaces. Each turn runs one CLI process and streams its
// stream-json output as codingagent.StreamEvent values.
package cursor

import (
	"context"
	"os/exec"
	"sync"

	"github.com/axsh/arctic-tern/shared/libs/go/codingagent"
	"github.com/axsh/arctic-tern/shared/libs/go/logger"
)

// CursorAdapter is a CodingAgent that runs the Cursor Headless CLI once per turn.
type CursorAdapter struct {
	cliPath string
	config  *codingagent.AdapterConfig
	logger  logger.Logger

	mu      sync.Mutex
	running map[*exec.Cmd]struct{}
}

// compile-time interface compliance check
var _ codingagent.CodingAgent = (*CursorAdapter)(nil)

// New creates a CursorAdapter that launches cliPath for each turn.
func New(cfg *codingagent.AdapterConfig, cliPath string) *CursorAdapter {
	log := cfg.Logger
	if log == nil {
		log = logger.NewDefault(logger.LevelInfo)
	}
	return &CursorAdapter{
		cliPath: cliPath,
		config:  cfg,
		logger:  log.WithComponent(agentName),
		running: make(map[*exec.Cmd]struct{}),
	}
}

// Name returns "cursor".
func (a *CursorAdapter) Name() string { return agentName }

// CreateSession creates an in-memory session. No process is started until Send.
func (a *CursorAdapter) CreateSession(_ context.Context, opts ...codingagent.SessionOption) (codingagent.Session, error) {
	cfg := codingagent.NewSessionConfig(opts...)
	codingagent.ApplyDefaults(cfg, a.config)

	a.logger.Debug("cursor session created",
		"work_dir", cfg.WorkDir,
		"sandbox_mode", codingagent.EffectiveSandboxMode(cfg.SandboxMode),
		"resume", cfg.AgentSessionID != "")
	return &cursorSession{adapter: a, cfg: cfg, chatID: cfg.AgentSessionID}, nil
}

// Close kills every running turn process and clears the registry.
func (a *CursorAdapter) Close() error {
	a.mu.Lock()
	procs := make([]*exec.Cmd, 0, len(a.running))
	for cmd := range a.running {
		procs = append(procs, cmd)
	}
	a.running = make(map[*exec.Cmd]struct{})
	a.mu.Unlock()

	a.logger.Debug("closing cursor adapter", "running", len(procs))
	for _, cmd := range procs {
		killTurn(cmd)
	}
	return nil
}

func (a *CursorAdapter) track(cmd *exec.Cmd) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.running[cmd] = struct{}{}
}

func (a *CursorAdapter) untrack(cmd *exec.Cmd) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.running, cmd)
}
