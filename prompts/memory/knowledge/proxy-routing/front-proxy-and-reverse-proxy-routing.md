---
id: front-proxy-and-reverse-proxy-routing
knowledge_id: front-proxy-and-reverse-proxy-routing
title: Front proxy and reverse-proxy routing
status: current
category_path: proxy-routing
created_at: 2026-12-05T07:06:10.693497403Z
last_updated: 2026-12-05T07:06:10.693497403Z
source_event_ids:
    - E-01M8TRKN4XF8D3HCY9X3RZFYPN
    - E-01M8TWRKJDEK2FEWNX6XYAEV3Q
    - E-01M8WT1F8E90X9VD003AQ0D733
---

# Front proxy and reverse-proxy routing

## agentd front proxy
- arctic-tern AgentService starts its own HTTP listener and exposes no route registration.
- It has no session delete endpoint.
- Features that need extra routes must put an agentd-owned front reverse proxy in front of the internal AgentService port.
- SSE needs `FlushInterval=-1` on the reverse proxy.

## features/web reverse proxy
- Prefer `httputil.ReverseProxy` to agentd with `FlushInterval=-1` over arctic-tern `client/v1`.
- This keeps SSE passthrough without duplicating API types.
- For long-lived SSE, set HTTP server `WriteTimeout=0`.

## Fixture-first Cursor adapter
- Do not specify Cursor adapter behavior from guessed stream-json formats.
- Capture real `agent -p` output as fixtures first (gated step) before mapping events.

## Plan document links
- Plan documents must link only to git-tracked files.
- NEW file targets are written as code spans, not Markdown links.
