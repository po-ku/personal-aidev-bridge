package web

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

const fakeStreamAgentScript = `#!/bin/sh
echo '{"type":"system","subtype":"init","session_id":"chat-1"}'
echo '{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"hello from fake cursor"}]},"timestamp_ms":1}'
echo '{"type":"result","subtype":"success","session_id":"chat-1","usage":{"inputTokens":5,"outputTokens":7}}'
`

// TestWebChatStreamAndResume verifies creating a cursor session, streaming a message
// through bin/web -> bin/agentd, and reading persisted history via GET /messages.
func TestWebChatStreamAndResume(t *testing.T) {
	agentdURL, _, stopAgentd := startAgentd(t, fakeStreamAgentScript)
	defer stopAgentd()

	webURL, stopWeb := startWeb(t, agentdURL)
	defer stopWeb()

	client := loggedInClient(t, webURL)
	ws := t.TempDir()

	// 1. Create session via bin/web.
	createBody := `{"agent":"cursor","work_dir":` + mustJSON(t, ws) + `,"sandbox_mode":"read-only"}`
	resp, err := client.Post(webURL+"/api/v1/sessions", "application/json", strings.NewReader(createBody))
	if err != nil {
		t.Fatalf("POST /api/v1/sessions: %v", err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		t.Fatalf("create session status=%d body=%s", resp.StatusCode, string(raw))
	}
	var created struct {
		SessionID string `json:"session_id"`
	}
	if err := json.Unmarshal(raw, &created); err != nil || created.SessionID == "" {
		t.Fatalf("parse created session: %v (raw=%s)", err, string(raw))
	}

	// 2. Send message and read SSE stream through bin/web.
	msgReq, _ := http.NewRequest(
		http.MethodPost,
		webURL+"/api/v1/sessions/"+created.SessionID+"/messages",
		strings.NewReader(`{"content":[{"type":"text","text":"say hello"}]}`),
	)
	msgReq.Header.Set("Content-Type", "application/json")
	msgReq.Header.Set("Accept", "text/event-stream")
	msgResp, err := client.Do(msgReq)
	if err != nil {
		t.Fatalf("POST /messages: %v", err)
	}
	if msgResp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(msgResp.Body)
		msgResp.Body.Close()
		t.Fatalf("POST /messages status=%d body=%s", msgResp.StatusCode, string(b))
	}

	var gotText bool
	scanner := bufio.NewScanner(msgResp.Body)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.Contains(line, "hello from fake cursor") {
			gotText = true
		}
	}
	msgResp.Body.Close()
	if !gotText {
		t.Fatal("did not receive streamed text from fake cursor CLI through bin/web")
	}

	// 3. Fetch persisted history via GET /api/v1/sessions/{id}/messages?work_dir=...
	histResp, err := client.Get(webURL + "/api/v1/sessions/" + created.SessionID + "/messages?work_dir=" + url.QueryEscape(ws))
	if err != nil {
		t.Fatalf("GET /messages: %v", err)
	}
	histBody, _ := io.ReadAll(histResp.Body)
	histResp.Body.Close()
	if histResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /messages status=%d body=%s", histResp.StatusCode, string(histBody))
	}
	if !strings.Contains(string(histBody), "say hello") {
		t.Fatalf("history did not contain user message: %s", string(histBody))
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal json: %v", err)
	}
	return string(b)
}
