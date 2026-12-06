---
id: slack-thread-reuse-requires-matching-channel
knowledge_id: slack-thread-reuse-requires-matching-channel
title: Slack thread reuse requires matching channel
status: current
category_path: web-push-notify
created_at: 2026-12-06T22:19:52.927318491Z
last_updated: 2026-12-06T22:19:52.927318491Z
source_event_ids:
    - E-01M96Q23QMM3GJE9212SDMKW3Q
---

# Slack thread channel matching

Reuse a stored `thread_ts` only when `ThreadRecord.channel` equals the current `Notifier.Channel`. If `slack_channel_id` changed, create a new parent thread and overwrite the mapping so replies are not posted against a stale channel/thread pair.
