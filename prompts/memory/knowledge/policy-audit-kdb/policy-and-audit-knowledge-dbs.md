---
id: policy-and-audit-knowledge-dbs
knowledge_id: policy-and-audit-knowledge-dbs
title: Policy and audit knowledge DBs
status: current
category_path: policy-audit-kdb
created_at: 2026-12-06T22:19:44.813785685Z
last_updated: 2026-12-06T22:19:44.813785685Z
source_event_ids:
    - E-01M95KQM9MT263QG51FGMW5MQJ
    - E-01M951YSW7Z99EY4HBZDRE1K5T
---

# Policy and audit knowledge DBs

## Separation
- Local asset next-time rules live in the **policy** KDB (`bin/policy`).
- Close/decision facts are append-only in the **audit** KDB (`bin/audit`).
- Neither CLI copies files or closes workspaces (no side effects on worktrees).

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
