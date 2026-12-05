---
apiVersion: agent.meta/v1
kind: capability
id: __far-knowledge-web-spa-api
title: "Far-Knowledge: Web SPA API"
description: >-
  SPA auth, history, skills, SSE follow reconnect, hamburger chrome, and tool-history UI.
user_visible: false
manual_only: false
status: current
body: inline
---

# Web SPA, auth, and agentd history API

## Session create response shape
- arctic-tern `POST /api/v1/sessions` returns `session_id` (not `id`); normalize in the frontend sessions client.

## History
- agentd exposes workspace-scoped history via `GET /api/v1/sessions/{id}/messages?work_dir=...`.

## Workspace registry
- YAML-backed workspace registry lives in `features/web/internal/workspaces` with atomic store.
- Routes are `GET/POST/DELETE /api/web/workspaces` under `auth.Guard.Middleware`.
- Config key: `workspaces_path` in `settings/web.yaml`.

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

## Hamburger chrome and jump-bottom
- Keep Push/workspace/session controls inside a single `nav-menu` region (always hamburger).
- `ChatView` must remain a sibling outside that menu so open/close never remounts chat state.
- Jump-to-bottom uses `#chat-composer` when a session is selected, otherwise `#page-bottom`; do not rely on smooth scroll.
- Successful workspace load and session select should close the menu; keep it open for in-menu ops (discard/push/add/remove).

## Tool-history accordion
- Assistant tools render as one `details[data-testid=tool-history]` with flat `tool-history-item` rows.
- Do not restore per-tool top-level `details` (old `tool-block`).
- `ToolBlock` / SSE shapes stay unchanged; aggregation is display-only in `ChatView`.
