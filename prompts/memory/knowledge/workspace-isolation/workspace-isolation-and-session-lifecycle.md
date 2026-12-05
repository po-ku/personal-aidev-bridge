---
id: workspace-isolation-and-session-lifecycle
knowledge_id: workspace-isolation-and-session-lifecycle
title: Workspace isolation and session lifecycle
status: current
category_path: workspace-isolation
created_at: 2026-12-05T07:06:10.678028236Z
last_updated: 2026-12-05T07:06:10.678028236Z
source_event_ids:
    - E-01M8TR5JQEH6XQ9C7AVSWGVFHJ
---

# Workspace isolation and session lifecycle

## Workspace as switch unit
- This repo is a development environment; the Web UI switches between target projects.
- The unit of switching is the agentd workspace: an absolute working directory path.

## Session isolation
- Sessions are fully isolated per workspace and stored under `{workspace}/.tern/{session_id}`.
- agentd keeps no current-workspace state; each request carries `work_dir`.
- One agentd process serves all workspaces without per-workspace ports.

## Discard semantics
- Switching keeps previous workspace sessions.
- Discarding a session must delete the on-disk `.tern/{session_id}` directory because arctic-tern `WorkspaceSessionStore.Delete` only evicts the memory cache.

## Deferred backlog
- Target project registration was intentionally deferred as a backlog item in the original architecture spec (later implemented as workspace registry).
