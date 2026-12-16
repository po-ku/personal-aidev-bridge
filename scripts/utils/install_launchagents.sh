#!/usr/bin/env bash
set -euo pipefail

# install_launchagents.sh — Install per-user LaunchAgents so agentd and web start at login
# and are restarted when they exit (RunAtLoad + KeepAlive).

usage() {
  cat <<'EOF'
Usage: ./scripts/utils/install_launchagents.sh [--dry-run | --uninstall | --help]

Writes ~/Library/LaunchAgents/pab.agentd.plist and pab.web.plist, then (re)loads them.
Each job runs scripts/utils/run_app.sh <app> with PATH covering ~/.local/bin (Cursor CLI).
Jobs previously registered with "launchctl submit" under the same labels are removed first.

Options:
  --dry-run    Print the plists and the launchctl commands; change nothing
  --uninstall  Unload and delete the plists (processes are stopped)
  --help       Show this help message

Notes:
  - Sleep/wake keeps processes alive; LaunchAgents additionally cover login, reboot and crashes.
  - Run ./scripts/process/build.sh first so that bin/agentd and bin/web exist.
  - Logs: tmp/agentd.log, tmp/web.log (launchd stderr: tmp/launchctl_<app>.err)

Exit Codes:
  0 = success
  1 = failure
EOF
}

MODE=install
case "${1:-}" in
  "") ;;
  --dry-run) MODE=dry-run ;;
  --uninstall) MODE=uninstall ;;
  --help | -h)
    usage
    exit 0
    ;;
  *)
    usage >&2
    exit 1
    ;;
esac

ROOT="${ROOT:-$(cd "$(dirname "$0")/../.." && pwd)}"
TMP="$ROOT/tmp"
AGENTS_DIR="$HOME/Library/LaunchAgents"
DOMAIN="gui/$(id -u)"
APPS=(agentd web)

plist_path() { echo "$AGENTS_DIR/pab.$1.plist"; }

render_plist() {
  local app="$1"
  cat <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>pab.$app</string>
  <key>ProgramArguments</key>
  <array>
    <string>$ROOT/scripts/utils/run_app.sh</string>
    <string>$app</string>
  </array>
  <key>WorkingDirectory</key>
  <string>$ROOT</string>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>ThrottleInterval</key>
  <integer>10</integer>
  <key>StandardErrorPath</key>
  <string>$TMP/launchctl_$app.err</string>
  <key>StandardOutPath</key>
  <string>$TMP/launchctl_$app.out</string>
</dict>
</plist>
EOF
}

unload() {
  local app="$1"
  launchctl bootout "$DOMAIN/pab.$app" 2>/dev/null || true
  launchctl remove "pab.$app" 2>/dev/null || true # job registered via "launchctl submit"
}

if [[ "$MODE" == "dry-run" ]]; then
  for app in "${APPS[@]}"; do
    echo "--- $(plist_path "$app")"
    render_plist "$app"
    echo "dry-run: launchctl bootout $DOMAIN/pab.$app; launchctl remove pab.$app"
    echo "dry-run: launchctl bootstrap $DOMAIN $(plist_path "$app")"
  done
  exit 0
fi

if [[ "$MODE" == "uninstall" ]]; then
  for app in "${APPS[@]}"; do
    unload "$app"
    rm -f "$(plist_path "$app")"
  done
  echo '{"ok":true,"action":"uninstall"}'
  exit 0
fi

for app in "${APPS[@]}"; do
  if [[ ! -x "$ROOT/bin/$app" ]]; then
    echo "{\"ok\":false,\"error\":\"missing executable $ROOT/bin/$app (run scripts/process/build.sh)\"}" >&2
    exit 1
  fi
done

mkdir -p "$AGENTS_DIR" "$TMP"
chmod +x "$ROOT/scripts/utils/run_app.sh"

for app in "${APPS[@]}"; do
  unload "$app"
  render_plist "$app" >"$(plist_path "$app")"
  plutil -lint "$(plist_path "$app")" >/dev/null
done

# Both old processes must be gone before the new ones bind their ports.
sleep 1
for app in "${APPS[@]}"; do
  launchctl bootstrap "$DOMAIN" "$(plist_path "$app")"
done

echo '{"ok":true,"action":"install","labels":["pab.agentd","pab.web"]}'
