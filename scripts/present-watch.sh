#!/usr/bin/env bash
# Shows every API call of the live presentation in this terminal, in colour.
# Start the presentation first (./scripts/present.sh), then open the address
# printed here instead of the usual one.
#
#   ./scripts/present-watch.sh           short IDs
#   FULL=1 ./scripts/present-watch.sh    complete IDs
#
# Demo only: it prints full request and response bodies, so use synthetic data.
# WATCH_PORT (default 8083) is published on 127.0.0.1 only.
set -euo pipefail
cd "$(dirname "$0")/.."

PORT="${WATCH_PORT:-8083}"
if [ -z "$(docker compose --profile present ps -q --status running presentation)" ]; then
  echo "The presentation is not running. Start it first: ./scripts/present.sh" >&2
  exit 1
fi

tty=()
if [ -t 0 ] && [ -t 1 ]; then tty=(-it); fi

# The container runs in UTC; use the clock of this computer.
ZONE="${TZ:-$(readlink /etc/localtime 2>/dev/null | sed 's#.*zoneinfo/##' || true)}"

exec docker run --rm --init ${tty[@]+"${tty[@]}"} \
  --name actionflow-present-watch \
  --network actionflow_default \
  --read-only --cap-drop ALL --user node \
  -p "127.0.0.1:$PORT:8080" \
  -v "$PWD/scripts/present-watch.mjs:/watch.mjs:ro" \
  -e "PUBLIC_URL=http://localhost:$PORT" -e "FULL=${FULL:-0}" -e "TZ=${ZONE:-UTC}" \
  node:24-alpine node /watch.mjs
