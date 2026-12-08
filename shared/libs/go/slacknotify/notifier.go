package slacknotify

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"sync"

	"github.com/po-ku/personal-aidev-bridge/shared/libs/go/notify"
)

// Notifier delivers notify.Event values as Slack thread replies.
// One Slack channel is shared by all sessions; each (work_dir, session_id)
// gets its own thread.
type Notifier struct {
	Client         *Client
	Store          *Store
	Channel        string
	BaseURL        string   // optional public origin for absolute deeplinks (no trailing slash required)
	MentionUserIDs []string // Slack member IDs; empty = no mentions
	createMu       sync.Mutex
}

// Notify implements notify.Notifier.
func (n *Notifier) Notify(ctx context.Context, ev notify.Event) error {
	if n == nil || n.Client == nil || n.Store == nil {
		return fmt.Errorf("slacknotify: notifier not configured")
	}
	if strings.TrimSpace(n.Channel) == "" {
		return fmt.Errorf("slacknotify: channel is empty")
	}
	if strings.TrimSpace(ev.SessionID) == "" {
		return fmt.Errorf("slacknotify: session_id is empty")
	}

	threadTS, err := n.ensureThread(ctx, ev)
	if err != nil {
		return err
	}
	reply := n.withMention(ev.Title() + "\n" + ev.Body() + "\n" + n.sessionURL(ev))
	_, err = n.Client.PostMessage(ctx, n.Channel, reply, threadTS)
	return err
}

func (n *Notifier) ensureThread(ctx context.Context, ev notify.Event) (string, error) {
	if rec, ok, err := n.Store.Get(ev.WorkDir, ev.SessionID); err != nil {
		return "", err
	} else if ok && usableThread(rec, n.Channel) {
		return rec.ThreadTS, nil
	}

	n.createMu.Lock()
	defer n.createMu.Unlock()

	if rec, ok, err := n.Store.Get(ev.WorkDir, ev.SessionID); err != nil {
		return "", err
	} else if ok && usableThread(rec, n.Channel) {
		return rec.ThreadTS, nil
	}

	parent := n.parentText(ev)
	ts, err := n.Client.PostMessage(ctx, n.Channel, parent, "")
	if err != nil {
		return "", err
	}
	if err := n.Store.Put(ThreadRecord{
		WorkDir:   ev.WorkDir,
		SessionID: ev.SessionID,
		Channel:   n.Channel,
		ThreadTS:  ts,
	}); err != nil {
		return "", err
	}
	return ts, nil
}

// usableThread is true when a stored mapping can be reused for the configured channel.
// A channel mismatch means slack_channel_id changed; posting with the old thread_ts
// would target the wrong channel and fail.
func usableThread(rec ThreadRecord, channel string) bool {
	return rec.ThreadTS != "" && rec.Channel == channel
}

func (n *Notifier) parentText(ev notify.Event) string {
	return n.withMention(fmt.Sprintf("Session %s\nwork_dir: %s\n%s", ev.SessionID, ev.WorkDir, n.sessionURL(ev)))
}

func (n *Notifier) withMention(body string) string {
	return mentionPrefix(n.MentionUserIDs) + body
}

func mentionPrefix(ids []string) string {
	var parts []string
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		parts = append(parts, "<@"+id+">")
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, " ") + "\n"
}

func (n *Notifier) sessionURL(ev notify.Event) string {
	return absoluteDeepLink(n.BaseURL, ev.WorkDir, ev.SessionID)
}

// absoluteDeepLink joins an optional public base URL with the relative deeplink.
// BaseURL empty keeps the same-origin relative path (mirrors push.DeepLinkURL).
func absoluteDeepLink(baseURL, workDir, sessionID string) string {
	rel := deepLinkURL(workDir, sessionID)
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return rel
	}
	return base + rel
}

// deepLinkURL mirrors features/web push.DeepLinkURL without importing features.
func deepLinkURL(workDir, sessionID string) string {
	if workDir == "" {
		return "/"
	}
	q := url.Values{}
	q.Set("work_dir", workDir)
	if sessionID != "" {
		q.Set("session", sessionID)
	}
	return "/?" + q.Encode()
}
