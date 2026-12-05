package cursor

import (
	"slices"
	"testing"

	"github.com/axsh/arctic-tern/shared/libs/go/codingagent"
)

// TestBuildArgs checks the full argv for each sandbox mode and option.
// The permission mapping follows the approved plan, revised after Step 0:
// --sandbox enabled fails on hosts where the sandbox cannot start (AppArmor),
// so read-only uses --mode ask and danger-full-access uses --force.
func TestBuildArgs(t *testing.T) {
	base := []string{"-p", "--output-format", "stream-json", "--stream-partial-output", "--workspace", "/w"}

	cases := []struct {
		name     string
		cfg      codingagent.SessionConfig
		resumeID string
		message  string
		want     []string
	}{
		{
			name:    "default sandbox mode is read-only",
			cfg:     codingagent.SessionConfig{WorkDir: "/w"},
			message: "hi",
			want:    append(slices.Clone(base), "--mode", "ask", "--", "hi"),
		},
		{
			name:    "read-only uses ask mode",
			cfg:     codingagent.SessionConfig{WorkDir: "/w", SandboxMode: codingagent.SandboxModeReadOnly},
			message: "hi",
			want:    append(slices.Clone(base), "--mode", "ask", "--", "hi"),
		},
		{
			name:    "workspace-write keeps the CLI default permissions",
			cfg:     codingagent.SessionConfig{WorkDir: "/w", SandboxMode: codingagent.SandboxModeWorkspaceWrite},
			message: "hi",
			want:    append(slices.Clone(base), "--", "hi"),
		},
		{
			name:    "danger-full-access forces every command",
			cfg:     codingagent.SessionConfig{WorkDir: "/w", SandboxMode: codingagent.SandboxModeDangerFullAccess},
			message: "hi",
			want:    append(slices.Clone(base), "--force", "--", "hi"),
		},
		{
			name:     "resume passes the chat id",
			cfg:      codingagent.SessionConfig{WorkDir: "/w", SandboxMode: codingagent.SandboxModeWorkspaceWrite},
			resumeID: "chat-1",
			message:  "hi",
			want:     append(slices.Clone(base), "--resume", "chat-1", "--", "hi"),
		},
		{
			name:    "cursor model id is passed through",
			cfg:     codingagent.SessionConfig{WorkDir: "/w", Model: "gpt-5", SandboxMode: codingagent.SandboxModeWorkspaceWrite},
			message: "hi",
			want:    append(slices.Clone(base), "--model", "gpt-5", "--", "hi"),
		},
		{
			name:    "llm gateway default gpt-4o is omitted so CLI uses Auto",
			cfg:     codingagent.SessionConfig{WorkDir: "/w", Model: "gpt-4o", SandboxMode: codingagent.SandboxModeWorkspaceWrite},
			message: "hi",
			want:    append(slices.Clone(base), "--", "hi"),
		},
		{
			name:    "a message starting with a hyphen stays a message",
			cfg:     codingagent.SessionConfig{WorkDir: "/w", SandboxMode: codingagent.SandboxModeWorkspaceWrite},
			message: "-rf /",
			want:    append(slices.Clone(base), "--", "-rf /"),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := buildArgs(&tc.cfg, tc.resumeID, tc.message)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("buildArgs() =\n  %q\nwant\n  %q", got, tc.want)
			}
		})
	}
}
