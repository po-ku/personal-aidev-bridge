package repo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadmeOnboarding(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatalf("read README.md: %v", err)
	}
	body := string(raw)

	headings := []string{
		"## セキュリティ前提",
		"## 導入前提",
		"## ビルド",
		"## 設定",
		"## 起動",
		"## ワークスペース",
		"## トラブルシュート",
		"## Slack 通知",
		"## Web Push 通知",
	}
	for _, h := range headings {
		if !strings.Contains(body, h) {
			t.Errorf("README.md missing heading %q", h)
		}
	}

	mustContain := []string{
		"Tailscale",
		"同一 tailnet",
		"インターネット",
		"想定外",
		"セキュリティ懸念",
		"共有トークン",
		"代わりにはならない",
		"loopback",
		"PAB_WEB_TOKEN",
		"scripts/process/build.sh",
		"scripts/utils/restart_root_apps.sh",
		"healthz",
		"settings/workspaces.yaml",
		"settings/example",
	}
	for _, s := range mustContain {
		if !strings.Contains(body, s) {
			t.Errorf("README.md missing required phrase %q", s)
		}
	}

	forbidden := []string{
		"Tailscale Funnel",
		"インターネットに公開する手順",
		"ポートを開放して公開",
	}
	for _, s := range forbidden {
		if strings.Contains(body, s) {
			t.Errorf("README.md must not contain public-exposure guidance %q", s)
		}
	}

	for _, rel := range []string{
		"settings/example/agentd.yaml",
		"settings/example/web.yaml",
		"settings/example/workspaces.yaml",
	} {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Errorf("missing example file %s: %v", rel, err)
		}
	}

	ignoreRaw, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil {
		t.Fatalf("read .gitignore: %v", err)
	}
	if !strings.Contains(string(ignoreRaw), "settings/workspaces.yaml") {
		t.Errorf(".gitignore must list settings/workspaces.yaml")
	}
}
