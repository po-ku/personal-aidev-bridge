package cursor

import (
	"bufio"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/axsh/arctic-tern/shared/libs/go/codingagent"
)

// readFixture returns the lines of a captured stream-json file under testdata/stream.
func readFixture(t *testing.T, name string) []string {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", "stream", name))
	if err != nil {
		t.Fatalf("open fixture %s: %v", name, err)
	}
	defer f.Close()
	var lines []string
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	for scanner.Scan() {
		if line := scanner.Text(); line != "" {
			lines = append(lines, line)
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return lines
}

// parseFixture runs every line through parseLine and returns the event kinds in order.
func parseFixture(t *testing.T, name string) ([]codingagent.EventType, string) {
	t.Helper()
	var kinds []codingagent.EventType
	var chatID string
	for i, line := range readFixture(t, name) {
		events, id, err := parseLine([]byte(line))
		if err != nil {
			t.Fatalf("%s line %d: parseLine: %v", name, i+1, err)
		}
		if id != "" {
			chatID = id
		}
		for _, ev := range events {
			kinds = append(kinds, ev.Type)
		}
	}
	return kinds, chatID
}

// TestParseLineFixtures checks the event sequence of each captured stream.
// The expected sequences come from the real CLI output in testdata/stream (Step 0).
func TestParseLineFixtures(t *testing.T) {
	ask := []codingagent.EventType{codingagent.EventSystem}
	for range 28 { // 28 streamed text deltas in ask_refusal.jsonl
		ask = append(ask, codingagent.EventText)
	}
	ask = append(ask, codingagent.EventResult)

	cases := []struct {
		fixture string
		want    []codingagent.EventType
	}{
		{
			fixture: "text_only.jsonl",
			want: []codingagent.EventType{
				codingagent.EventSystem, codingagent.EventText, codingagent.EventText, codingagent.EventResult,
			},
		},
		{
			fixture: "tool_edit.jsonl",
			want: []codingagent.EventType{
				codingagent.EventSystem, codingagent.EventToolUse, codingagent.EventToolResult,
				codingagent.EventText, codingagent.EventResult,
			},
		},
		{
			fixture: "shell_command.jsonl",
			want: []codingagent.EventType{
				codingagent.EventSystem, codingagent.EventToolUse, codingagent.EventToolResult,
				codingagent.EventText, codingagent.EventResult,
			},
		},
		{
			fixture: "resume_turn.jsonl",
			want:    []codingagent.EventType{codingagent.EventSystem, codingagent.EventText, codingagent.EventResult},
		},
		{fixture: "ask_refusal.jsonl", want: ask},
	}

	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			got, _ := parseFixture(t, tc.fixture)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("event kinds =\n  %v\nwant\n  %v", got, tc.want)
			}
		})
	}
}

// TestParseLineChatID checks that the init line reports the chat ID used by --resume.
func TestParseLineChatID(t *testing.T) {
	_, chatID := parseFixture(t, "text_only.jsonl")
	want := "69d53f9e-a1ae-4371-ad98-cb823ae459bd"
	if chatID != want {
		t.Fatalf("chat id = %q, want %q", chatID, want)
	}
}

// TestParseLineSkipsCompleteAssistantMessage checks that the full assistant message,
// which repeats the streamed deltas, produces no text event (no timestamp_ms field).
func TestParseLineSkipsCompleteAssistantMessage(t *testing.T) {
	line := `{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"PONG"}]},"session_id":"s"}`
	events, _, err := parseLine([]byte(line))
	if err != nil {
		t.Fatalf("parseLine: %v", err)
	}
	if len(events) != 0 {
		t.Fatalf("complete assistant message produced %d events, want 0", len(events))
	}
}

// TestParseLineToolUse checks the tool name, input, and call ID of a started edit.
func TestParseLineToolUse(t *testing.T) {
	lines := readFixture(t, "tool_edit.jsonl")
	var started []byte
	for _, l := range lines {
		if strings.Contains(l, `"subtype":"started"`) {
			started = []byte(l)
		}
	}
	events, _, err := parseLine(started)
	if err != nil {
		t.Fatalf("parseLine: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("got %d events, want 1", len(events))
	}
	ev := events[0]
	if ev.ToolName != "edit" {
		t.Errorf("ToolName = %q, want %q", ev.ToolName, "edit")
	}
	if ev.ToolCallID != "toolu_01FxaT3cw2TbjrJxsK5adM8X" {
		t.Errorf("ToolCallID = %q", ev.ToolCallID)
	}
	if got := ev.ToolInput["path"]; got != "/workspace/example/hello.txt" {
		t.Errorf("ToolInput[path] = %v", got)
	}
}

// TestParseLineToolResult checks that a completed edit carries its result message.
func TestParseLineToolResult(t *testing.T) {
	var completed []byte
	for _, l := range readFixture(t, "tool_edit.jsonl") {
		if strings.Contains(l, `"subtype":"completed"`) {
			completed = []byte(l)
		}
	}
	events, _, err := parseLine(completed)
	if err != nil {
		t.Fatalf("parseLine: %v", err)
	}
	if len(events) != 1 || events[0].Type != codingagent.EventToolResult {
		t.Fatalf("events = %+v, want one tool_result", events)
	}
	if events[0].ToolCallID != "toolu_01FxaT3cw2TbjrJxsK5adM8X" {
		t.Errorf("ToolCallID = %q", events[0].ToolCallID)
	}
	if !strings.Contains(events[0].Content, "Wrote contents") {
		t.Errorf("Content = %q, want the edit message", events[0].Content)
	}
}

// TestParseLineResultUsage checks that the final result maps token usage.
func TestParseLineResultUsage(t *testing.T) {
	lines := readFixture(t, "text_only.jsonl")
	events, _, err := parseLine([]byte(lines[len(lines)-1]))
	if err != nil {
		t.Fatalf("parseLine: %v", err)
	}
	if len(events) != 1 || events[0].Type != codingagent.EventResult {
		t.Fatalf("events = %+v, want one result", events)
	}
	u := events[0].Usage
	if u == nil {
		t.Fatal("result has no usage")
	}
	if u.InputTokens != 4 || u.OutputTokens != 125 {
		t.Errorf("tokens in/out = %d/%d, want 4/125", u.InputTokens, u.OutputTokens)
	}
	if u.CachedInputTokens != 8646 || u.CacheCreationInputTokens != 7292 {
		t.Errorf("cache read/write = %d/%d, want 8646/7292", u.CachedInputTokens, u.CacheCreationInputTokens)
	}
	if u.Source != usageSourceResult || u.Confidence != codingagent.UsageConfidenceHigh {
		t.Errorf("source/confidence = %q/%q", u.Source, u.Confidence)
	}
}

// TestParseLineErrorResult checks that a failed result becomes an error event.
// This line is synthetic: no failed turn was captured with the CLI in Step 0.
func TestParseLineErrorResult(t *testing.T) {
	line := `{"type":"result","subtype":"error","is_error":true,"result":"boom","session_id":"s"}`
	events, _, err := parseLine([]byte(line))
	if err != nil {
		t.Fatalf("parseLine: %v", err)
	}
	if len(events) != 1 || events[0].Type != codingagent.EventError {
		t.Fatalf("events = %+v, want one error", events)
	}
	if events[0].Error == nil || !strings.Contains(events[0].Error.Error(), "boom") {
		t.Errorf("Error = %v, want it to mention boom", events[0].Error)
	}
}

// TestParseLineUnknownTypeIsIgnored checks that lines of unknown type produce no events and no error.
func TestParseLineUnknownTypeIsIgnored(t *testing.T) {
	events, _, err := parseLine([]byte(`{"type":"thinking","subtype":"delta","text":"x"}`))
	if err != nil {
		t.Fatalf("parseLine: %v", err)
	}
	if len(events) != 0 {
		t.Fatalf("got %d events, want 0", len(events))
	}
}

// TestParseLineMalformedJSON checks that a broken line is reported as an error.
func TestParseLineMalformedJSON(t *testing.T) {
	if _, _, err := parseLine([]byte("{")); err == nil {
		t.Fatal("parseLine(\"{\") returned no error")
	}
}
