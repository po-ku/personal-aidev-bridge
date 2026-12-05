# stream-json fixtures

Captured from the real Cursor CLI (`agent` 2026.12.02-5c6ebdc) in Step 0 of Part1.
They are the source of truth for the mapping in `protocol.go`.

| File | Command (the prompt is in the first `user` line) | What it shows |
| --- | --- | --- |
| `text_only.jsonl` | `agent -p --output-format stream-json --stream-partial-output --workspace <dir> --mode ask -- "Reply with exactly the word PONG..."` | system/init, text deltas, complete message, result with usage |
| `tool_edit.jsonl` | same without `--mode ask`, prompt asks to create `hello.txt` | `tool_call` started/completed (`editToolCall`) |
| `shell_command.jsonl` | same without `--mode ask`, prompt asks to run `echo SHELLOK` | `tool_call` started/completed (`shellToolCall`) |
| `resume_turn.jsonl` | `--mode ask --resume <session_id>` of `text_only` | `--resume` takes the `session_id` from `system/init` |
| `ask_refusal.jsonl` | `--mode ask`, prompt asks to create `hello.txt` | ask mode answers in text and makes no tool call |
| `error_sandbox_unavailable.stderr` | `--sandbox enabled` (exit 1, no stdout) | sandbox cannot start on this host (AppArmor) |
| `error_workspace_missing.stderr` | `--workspace /nonexistent/xyz` (exit 1, no stdout) | missing workspace directory |

## Findings used by the adapter

- `system/init` carries `session_id`. It is the chat ID that `--resume` accepts.
- With `--stream-partial-output`, text arrives as deltas (lines with `timestamp_ms`), then the
  complete assistant message again (no `timestamp_ms`). Only the deltas are mapped.
- `tool_call` lines also carry `hookAdditionalContexts` and `toolCallId`. Only the key that ends
  with `ToolCall` is read.
- Error paths print nothing to stdout; the reason is on stderr and the exit code is 1.

## Redaction

Paths under the author's home directory were replaced before saving:

- `/home/y-ogawa/personal-aidev-bridge/work/feat-core/tmp/capture/ws1` → `/workspace/example`
- `/home/y-ogawa` → `/home/user`

Only paths changed. Event structure, session IDs and token counts are unmodified.
