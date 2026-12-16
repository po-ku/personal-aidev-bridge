#!/usr/bin/env bash
set -euo pipefail

# run_app.sh — Run agentd or web in the foreground (exec) with a login-like PATH.
#
# launchd starts jobs with PATH=/usr/bin:/bin:/usr/sbin:/sbin, which hides the Cursor CLI
# ("agent" / "cursor-agent" in ~/.local/bin). Without it agentd does not register the "cursor"
# agent and POST /api/v1/sessions fails with "unknown agent: cursor".
# Used as the ProgramArguments of the LaunchAgents installed by install_launchagents.sh.

usage() {
  cat <<'EOF'
Usage: ./scripts/utils/run_app.sh <agentd|web> [--help]

Runs bin/<app> in the foreground with PATH extended by ~/.local/bin and Homebrew dirs.
  agentd  config: tmp/agentd.yaml if present, else settings/agentd.yaml
  web     config: tmp/web.yaml if present, else settings/web.yaml
          env:    sources tmp/vapid.env and tmp/web.env when present
Logs are appended to tmp/<app>.log.

Exit Codes:
  0 = (exec) / help shown
  1 = invalid usage or missing binary
EOF
}

if [[ "${1:-}" == "--help" || "${1:-}" == "-h" ]]; then
  usage
  exit 0
fi

APP="${1:-}"
case "$APP" in
  agentd | web) ;;
  *)
    usage >&2
    exit 1
    ;;
esac

ROOT="${ROOT:-$(cd "$(dirname "$0")/../.." && pwd)}"
TMP="$ROOT/tmp"
BIN="$ROOT/bin/$APP"
mkdir -p "$TMP"

if [[ ! -x "$BIN" ]]; then
  echo "missing executable $BIN" >&2
  exit 1
fi

export PATH="$HOME/.local/bin:/opt/homebrew/bin:/opt/homebrew/sbin:/usr/local/bin:$PATH"

config="$ROOT/settings/$APP.yaml"
if [[ -f "$TMP/$APP.yaml" ]]; then
  config="$TMP/$APP.yaml"
fi

cd "$ROOT"

if [[ "$APP" == "web" ]]; then
  set -a
  # shellcheck disable=SC1091
  [[ -f "$TMP/vapid.env" ]] && source "$TMP/vapid.env"
  # shellcheck disable=SC1091
  [[ -f "$TMP/web.env" ]] && source "$TMP/web.env"
  set +a
fi

exec "$BIN" -config "$config" >>"$TMP/$APP.log" 2>&1
