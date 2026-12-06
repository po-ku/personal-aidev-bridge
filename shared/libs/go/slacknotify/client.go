package slacknotify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const defaultPostMessageURL = "https://slack.com/api/chat.postMessage"

// Client posts messages via Slack Web API chat.postMessage.
type Client struct {
	Token      string // never log
	HTTPClient *http.Client
	APIURL     string // empty → defaultPostMessageURL
}

type postMessageRequest struct {
	Channel  string `json:"channel"`
	Text     string `json:"text"`
	ThreadTS string `json:"thread_ts,omitempty"`
}

type postMessageResponse struct {
	OK    bool   `json:"ok"`
	TS    string `json:"ts"`
	Error string `json:"error"`
}

func (c *Client) postURL() string {
	if c != nil && strings.TrimSpace(c.APIURL) != "" {
		return strings.TrimSpace(c.APIURL)
	}
	return defaultPostMessageURL
}

// PostMessage posts text to channel. threadTS empty = new parent message.
// Returns the message ts from Slack. Errors never include the bot token.
func (c *Client) PostMessage(ctx context.Context, channel, text, threadTS string) (string, error) {
	if c == nil {
		return "", fmt.Errorf("slacknotify: nil client")
	}
	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = http.DefaultClient
	}

	reqBody := postMessageRequest{
		Channel:  channel,
		Text:     text,
		ThreadTS: threadTS,
	}
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("slacknotify: marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.postURL(), bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("slacknotify: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Authorization", "Bearer "+c.Token)

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("slacknotify: post message to channel %s: %w", channel, err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("slacknotify: HTTP %d for channel %s: %s", resp.StatusCode, channel, string(body))
	}

	var parsed postMessageResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("slacknotify: decode response for channel %s: %w", channel, err)
	}
	if !parsed.OK || parsed.TS == "" {
		errCode := parsed.Error
		if errCode == "" {
			errCode = "unknown"
		}
		return "", fmt.Errorf("slacknotify: api error for channel %s: %s", channel, errCode)
	}
	return parsed.TS, nil
}
