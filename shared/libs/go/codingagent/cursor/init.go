package cursor

import (
	"os"
	"os/exec"

	"github.com/axsh/arctic-tern/shared/libs/go/codingagent"
)

// agentName is the name this adapter is registered under.
const agentName = "cursor"

func init() {
	codingagent.Register(agentName, func(cfg *codingagent.AdapterConfig) (codingagent.CodingAgent, error) {
		path, ok := lookupCLI()
		if !ok {
			// Skip registration (arctic-tern contract), but leave a trace: otherwise the only
			// symptom is "unknown agent: cursor" from POST /api/v1/sessions.
			if cfg != nil && cfg.Logger != nil {
				cfg.Logger.Warn("cursor agent not registered: neither \"agent\" nor \"cursor-agent\" found on PATH",
					"path", os.Getenv("PATH"))
			}
			return nil, nil
		}
		return New(cfg, path), nil
	})
}

// lookupCLI returns the first of "agent" and "cursor-agent" found on PATH.
func lookupCLI() (string, bool) {
	for _, name := range []string{"agent", "cursor-agent"} {
		if p, err := exec.LookPath(name); err == nil {
			return p, true
		}
	}
	return "", false
}
