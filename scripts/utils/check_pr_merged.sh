#!/usr/bin/env bash
set -euo pipefail
BRANCH="${1:-}"
[[ -n "$BRANCH" ]] || { echo '{"ok":false,"error":"usage: check_pr_merged.sh <branch>"}'; exit 2; }
GH_BIN="${GH_BIN:-gh}"
STATE="$("$GH_BIN" pr view "$BRANCH" --json state --jq .state)"
if [[ "$STATE" == "MERGED" ]]; then
  echo "{\"ok\":true,\"branch\":\"$BRANCH\",\"state\":\"MERGED\"}"
  exit 0
fi
echo "{\"ok\":false,\"branch\":\"$BRANCH\",\"state\":\"$STATE\",\"error\":\"PR is not merged\"}"
exit 1
