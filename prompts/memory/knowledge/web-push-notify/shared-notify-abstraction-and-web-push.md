---
id: shared-notify-abstraction-and-web-push
knowledge_id: shared-notify-abstraction-and-web-push
title: Shared notify abstraction and Web Push
status: current
category_path: web-push-notify
created_at: 2026-12-05T07:06:10.756530073Z
last_updated: 2026-12-05T07:06:10.756530073Z
source_event_ids:
    - E-01M92DPJCKY866P9ZNKDWQSXVD
---

# Shared notify abstraction and Web Push

## Shared contract
- Cross-feature alerts share `notify.Event` / `Notifier` in `shared/libs/go/notify`.
- `features/web` implements Web Push; future Slack can reuse the same contract.

## VAPID gating
- Enable Push only when both VAPID public and private env keys are set.
- Otherwise use `NopNotifier` and `vapid-public-key` returns `enabled:false`.

## Trigger point
- Turn-complete Web Push is triggered by wrapping `POST /api/v1/sessions/{id}/messages` SSE in the web reverse proxy, not inside agentd.

## webpush-go caveat
- `webpush-go` panics when `Options.HTTPClient` is nil; always pass `http.DefaultClient` or a custom client.
