---
apiVersion: agent.meta/v1
kind: capability
id: __far-knowledge-module-architecture
title: "Far-Knowledge: Module Architecture"
description: >-
  Go multi-module layout, feature binaries, and one-way dependency boundaries for personal-aidev-bridge.
user_visible: false
manual_only: false
status: current
body: inline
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
