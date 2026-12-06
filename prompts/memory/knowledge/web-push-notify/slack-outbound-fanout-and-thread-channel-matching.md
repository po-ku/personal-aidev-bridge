---
id: slack-outbound-fanout-and-thread-channel-matching
knowledge_id: slack-outbound-fanout-and-thread-channel-matching
title: Slack outbound FanOut and thread channel matching
status: current
category_path: web-push-notify
created_at: 2026-12-06T22:19:44.8003224Z
last_updated: 2026-12-06T22:19:44.8003224Z
source_event_ids:
    - E-01M95W4YYDXE2GF9W72SVFG8ZZ
---

# Slack outbound session-thread notify

## Placement
- Slack outbound client, thread store, and Notifier live in `shared/libs/go/slacknotify`.
- `features/web` wires FanOut (Web Push + Slack). Feature-to-feature imports stay forbidden.
- `features/slack` remains reserved for inbound Bot work.

## Channel and threads
- One configured Slack channel is shared by all sessions.
- Each `(work_dir, session_id)` maps to one `thread_ts` in `settings/slack_threads.yaml` (gitignore).
- Reuse a stored `thread_ts` only when `ThreadRecord.channel` equals the current `Notifier.Channel`. If `slack_channel_id` changed, create a new parent thread and overwrite the mapping.

## API and gating
- Requires Bot Token + `chat.postMessage` (Incoming Webhook alone cannot return `thread_ts`).
- Enable only when both bot token env and `slack_channel_id` are set; otherwise `bin/web` starts with Slack disabled and Web Push is unaffected.
- Never log the bot token.
