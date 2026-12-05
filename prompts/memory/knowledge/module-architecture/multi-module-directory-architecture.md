---
id: multi-module-directory-architecture
knowledge_id: multi-module-directory-architecture
title: Multi-module directory architecture
status: current
category_path: module-architecture
created_at: 2026-12-05T07:06:10.662293874Z
last_updated: 2026-12-05T07:06:10.662293874Z
source_event_ids:
    - E-01M8TQ7ZS6H7GSGBXP2B0YXCEK
---

# Multi-module directory architecture

## Layout
- Root module `github.com/po-ku/personal-aidev-bridge` owns `shared/libs/go/*`.
- Each feature binary has its own `features/*/go.mod`.
- Integration tests live in `tests/go.mod`.

## Feature binaries
- `features/agentd`: embeds arctic-tern/server and activates the Cursor adapter.
- `features/web`: embeds React+TypeScript+Vite SPA and bridges to agentd.
- `features/slack`: reserved for Slack integration.

## Dependency boundary
- `features/*` may import `shared/libs/go/*` and external libraries.
- Feature-to-feature imports and shared-to-feature reverse imports are prohibited.

## Cursor adapter registration
- Register under `shared/libs/go/codingagent/cursor` via `init()` calling `codingagent.Register("cursor", ...)`.
- `features/agentd` activates it with a blank import without forking arctic-tern.
