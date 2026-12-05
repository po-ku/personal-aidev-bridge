---
id: web-push-deep-link-url-and-spa-launch-params
knowledge_id: web-push-deep-link-url-and-spa-launch-params
title: Web Push deep-link URL and SPA launch params
status: current
category_path: web-push-notify
created_at: 2026-12-05T14:08:37.451417731Z
last_updated: 2026-12-05T14:08:37.451417731Z
source_event_ids:
    - E-01M92QD3AKTNGGARXAA696MW2V
---

# Web Push deep-link URL and SPA launch params

## Deep-link URL
- Web Push payload must include `work_dir` and a same-origin relative `url`.
- `DeepLinkURL` in `features/web/internal/push` is the source of truth for `/?work_dir=...&session=...`.

## Notify work_dir on message stream
- `POST /api/v1/sessions/{id}/messages` must carry `?work_dir=` so the SSE proxy can populate `notify.Event.WorkDir`; without it deep links cannot restore the workspace.

## SPA launch params
- Launch keys are `work_dir` + `session`.
- Unregistered `work_dir` must not auto-load.
- `notificationclick` must only open same-origin relative URLs.
