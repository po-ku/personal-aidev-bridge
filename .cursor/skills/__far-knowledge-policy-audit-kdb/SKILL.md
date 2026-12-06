---
apiVersion: agent.meta/v1
kind: capability
id: __far-knowledge-policy-audit-kdb
title: "Far-Knowledge: Policy and Audit KDBs"
description: >-
  Separate policy/audit knowledge DBs, status-distill-pack contracts for
  tt kdb-track, and the scan-local-assets helper boundary.
user_visible: false
manual_only: false
status: current
body: inline
---

# Policy and audit knowledge DBs

## Separation
- Local asset next-time rules live in the **policy** KDB (`bin/policy`).
- Close/decision facts are append-only in the **audit** KDB (`bin/audit`).
- Neither CLI copies files or closes workspaces.

## Layout and registry
- Roots: `shared/kdb/policy/`, `shared/kdb/audit/` with `corpus/` tracked and `data/` gitignored.
- Registry entries use `status_cmd` / `distill_cmd` / `dump_cmd` / `merge_cmd` / `pack_cmd` pointing at `./bin/policy` and `./bin/audit`.
- Feature binaries follow `features/<name>` → `bin/<name>`.

## status / distill / pack
- `status` JSON must expose top-level `dirty` for `tt kdb-track status-all`; nested `data` carries `corpus_hash`, `data_hash`, `reasons`.
- Policy `status` never runs `EnsureDataFromCorpus`: missing/empty data is clean even when corpus has seeds (unused until lookup/upsert expands).
- Distill writes a single `chunk-0000`; Pack fills real `content_hash` / chunk `sha256` (placeholders forbidden).
- Audit pack is included with policy in the MVP slice (decision B); corpus chunk kind is `events`.
- `dump` / `merge` may still be stubs until a later slice; systematize still chains distill→dump→merge→pack.

## Scan helper
- Candidate enumeration is `scripts/utils/scan_local_assets.sh` → `bin/scanlocal`, not a knowledge-CLI subcommand.
