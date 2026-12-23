#!/usr/bin/env bash
# Click-through test of the live presentation: starts an isolated Compose
# project (its own name, volume and host ports), clicks through every slide in
# Chromium and always removes the project (`down -v`) afterwards.
#
# It never touches the default `actionflow` Compose project. Needs Node and, once:
#   cd presentation && npm ci && npx playwright install chromium
# Overridable: PRESENT_E2E_PROJECT (actionflow-present-e2e), PRESENT_E2E_PORT
# (18082), PRESENT_E2E_API_PORT (28080), PRESENT_E2E_DB_PORT (25433),
# PRESENT_E2E_METRICS_PORT (29090). Arguments go to `playwright test`.
set -euo pipefail

cd "$(dirname "$0")/.."

PROJECT="${PRESENT_E2E_PROJECT:-actionflow-present-e2e}"
if [ "$PROJECT" = "actionflow" ]; then
  echo "present-e2e: refusing to use the default 'actionflow' project" >&2
  exit 2
fi
if [ ! -x presentation/node_modules/.bin/playwright ]; then
  echo "present-e2e: run first: cd presentation && npm ci && npx playwright install chromium" >&2
  exit 2
fi
export PRESENT_PORT="${PRESENT_E2E_PORT:-18082}"
export API_PORT="${PRESENT_E2E_API_PORT:-28080}"
export DB_PORT="${PRESENT_E2E_DB_PORT:-25433}"
export METRICS_PORT="${PRESENT_E2E_METRICS_PORT:-29090}"

compose() { docker compose -p "$PROJECT" --profile present "$@"; }

port_in_use() { (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; }
for port in "$PRESENT_PORT" "$API_PORT" "$DB_PORT" "$METRICS_PORT"; do
  if port_in_use "$port"; then
    echo "present-e2e: host port $port is already in use; set the PRESENT_E2E_*_PORT variables" >&2
    exit 2
  fi
done

status=1
cleanup() {
  if [ "$status" -ne 0 ]; then
    echo "present-e2e: FAILED - service logs:" >&2
    compose logs --no-color --tail 100 api demo-reader-role demo-events presentation >&2 || true
  fi
  echo "present-e2e: removing project $PROJECT"
  compose down -v --remove-orphans || true
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

echo "present-e2e: building and starting $PROJECT (presentation :$PRESENT_PORT)"
compose up -d --build --wait db api
compose up -d --build --wait presentation

(cd presentation && PRESENT_BASE_URL="http://127.0.0.1:$PRESENT_PORT" npx playwright test "$@")

status=0
echo "present-e2e: PASSED"
