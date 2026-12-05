package repo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSkillsPRPrepareManifest locks the pr-prepare capability manifest so the
// required PR-prepare workflow steps cannot be dropped from the canonical source.
func TestSkillsPRPrepareManifest(t *testing.T) {
	root := repoRoot(t)
	path := filepath.Join(root, "prompts/manifest/code_content/capabilities/pr-prepare.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read pr-prepare.md: %v", err)
	}
	text := string(raw)

	front, body, ok := splitManifestFrontmatter(text)
	if !ok {
		t.Fatal("pr-prepare.md: missing YAML frontmatter delimited by ---")
	}

	if !strings.Contains(front, "kind: capability") {
		t.Error("frontmatter: want kind: capability")
	}
	if !strings.Contains(front, "id: pr-prepare") {
		t.Error("frontmatter: want id: pr-prepare")
	}

	lowerBody := strings.ToLower(body)
	required := []string{
		"bugbot",
		"full repository path:",
		"diff: branch changes",
		"high",
		"{{procedure:create-pull-request}}",
	}
	for _, want := range required {
		if !strings.Contains(lowerBody, strings.ToLower(want)) {
			t.Errorf("body: missing required text %q", want)
		}
	}

	// Target-omission defaults to current workspace (REQ-P1).
	hasCurrentHint := strings.Contains(body, "カレント") ||
		strings.Contains(lowerBody, "current") ||
		strings.Contains(body, "省略")
	if !hasCurrentHint {
		t.Error(`body: want current-workspace default hint ("カレント", "current", or "省略")`)
	}

	// Unfixed high findings require explicit user permission before PR (REQ-P3).
	hasWaiverHint := strings.Contains(body, "許可") ||
		strings.Contains(lowerBody, "waiver") ||
		strings.Contains(lowerBody, "explicit")
	if !hasWaiverHint {
		t.Error(`body: want unfixed-high waiver hint ("許可", "waiver", or "explicit")`)
	}

	if strings.Contains(lowerBody, "tt pr-prepare") {
		t.Error(`body: must not instruct a new "tt pr-prepare" subcommand (REQ-C2)`)
	}
}

func splitManifestFrontmatter(text string) (front, body string, ok bool) {
	const delim = "---"
	if !strings.HasPrefix(strings.TrimSpace(text), delim) {
		return "", "", false
	}
	rest := strings.TrimSpace(text)
	rest = strings.TrimPrefix(rest, delim)
	end := strings.Index(rest, "\n"+delim)
	if end < 0 {
		return "", "", false
	}
	front = rest[:end]
	body = strings.TrimSpace(rest[end+len("\n"+delim):])
	return front, body, true
}
