package cursor

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/axsh/arctic-tern/shared/libs/go/codingagent"
)

// usageSourceResult identifies token usage taken from the final result line.
const usageSourceResult = "cursor_result"

// streamLine is the common envelope of one stream-json line.
// The fields follow the lines captured in testdata/stream (Step 0).
type streamLine struct {
	Type        string                     `json:"type"`
	Subtype     string                     `json:"subtype,omitempty"`
	SessionID   string                     `json:"session_id,omitempty"`
	TimestampMs int64                      `json:"timestamp_ms,omitempty"`
	Message     *assistantMessage          `json:"message,omitempty"`
	CallID      string                     `json:"call_id,omitempty"`
	ToolCall    map[string]json.RawMessage `json:"tool_call,omitempty"`
	IsError     bool                       `json:"is_error,omitempty"`
	Result      string                     `json:"result,omitempty"`
	Usage       *cursorUsage               `json:"usage,omitempty"`
}

type assistantMessage struct {
	Content []contentBlock `json:"content"`
}

type contentBlock struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// toolCallPayload is the body of one tool call. In tool_call, the body sits under a key
// named with a "ToolCall" suffix, for example "editToolCall" or "shellToolCall".
// The other keys of tool_call (toolCallId, hookAdditionalContexts, ...) are not read.
type toolCallPayload struct {
	Args   map[string]any  `json:"args"`
	Result json.RawMessage `json:"result,omitempty"`
}

type cursorUsage struct {
	InputTokens      int `json:"inputTokens"`
	OutputTokens     int `json:"outputTokens"`
	CacheReadTokens  int `json:"cacheReadTokens"`
	CacheWriteTokens int `json:"cacheWriteTokens"`
}

// parseLine converts one stream-json line into zero or more StreamEvents.
// chatID is non-empty when the line reports the Cursor chat ID (system/init).
// An unknown line type is not an error: it returns no events.
//
// With --stream-partial-output, the CLI sends each text as deltas (lines with
// timestamp_ms) and then a complete assistant message (no timestamp_ms) that repeats the
// same text. Only the deltas become EventText, so the text is not duplicated.
func parseLine(line []byte) (events []codingagent.StreamEvent, chatID string, err error) {
	var l streamLine
	if err := json.Unmarshal(line, &l); err != nil {
		return nil, "", fmt.Errorf("cursor: decode stream line: %w", err)
	}

	switch l.Type {
	case "system":
		if l.Subtype == "init" {
			return []codingagent.StreamEvent{{Type: codingagent.EventSystem, SessionID: l.SessionID}}, l.SessionID, nil
		}

	case "assistant":
		if l.Message == nil || l.TimestampMs == 0 {
			return nil, "", nil // complete message: already streamed as deltas
		}
		for _, block := range l.Message.Content {
			if block.Type == "text" && block.Text != "" {
				events = append(events, codingagent.StreamEvent{Type: codingagent.EventText, Content: block.Text})
			}
		}
		return events, "", nil

	case "tool_call":
		return parseToolCall(l), "", nil

	case "result":
		if l.IsError || l.Subtype != "success" {
			turnErr := fmt.Errorf("cursor: turn failed: %s", l.Result)
			return []codingagent.StreamEvent{{Type: codingagent.EventError, Error: turnErr}}, "", nil
		}
		ev := codingagent.StreamEvent{Type: codingagent.EventResult}
		if l.Usage != nil {
			ev.Usage = &codingagent.TokenUsage{
				InputTokens:              l.Usage.InputTokens,
				OutputTokens:             l.Usage.OutputTokens,
				CachedInputTokens:        l.Usage.CacheReadTokens,
				CacheCreationInputTokens: l.Usage.CacheWriteTokens,
				Source:                   usageSourceResult,
				Confidence:               codingagent.UsageConfidenceHigh,
			}
		}
		return []codingagent.StreamEvent{ev}, "", nil
	}

	return nil, "", nil
}

// parseToolCall maps a started or completed tool_call line. Other subtypes produce no events.
func parseToolCall(l streamLine) []codingagent.StreamEvent {
	for key, raw := range l.ToolCall {
		name, ok := strings.CutSuffix(key, "ToolCall")
		if !ok {
			continue
		}
		var payload toolCallPayload
		if err := json.Unmarshal(raw, &payload); err != nil {
			return nil // unexpected shape: the stream stays alive, the event is skipped
		}
		switch l.Subtype {
		case "started":
			return []codingagent.StreamEvent{{
				Type:       codingagent.EventToolUse,
				ToolName:   name,
				ToolInput:  payload.Args,
				ToolCallID: l.CallID,
			}}
		case "completed":
			return []codingagent.StreamEvent{{
				Type:       codingagent.EventToolResult,
				ToolCallID: l.CallID,
				Content:    toolResultText(payload.Result),
			}}
		}
	}
	return nil
}

// toolResultText returns the human-readable part of a tool result.
// A success result carries "message" (edits) or "stdout" (shell). Any other shape is passed through as JSON.
func toolResultText(raw json.RawMessage) string {
	var r struct {
		Success map[string]any `json:"success"`
	}
	if len(raw) > 0 && json.Unmarshal(raw, &r) == nil && r.Success != nil {
		if msg, ok := r.Success["message"].(string); ok && msg != "" {
			return msg
		}
		if out, ok := r.Success["stdout"].(string); ok {
			return out
		}
	}
	return string(raw)
}
