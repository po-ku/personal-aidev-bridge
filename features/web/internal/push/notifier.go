package push

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	webpush "github.com/SherClockHolmes/webpush-go"

	"github.com/po-ku/personal-aidev-bridge/shared/libs/go/notify"
)

// SendOptions carries VAPID options for a push send.
type SendOptions struct {
	Subject        string
	VAPIDPublicKey string
	VAPIDPrivateKey string
	HTTPClient     *http.Client
}

// SendFunc sends an encrypted Web Push notification. It is injectable for tests.
type SendFunc func(ctx context.Context, payload []byte, sub Subscription, opts SendOptions) (statusCode int, err error)

// WebPushNotifier delivers notify.Event values to all persisted subscriptions.
type WebPushNotifier struct {
	Store           *Store
	VAPIDPublicKey  string
	Subject         string
	privateKey      string // never logged
	HTTPClient      *http.Client
	SendFunc        SendFunc
}

// NewWebPushNotifier creates a notifier that uses webpush-go by default.
// privateKey must never be logged or returned.
func NewWebPushNotifier(store *Store, publicKey, privateKey, subject string) *WebPushNotifier {
	return &WebPushNotifier{
		Store:          store,
		VAPIDPublicKey: publicKey,
		Subject:        subject,
		privateKey:     privateKey,
		HTTPClient:     http.DefaultClient,
		SendFunc:       defaultSend,
	}
}

// Notify implements notify.Notifier.
func (n *WebPushNotifier) Notify(ctx context.Context, ev notify.Event) error {
	if n == nil || n.Store == nil {
		return nil
	}
	subs, err := n.Store.List()
	if err != nil {
		return fmt.Errorf("list push subscriptions: %w", err)
	}
	if len(subs) == 0 {
		return nil
	}

	payload, err := json.Marshal(map[string]string{
		"title":      ev.Title(),
		"body":       ev.Body(),
		"session_id": ev.SessionID,
		"work_dir":   ev.WorkDir,
		"url":        DeepLinkURL(ev.WorkDir, ev.SessionID),
		"kind":       string(ev.Kind),
	})
	if err != nil {
		return fmt.Errorf("marshal push payload: %w", err)
	}

	send := n.SendFunc
	if send == nil {
		send = defaultSend
	}
	opts := SendOptions{
		Subject:         n.Subject,
		VAPIDPublicKey:  n.VAPIDPublicKey,
		VAPIDPrivateKey: n.privateKey,
		HTTPClient:      n.HTTPClient,
	}

	var firstErr error
	for _, sub := range subs {
		status, err := send(ctx, payload, sub, opts)
		// Always prefer status for 404/410 cleanup, even when send also returns an error body.
		if status == http.StatusNotFound || status == http.StatusGone {
			_ = n.Store.RemoveByEndpoint(sub.Endpoint)
			continue
		}
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if status < 200 || status >= 300 {
			if firstErr == nil {
				firstErr = fmt.Errorf("web push endpoint returned %d", status)
			}
		}
	}
	return firstErr
}

func defaultSend(ctx context.Context, payload []byte, sub Subscription, opts SendOptions) (int, error) {
	// webpush-go panics on a nil HTTPClient; always provide a concrete client.
	client := opts.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := webpush.SendNotificationWithContext(ctx, payload, &webpush.Subscription{
		Endpoint: sub.Endpoint,
		Keys: webpush.Keys{
			P256dh: sub.Keys.P256dh,
			Auth:   sub.Keys.Auth,
		},
	}, &webpush.Options{
		Subscriber:      opts.Subject,
		VAPIDPublicKey:  opts.VAPIDPublicKey,
		VAPIDPrivateKey: opts.VAPIDPrivateKey,
		TTL:             60,
		Urgency:         webpush.UrgencyHigh,
		HTTPClient:      client,
	})
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, fmt.Errorf("web push status %d: %s", resp.StatusCode, string(body))
	}
	return resp.StatusCode, nil
}
