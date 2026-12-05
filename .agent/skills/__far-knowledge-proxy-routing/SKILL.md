---
apiVersion: agent.meta/v1
kind: capability
id: __far-knowledge-proxy-routing
title: "Far-Knowledge: Proxy Routing"
description: >-
  agentd front proxy for extra routes, web SSE reverse proxy, and fixture-first Cursor mapping.
user_visible: false
manual_only: false
status: current
body: inline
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
