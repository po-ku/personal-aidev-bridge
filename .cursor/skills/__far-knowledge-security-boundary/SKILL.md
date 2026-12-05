---
apiVersion: agent.meta/v1
kind: capability
id: __far-knowledge-security-boundary
title: "Far-Knowledge: Security Boundary"
description: >-
  Tailscale isolation, shared-token web auth, and agentd loopback-only exposure.
user_visible: false
manual_only: false
status: current
body: inline
---

# Security boundary for the bridge

## Network and auth
- Isolate the bridge via Tailscale plus a simple shared-token login on `features/web`.
- `agentd` stays bound to loopback and is reached only through web.

## Generated artifacts
- Generated outputs `bin/` and `tmp/` are not tracked by git.
- E2E is limited to a `tests/e2e` placeholder until a separate specification introduces E2E infrastructure.
