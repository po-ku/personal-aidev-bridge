#!/usr/bin/env bash
set -euo pipefail

ROOT="${ROOT:-$(git rev-parse --show-toplevel)}"
DRY_RUN=false
if [[ "${1:-}" == "--dry-run" ]]; then
  DRY_RUN=true
fi

TMP="$ROOT/tmp"
BIN="$ROOT/bin"
mkdir -p "$TMP"

agentd_config="$ROOT/settings/agentd.yaml"
if [[ -f "$TMP/agentd.yaml" ]]; then
  agentd_config="$TMP/agentd.yaml"
fi
web_config="$ROOT/settings/web.yaml"
if [[ -f "$TMP/web.yaml" ]]; then
  web_config="$TMP/web.yaml"
fi

# When LaunchAgents are installed (install_launchagents.sh), launchd owns the processes:
# restart through it instead of spawning a second copy that would fight for the ports.
LAUNCH_AGENTS_DIR="${LAUNCH_AGENTS_DIR:-$HOME/Library/LaunchAgents}"
if [[ -f "$LAUNCH_AGENTS_DIR/pab.agentd.plist" && -f "$LAUNCH_AGENTS_DIR/pab.web.plist" ]]; then
  DOMAIN="gui/$(id -u)"
  if [[ "$DRY_RUN" == true ]]; then
    echo "dry-run: launchctl kickstart -k $DOMAIN/pab.agentd"
    echo "dry-run: launchctl kickstart -k $DOMAIN/pab.web"
    exit 0
  fi
  launchctl kickstart -k "$DOMAIN/pab.agentd"
  launchctl kickstart -k "$DOMAIN/pab.web"
  sleep 1
  job_pid() { launchctl list "$1" 2>/dev/null | awk -F' = ' '/"PID"/ {gsub(/;/, "", $2); print $2}'; }
  AGENTD_PID="$(job_pid pab.agentd)"
  WEB_PID="$(job_pid pab.web)"
  if [[ -z "$AGENTD_PID" || -z "$WEB_PID" ]]; then
    echo "{\"ok\":false,\"error\":\"launchd job not running\",\"agentd_pid\":\"${AGENTD_PID}\",\"web_pid\":\"${WEB_PID}\"}" >&2
    exit 1
  fi
  echo "{\"ok\":true,\"agentd_pid\":$AGENTD_PID,\"web_pid\":$WEB_PID}"
  exit 0
fi

if [[ "$DRY_RUN" == true ]]; then
  echo "dry-run: stop agentd/web if pid files exist under $TMP"
  echo "dry-run: start $BIN/agentd -config $agentd_config (pid $TMP/agentd.pid, log $TMP/agentd.log)"
  echo "dry-run: start $BIN/web -config $web_config (pid $TMP/web.pid, log $TMP/web.log); source tmp/vapid.env and tmp/web.env when present"
  exit 0
fi

stop_pid() {
  local name="$1"
  local pidfile="$TMP/${name}.pid"
  if [[ ! -f "$pidfile" ]]; then
    return 0
  fi
  local pid
  pid="$(tr -d '[:space:]' <"$pidfile" || true)"
  if [[ -z "$pid" ]]; then
    rm -f "$pidfile"
    return 0
  fi
  if kill -0 "$pid" 2>/dev/null; then
    kill "$pid" 2>/dev/null || true
    # Wait briefly for exit; ignore stubborn processes after timeout.
    for _ in 1 2 3 4 5; do
      kill -0 "$pid" 2>/dev/null || break
      sleep 0.2
    done
    kill -0 "$pid" 2>/dev/null && kill -9 "$pid" 2>/dev/null || true
  fi
  rm -f "$pidfile"
}

stop_pid agentd
stop_pid web

if [[ ! -x "$BIN/agentd" ]]; then
  echo "{\"ok\":false,\"error\":\"missing executable $BIN/agentd\"}" >&2
  exit 1
fi
if [[ ! -x "$BIN/web" ]]; then
  echo "{\"ok\":false,\"error\":\"missing executable $BIN/web\"}" >&2
  exit 1
fi

(
  cd "$ROOT"
  nohup "$BIN/agentd" -config "$agentd_config" >"$TMP/agentd.log" 2>&1 &
  echo $! >"$TMP/agentd.pid"
)

# Give the process a moment to either stay up or exit.
sleep 0.2
AGENTD_PID="$(tr -d '[:space:]' <"$TMP/agentd.pid")"
if ! kill -0 "$AGENTD_PID" 2>/dev/null; then
  echo "{\"ok\":false,\"error\":\"agentd failed to stay running\",\"log\":\"$TMP/agentd.log\"}" >&2
  exit 1
fi

(
  cd "$ROOT"
  set -a
  [[ -f "$TMP/vapid.env" ]] && # shellcheck disable=SC1090
    source "$TMP/vapid.env"
  [[ -f "$TMP/web.env" ]] && # shellcheck disable=SC1090
    source "$TMP/web.env"
  set +a
  nohup "$BIN/web" -config "$web_config" >"$TMP/web.log" 2>&1 &
  echo $! >"$TMP/web.pid"
)

sleep 0.2
WEB_PID="$(tr -d '[:space:]' <"$TMP/web.pid")"
if ! kill -0 "$WEB_PID" 2>/dev/null; then
  echo "{\"ok\":false,\"error\":\"web failed to stay running\",\"log\":\"$TMP/web.log\"}" >&2
  exit 1
fi

echo "{\"ok\":true,\"agentd_pid\":$AGENTD_PID,\"web_pid\":$WEB_PID}"
