---
id: web-spa-chat-follow-skills-and-context-usage
knowledge_id: web-spa-chat-follow-skills-and-context-usage
title: Web SPA chat follow, skills, and context usage
status: current
category_path: web-spa-api
created_at: 2026-12-05T14:08:37.466921077Z
last_updated: 2026-12-05T14:08:37.466921077Z
source_event_ids:
    - E-01M92TK1HCXKSW458PHDG10CS7
    - E-01M92ZCSXGPSG5ZXSAJYFW4S93
    - E-01M935QAZFQ7V812N4CKEDTZKK
---

# Web SPA chat follow, skills, and context usage

## Approximate context usage
- Approximate context usage is `(input_tokens + cached_input_tokens) / DEFAULT_CONTEXT_WINDOW(200k)` with an explicit 概算 label.
- IDE `percentFull` is not available on stream-json.

## Skills API
- Workspace skills are listed only via `GET /api/web/skills?work_dir=<abs>` from `work_dir/.cursor/skills/*/SKILL.md` under `auth.Guard`.

## SSE keep-alive and reconnect
- Long SSE resilience uses web-side `: ping` keep-alive every 15s plus SPA follow via `GET /api/v1/sessions/{id}/events?from=`.
- web↔agentd HTTP itself has no WriteTimeout.
- Explicit cancel/AbortSignal must not trigger follow reconnect.
- Send-path 409 (`no active turn`) falls back to history reload with a reconnect error message.

## Open-path follow on session reopen
- After `getSessionHistory` on list select or deep-link open, SPA calls `followMessageStream`.
- Open-path 409 is quiet (restore history, no reconnect error banner); send-path 409 keeps its reconnect message.
- `ensureLiveAssistant` reuses a trailing assistant bubble or adds an `a-follow-*` placeholder for `applyEvent` during open follow.

## Open-path follow reconnect (offset / clean EOF)
- `followActiveTurnAfterHistory` must pass `lastEventIdRef` as `from` on each `followMessageStream` attempt; hardcoding `null` duplicates text/tools on retry because `makeApplyEvent` appends.
- Do not treat clean EOF without `result` as idle; continue `FOLLOW_BACKOFF_MS` retries the same way as send-path reconnect.
- When retrying with `from==null`, restore `ensureLiveAssistant` baseline messages instead of clearing assistant content to empty, so history-derived text is preserved.
