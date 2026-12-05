---
id: security-boundary-for-the-bridge
knowledge_id: security-boundary-for-the-bridge
title: Security boundary for the bridge
status: current
category_path: security-boundary
created_at: 2026-12-05T07:06:10.70902795Z
last_updated: 2026-12-05T07:06:10.70902795Z
source_event_ids:
    - E-01M8TS916WECF93YMB4GN7PGC2
---

# Security boundary for the bridge

## Network and auth
- Isolate the bridge via Tailscale plus a simple shared-token login on `features/web`.
- `agentd` stays bound to loopback and is reached only through web.

## Generated artifacts
- Generated outputs `bin/` and `tmp/` are not tracked by git.
- E2E is limited to a `tests/e2e` placeholder until a separate specification introduces E2E infrastructure.
