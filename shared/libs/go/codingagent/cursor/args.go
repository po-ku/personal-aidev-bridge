package cursor

import "github.com/axsh/arctic-tern/shared/libs/go/codingagent"

// buildArgs returns argv (without the program name) for one non-interactive turn.
// resumeID is empty for the first turn of a session.
//
// Permission mapping (verified with the CLI in Step 0):
//   - read-only (and any unknown or empty mode): --mode ask, which refuses edits.
//     --sandbox enabled is not used because the sandbox cannot start on some hosts (AppArmor).
//   - workspace-write: no extra flag, so the CLI's default permissions apply.
//   - danger-full-access: --force, which runs every command without confirmation.
func buildArgs(cfg *codingagent.SessionConfig, resumeID, message string) []string {
	args := []string{
		"-p",
		"--output-format", "stream-json",
		"--stream-partial-output",
		"--workspace", cfg.WorkDir,
	}
	if cfg.Model != "" {
		args = append(args, "--model", cfg.Model)
	}
	if resumeID != "" {
		args = append(args, "--resume", resumeID)
	}
	switch codingagent.EffectiveSandboxMode(cfg.SandboxMode) {
	case codingagent.SandboxModeWorkspaceWrite:
		// CLI default permissions.
	case codingagent.SandboxModeDangerFullAccess:
		args = append(args, "--force")
	default:
		args = append(args, "--mode", "ask")
	}
	// "--" ends option parsing so a message starting with "-" is not read as a flag.
	return append(args, "--", message)
}
