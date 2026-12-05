package push

import (
	"net/url"
	"testing"
)

func TestDeepLinkURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		workDir   string
		sessionID string
		wantPath  string
		wantWD    string
		wantSess  string
		wantEmpty bool
	}{
		{
			name:      "empty work dir returns root",
			workDir:   "",
			sessionID: "S1",
			wantEmpty: true,
		},
		{
			name:      "work dir and session",
			workDir:   "/ws-a",
			sessionID: "S1",
			wantPath:  "/",
			wantWD:    "/ws-a",
			wantSess:  "S1",
		},
		{
			name:      "encodes spaces",
			workDir:   "/ws a",
			sessionID: "S 1",
			wantPath:  "/",
			wantWD:    "/ws a",
			wantSess:  "S 1",
		},
		{
			name:      "work dir only",
			workDir:   "/ws-a",
			sessionID: "",
			wantPath:  "/",
			wantWD:    "/ws-a",
			wantSess:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := DeepLinkURL(tt.workDir, tt.sessionID)
			if tt.wantEmpty {
				if got != "/" {
					t.Fatalf("DeepLinkURL() = %q, want /", got)
				}
				return
			}
			u, err := url.Parse(got)
			if err != nil {
				t.Fatalf("parse %q: %v", got, err)
			}
			if u.Path != tt.wantPath {
				t.Fatalf("path = %q, want %q", u.Path, tt.wantPath)
			}
			q := u.Query()
			if gotWD := q.Get("work_dir"); gotWD != tt.wantWD {
				t.Fatalf("work_dir = %q, want %q (raw=%q)", gotWD, tt.wantWD, got)
			}
			if gotSess := q.Get("session"); gotSess != tt.wantSess {
				t.Fatalf("session = %q, want %q (raw=%q)", gotSess, tt.wantSess, got)
			}
			if tt.wantSess == "" {
				if _, ok := q["session"]; ok {
					t.Fatalf("session key should be absent, raw=%q", got)
				}
			}
		})
	}
}
