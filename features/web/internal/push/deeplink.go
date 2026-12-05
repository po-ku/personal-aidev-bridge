package push

import "net/url"

// DeepLinkURL returns a same-origin relative URL for notification click / SPA launch.
// When workDir is empty it returns "/" (do not invent a workspace).
func DeepLinkURL(workDir, sessionID string) string {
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
