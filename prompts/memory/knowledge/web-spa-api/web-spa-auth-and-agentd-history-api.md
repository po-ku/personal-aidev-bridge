---
id: web-spa-auth-and-agentd-history-api
knowledge_id: web-spa-auth-and-agentd-history-api
title: Web SPA, auth, and agentd history API
status: current
category_path: web-spa-api
created_at: 2026-12-05T07:06:10.740916425Z
last_updated: 2026-12-05T07:06:10.740916425Z
source_event_ids:
    - E-01M8WT1F8E90X9VD003AQ0D733
    - E-01M8X5ZACT4N51C2V0V1SF7P8G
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
