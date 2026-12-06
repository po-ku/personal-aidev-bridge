package repo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSkillsWorkspaceCloseManifest locks the workspace-close capability so
// merge-check / scan / policy / audit / restart / tt close steps stay present.
func TestSkillsWorkspaceCloseManifest(t *testing.T) {
	root := repoRoot(t)
	path := filepath.Join(root, "prompts/manifest/code_content/capabilities/workspace-close.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read workspace-close.md: %v", err)
	}
	text := string(raw)

	front, body, ok := splitManifestFrontmatter(text)
	if !ok {
		t.Fatal("workspace-close.md: missing YAML frontmatter delimited by ---")
	}
	if !strings.Contains(front, "kind: capability") {
		t.Error("frontmatter: want kind: capability")
	}
	if !strings.Contains(front, "id: workspace-close") {
		t.Error("frontmatter: want id: workspace-close")
	}

	required := []string{
		"check_pr_merged.sh",
		"restart_root_apps.sh",
		"scan_local_assets.sh",
		"bin/policy",
		"bin/audit",
		"tt close",
		"確認",
		"cp",
		"exists",
		"cp -a",
	}
	for _, want := range required {
		if !strings.Contains(body, want) {
			t.Errorf("body: missing required text %q", want)
		}
	}

	if !strings.Contains(body, "exists=false") {
		t.Error(`body: must mention exists=false before copy`)
	}

	if strings.Contains(strings.ToLower(body), "tt workspace-close") {
		t.Error(`body: must not instruct a new "tt workspace-close" subcommand`)
	}
}
