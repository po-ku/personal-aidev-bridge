package config

import (
	"bytes"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config is the web server configuration.
type Config struct {
	ListenAddr            string `yaml:"listen_addr"`
	AgentdURL             string `yaml:"agentd_url"`
	AuthTokenEnv          string `yaml:"auth_token_env"`
	WorkspacesPath        string `yaml:"workspaces_path"`
	PushSubscriptionsPath string `yaml:"push_subscriptions_path"`
	VAPIDPublicKeyEnv     string `yaml:"vapid_public_key_env"`
	VAPIDPrivateKeyEnv    string `yaml:"vapid_private_key_env"`
	VAPIDSubject          string `yaml:"vapid_subject"`
	SlackBotTokenEnv      string   `yaml:"slack_bot_token_env"`
	SlackChannelID        string   `yaml:"slack_channel_id"`
	SlackThreadsPath      string   `yaml:"slack_threads_path"`
	SlackAPIURL           string   `yaml:"slack_api_url"` // empty = production Slack API; tests may override
	SlackMentionUserIDs   []string `yaml:"slack_mention_user_ids"`
	PublicBaseURL         string   `yaml:"public_base_url"` // empty = relative deeplink only; Slack needs absolute
}

// Load reads and validates the YAML file at path.
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config %q: %w", path, err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)

	var cfg Config
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("parse config %q: %w", path, err)
	}
	if strings.TrimSpace(cfg.WorkspacesPath) == "" {
		cfg.WorkspacesPath = "settings/workspaces.yaml"
	}
	if strings.TrimSpace(cfg.PushSubscriptionsPath) == "" {
		cfg.PushSubscriptionsPath = "settings/push_subscriptions.yaml"
	}
	if strings.TrimSpace(cfg.VAPIDPublicKeyEnv) == "" {
		cfg.VAPIDPublicKeyEnv = "PAB_VAPID_PUBLIC_KEY"
	}
	if strings.TrimSpace(cfg.VAPIDPrivateKeyEnv) == "" {
		cfg.VAPIDPrivateKeyEnv = "PAB_VAPID_PRIVATE_KEY"
	}
	if strings.TrimSpace(cfg.VAPIDSubject) == "" {
		cfg.VAPIDSubject = "pab-web-push@example.com"
	}
	if strings.TrimSpace(cfg.SlackBotTokenEnv) == "" {
		cfg.SlackBotTokenEnv = "PAB_SLACK_BOT_TOKEN"
	}
	if strings.TrimSpace(cfg.SlackThreadsPath) == "" {
		cfg.SlackThreadsPath = "settings/slack_threads.yaml"
	}
	normalized, err := normalizeSlackMentionUserIDs(cfg.SlackMentionUserIDs)
	if err != nil {
		return Config{}, err
	}
	cfg.SlackMentionUserIDs = normalized
	if err := validate(cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func normalizeSlackMentionUserIDs(ids []string) ([]string, error) {
	out := make([]string, 0, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if !isSlackUserID(id) {
			return nil, fmt.Errorf("invalid slack_mention_user_ids entry %q: want Slack member ID like U012ABCDEF", id)
		}
		out = append(out, id)
	}
	return out, nil
}

func isSlackUserID(s string) bool {
	if len(s) < 3 {
		return false
	}
	if s[0] != 'U' && s[0] != 'W' {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

// validate checks that ListenAddr is host:port, AgentdURL is an absolute http(s) URL,
// and AuthTokenEnv is non-empty.
func validate(c Config) error {
	if _, _, err := net.SplitHostPort(c.ListenAddr); err != nil {
		return fmt.Errorf("invalid listen_addr %q: %w", c.ListenAddr, err)
	}
	u, err := url.Parse(c.AgentdURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("invalid agentd_url %q: must be an absolute http(s) URL", c.AgentdURL)
	}
	if strings.TrimSpace(c.AuthTokenEnv) == "" {
		return fmt.Errorf("invalid auth_token_env: must not be empty")
	}
	if base := strings.TrimSpace(c.PublicBaseURL); base != "" {
		u, err := url.Parse(base)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("invalid public_base_url %q: must be an absolute http(s) URL", c.PublicBaseURL)
		}
	}
	return nil
}
