package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTempConfig(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "web.yaml")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("write temp config: %v", err)
	}
	return p
}

func TestLoad_ValidFile(t *testing.T) {
	p := writeTempConfig(t, `
listen_addr: "127.0.0.1:8080"
agentd_url: "http://127.0.0.1:8787"
auth_token_env: "PAB_WEB_TOKEN"
`)
	cfg, err := Load(p)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.ListenAddr != "127.0.0.1:8080" ||
		cfg.AgentdURL != "http://127.0.0.1:8787" ||
		cfg.AuthTokenEnv != "PAB_WEB_TOKEN" ||
		cfg.WorkspacesPath != "settings/workspaces.yaml" ||
		cfg.PushSubscriptionsPath != "settings/push_subscriptions.yaml" ||
		cfg.VAPIDPublicKeyEnv != "PAB_VAPID_PUBLIC_KEY" ||
		cfg.VAPIDPrivateKeyEnv != "PAB_VAPID_PRIVATE_KEY" ||
		cfg.VAPIDSubject != "pab-web-push@example.com" ||
		cfg.SlackBotTokenEnv != "PAB_SLACK_BOT_TOKEN" ||
		cfg.SlackThreadsPath != "settings/slack_threads.yaml" ||
		cfg.SlackChannelID != "" ||
		cfg.SlackAPIURL != "" ||
		cfg.PublicBaseURL != "" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestLoad_PublicBaseURL(t *testing.T) {
	p := writeTempConfig(t, `
listen_addr: "127.0.0.1:8080"
agentd_url: "http://127.0.0.1:8787"
auth_token_env: "PAB_WEB_TOKEN"
public_base_url: "https://pf-poc-dev.tail46268b.ts.net"
`)
	cfg, err := Load(p)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.PublicBaseURL != "https://pf-poc-dev.tail46268b.ts.net" {
		t.Fatalf("PublicBaseURL = %q", cfg.PublicBaseURL)
	}
}

func TestLoad_InvalidPublicBaseURL(t *testing.T) {
	cases := []string{
		"pf-poc-dev.tail46268b.ts.net",
		"ftp://example.com",
		"/relative",
	}
	for _, raw := range cases {
		p := writeTempConfig(t, `
listen_addr: "127.0.0.1:8080"
agentd_url: "http://127.0.0.1:8787"
auth_token_env: "PAB_WEB_TOKEN"
public_base_url: "`+raw+`"
`)
		if _, err := Load(p); err == nil {
			t.Fatalf("expected error for public_base_url %q", raw)
		}
	}
}

func TestLoad_SlackOverrides(t *testing.T) {
	p := writeTempConfig(t, `
listen_addr: "127.0.0.1:8080"
agentd_url: "http://127.0.0.1:8787"
auth_token_env: "PAB_WEB_TOKEN"
slack_bot_token_env: "CUSTOM_SLACK_TOKEN"
slack_channel_id: "C999"
slack_threads_path: "tmp/threads.yaml"
slack_api_url: "http://127.0.0.1:9/chat.postMessage"
`)
	cfg, err := Load(p)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.SlackBotTokenEnv != "CUSTOM_SLACK_TOKEN" ||
		cfg.SlackChannelID != "C999" ||
		cfg.SlackThreadsPath != "tmp/threads.yaml" ||
		cfg.SlackAPIURL != "http://127.0.0.1:9/chat.postMessage" {
		t.Fatalf("slack overrides: %+v", cfg)
	}
}

func TestLoad_UnknownKeyRejected(t *testing.T) {
	p := writeTempConfig(t, `
listen_addr: "127.0.0.1:8080"
agentd_url: "http://127.0.0.1:8787"
auth_token_env: "PAB_WEB_TOKEN"
unknown_field: "oops"
`)
	if _, err := Load(p); err == nil {
		t.Fatal("expected error for unknown YAML key, got nil")
	}
}

func TestLoad_InvalidAgentdURL(t *testing.T) {
	cases := []struct {
		name string
		url  string
	}{
		{name: "empty", url: ""},
		{name: "no scheme", url: "127.0.0.1:8787"},
		{name: "ftp scheme", url: "ftp://127.0.0.1:8787"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := writeTempConfig(t, "listen_addr: \"127.0.0.1:8080\"\nagentd_url: \""+tc.url+"\"\nauth_token_env: \"PAB_WEB_TOKEN\"\n")
			if _, err := Load(p); err == nil {
				t.Fatalf("expected error for agentd_url=%q, got nil", tc.url)
			}
		})
	}
}

func TestLoad_InvalidListenAddr(t *testing.T) {
	p := writeTempConfig(t, `
listen_addr: "8080"
agentd_url: "http://127.0.0.1:8787"
auth_token_env: "PAB_WEB_TOKEN"
`)
	if _, err := Load(p); err == nil {
		t.Fatal("expected error for invalid listen_addr, got nil")
	}
}

func TestLoad_EmptyAuthTokenEnv(t *testing.T) {
	p := writeTempConfig(t, `
listen_addr: "127.0.0.1:8080"
agentd_url: "http://127.0.0.1:8787"
auth_token_env: ""
`)
	if _, err := Load(p); err == nil {
		t.Fatal("expected error for empty auth_token_env, got nil")
	}
}
