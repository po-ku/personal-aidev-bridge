---
id: chatview-tool-history-accordion
knowledge_id: chatview-tool-history-accordion
title: ChatView tool-history accordion
status: current
category_path: web-spa-api
created_at: 2026-12-05T14:08:37.497266527Z
last_updated: 2026-12-05T14:08:37.497266527Z
source_event_ids:
    - E-01M9316CZDVE3YNVMG63CFS1P6
---

# ChatView tool-history accordion

## Display aggregation
- Assistant message tools render as a single `details[data-testid=tool-history]` with flat `tool-history-item` rows.
- Do not restore per-tool top-level `details` (old `tool-block`).

## Data model
- `ToolBlock` / SSE shapes stay unchanged; aggregation is display-only inside `ChatView`.
