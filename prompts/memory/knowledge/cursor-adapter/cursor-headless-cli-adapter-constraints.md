---
id: cursor-headless-cli-adapter-constraints
knowledge_id: cursor-headless-cli-adapter-constraints
title: Cursor Headless CLI adapter constraints
status: current
category_path: cursor-adapter
created_at: 2026-12-05T07:06:10.724692556Z
last_updated: 2026-12-05T07:06:10.724692556Z
source_event_ids:
    - E-01M8TTNA9VKESBWG9T041HCXWA
    - E-01M92G3PJ003RFP7431RAFSCVF
---

# Cursor Headless CLI adapter constraints

## Permission / sandbox mapping
- Cursor CLI `--sandbox enabled` fails on hosts where the sandbox cannot start (for example AppArmor).
- Map read-only to `--mode ask`, workspace-write to CLI default, danger-full-access to `--force`.

## Stream mapping
- With `--stream-partial-output` the CLI repeats the full assistant message without `timestamp_ms`; only deltas are mapped to text events.

## Testing approach
- Prefer fake CLI unit tests plus stream-json fixtures captured from the real CLI.
- Real CLI runs are not automated in CI.

## Model argument
- Do not pass LLM-gateway OpenAI Chat Completions defaults (for example `gpt-4o`) to Cursor CLI `--model`.
- Omit those names so the CLI login default (Auto) is used; otherwise the CLI rejects them as "Cannot use this model".

## Error events for UI
- `codingagent.StreamEvent.Error` is `json:"-"` and dropped on the wire.
- `EventError` must also set `Content` to the error message so agentservice SSE and the Web UI can display it.
