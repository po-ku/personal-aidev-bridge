---
id: pr-prepare-and-workspace-close-skills
knowledge_id: pr-prepare-and-workspace-close-skills
title: PR prepare and workspace-close skills
status: current
category_path: agent-close-skills
created_at: 2026-12-06T22:19:44.82676367Z
last_updated: 2026-12-06T22:19:44.82676367Z
source_event_ids:
    - E-01M949D4N8XX4C61S484EHK8QX
    - E-01M9470BC0XT8T80N0SD6Q6XVW
---

# PR prepare and workspace-close skills

## Two skills, not one
- Branch-end work is two capabilities: `pr-prepare` on PR requests and `workspace-close` on WS close requests.
- `pr-prepare` alone does not close workspaces.

## pr-prepare
- Resolve target workspace (default: current).
- Launch a real Bugbot subagent (self-review alone is not enough).
- Fix high findings or get an explicit user waiver, then run `create-pull-request`.

## workspace-close
- Runs on repo root (main worktree).
- Fails if the PR is unmerged (`check_pr_merged.sh`); then pull, scan local assets, apply `bin/policy` / `bin/audit`, `restart_root_apps.sh`, then `tt close`.
- Copy judgments use policy KDB categories; do not hard-code path rules in the skill body beyond seed/policy lookup.
- No new `tt` subcommand for close or prepare.
