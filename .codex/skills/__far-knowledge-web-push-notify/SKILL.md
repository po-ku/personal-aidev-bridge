---
apiVersion: agent.meta/v1
kind: capability
id: __far-knowledge-web-push-notify
title: "Far-Knowledge: Web Push Notify"
description: >-
  Shared notify.Notifier contract, VAPID gating, SSE-proxy push trigger, deep-link URL, webpush-go HTTPClient.
user_visible: false
manual_only: false
status: current
body: inline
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

## Deep-link URL
- Web Push payload must include `work_dir` and a same-origin relative `url`.
- `DeepLinkURL` in `features/web/internal/push` is the source of truth for `/?work_dir=...&session=...`.

## Notify work_dir on message stream
- `POST /api/v1/sessions/{id}/messages` must carry `?work_dir=` so the SSE proxy can populate `notify.Event.WorkDir`; without it deep links cannot restore the workspace.

## SPA launch params
- Launch keys are `work_dir` + `session`.
- Unregistered `work_dir` must not auto-load.
- `notificationclick` must only open same-origin relative URLs.
