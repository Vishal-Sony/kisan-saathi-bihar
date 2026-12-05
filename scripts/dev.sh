#!/usr/bin/env bash
# Local dev loop: rebuilds and restarts the server whenever a source file changes.
# Usage: scripts/dev.sh   (Ctrl+C to stop). Reads .env if present. No extra tools needed.
set -u
cd "$(dirname "$0")/.."
[ -f .env ] && { set -a; . ./.env; set +a; }
export PORT="${PORT:-8090}"  # 8080 is often taken by other local apps
bin="$(mktemp -d)/server"
pid=""

snapshot() { find cmd internal -type f \( -name '*.go' -o -name '*.html' -o -name '*.css' -o -name '*.js' -o -name '*.json' \) -exec stat -f '%m %N' {} + 2>/dev/null | sort | shasum; }
stop() { [ -n "$pid" ] && kill "$pid" 2>/dev/null && wait "$pid" 2>/dev/null; pid=""; }
start() {
  stop
  if go build -o "$bin" ./cmd/server; then
    "$bin" & pid=$!
    echo "▶ running on http://localhost:$PORT (pid $pid)"
  else
    echo "✗ build failed; fix and save again"
  fi
}
trap 'stop; exit 0' INT TERM

start
last="$(snapshot)"
while sleep 1; do
  now="$(snapshot)"
  if [ "$now" != "$last" ]; then last="$now"; echo "↻ change detected, restarting"; start; fi
done
