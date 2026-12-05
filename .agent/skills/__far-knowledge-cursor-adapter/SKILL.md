---
apiVersion: agent.meta/v1
kind: capability
id: __far-knowledge-cursor-adapter
title: "Far-Knowledge: Cursor Adapter"
description: >-
  Cursor CLI sandbox/permission mapping, stream deltas, model omission, and error Content for UI.
user_visible: false
manual_only: false
status: current
body: inline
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
