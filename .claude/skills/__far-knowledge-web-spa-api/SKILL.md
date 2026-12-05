---
apiVersion: agent.meta/v1
kind: capability
id: __far-knowledge-web-spa-api
title: "Far-Knowledge: Web SPA API"
description: >-
  SPA auth, session_id normalization, history GET, and YAML workspace registry.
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
