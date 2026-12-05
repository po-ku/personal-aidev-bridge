---
id: web-spa-hamburger-chrome-and-jump-bottom
knowledge_id: web-spa-hamburger-chrome-and-jump-bottom
title: Web SPA hamburger chrome and jump-bottom
status: current
category_path: web-spa-api
created_at: 2026-12-05T14:08:37.48202863Z
last_updated: 2026-12-05T14:08:37.48202863Z
source_event_ids:
    - E-01M9302QA6BB2B3XR7N4QMZJK7
---

# Web SPA hamburger chrome and jump-bottom

## Nav menu vs ChatView
- Login-ready App keeps Push/workspace/session controls inside a single `nav-menu` region (always hamburger, no width split).
- `ChatView` must remain a sibling outside that menu so open/close never remounts chat state (draft input, streaming).

## Jump-to-bottom
- Use fragment href `#chat-composer` when a session is selected, otherwise `#page-bottom` at main end.
- Do not rely on smooth scroll.

## Auto-close menu
- Successful workspace load and session select should `setNavOpen(false)`.
- Keep the menu open for in-menu ops like discard/push/add/remove.
