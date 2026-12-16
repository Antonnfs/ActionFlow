#!/usr/bin/env bash
# End-to-end tests against the real deployed artifact: builds the Docker image,
# starts an isolated Compose project (its own name, volume and host ports),
# waits for readiness, runs the e2e Go tests and the demo script against it,
# and always removes the project (`down -v`) afterwards.
#
# It never touches the default `actionflow` Compose project. Overridable:
#   E2E_PROJECT (actionflow-e2e), E2E_API_PORT (18080), E2E_DB_PORT (15433),
#   E2E_METRICS_PORT (19090), E2E_PULL (missing: use local images when present),
#   E2E_READY_TIMEOUT seconds (90). POSTGRES_USER/PASSWORD/DB as in compose.yaml.
set -euo pipefail

cd "$(dirname "$0")/.."

PROJECT="${E2E_PROJECT:-actionflow-e2e}"
if [ "$PROJECT" = "actionflow" ]; then
  echo "e2e: refusing to use the default 'actionflow' project" >&2
  exit 2
fi
export API_PORT="${E2E_API_PORT:-18080}"
export DB_PORT="${E2E_DB_PORT:-15433}"
export METRICS_PORT="${E2E_METRICS_PORT:-19090}"
PULL="${E2E_PULL:-missing}"
READY_TIMEOUT="${E2E_READY_TIMEOUT:-90}"

compose() { docker compose -p "$PROJECT" "$@"; }

port_in_use() { (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; }
for port in "$API_PORT" "$DB_PORT" "$METRICS_PORT"; do
  if port_in_use "$port"; then
    echo "e2e: host port $port is already in use; set E2E_API_PORT/E2E_DB_PORT/E2E_METRICS_PORT" >&2
    exit 2
  fi
done

status=1
cleanup() {
  if [ "$status" -ne 0 ]; then
    echo "e2e: FAILED - logs of api and migrate:" >&2
    compose logs --no-color api migrate >&2 || true
  fi
  echo "e2e: removing project $PROJECT"
  compose down -v --remove-orphans || true
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

echo "e2e: building image and starting $PROJECT (api :$API_PORT, metrics :$METRICS_PORT, db :$DB_PORT)"
compose up -d --build --pull "$PULL" --wait db api

base="http://127.0.0.1:$API_PORT"
deadline=$((SECONDS + READY_TIMEOUT))
until curl -fsS -o /dev/null "$base/health/ready"; do
  if [ "$SECONDS" -ge "$deadline" ]; then
    echo "e2e: $base/health/ready not ready after ${READY_TIMEOUT}s" >&2
    exit 1
  fi
  sleep 1
done
echo "e2e: API ready"

# Local-only development credentials from compose.yaml defaults (not secrets);
# the URL itself is never printed.
db_url="postgres://${POSTGRES_USER:-actionflow}:${POSTGRES_PASSWORD:-actionflow}@127.0.0.1:$DB_PORT/${POSTGRES_DB:-actionflow}?sslmode=disable"

E2E_BASE_URL="$base" \
E2E_METRICS_URL="http://127.0.0.1:$METRICS_PORT" \
E2E_DATABASE_URL="$db_url" \
E2E_COMPOSE_PROJECT="$PROJECT" \
  go test -count=1 -race -timeout 10m -v -tags=e2e ./tests/e2e/...

echo "e2e: demo smoke check"
demo_out="$(BASE_URL="$base" ./scripts/demo.sh)"
echo "$demo_out"
for expected in 'HTTP/1.1 201' 'HTTP/1.1 409' 'HTTP/1.1 412' 'HTTP/1.1 404' 'HTTP/1.1 204'; do
  if ! grep -q "$expected" <<<"$demo_out"; then
    echo "e2e: demo output lacks $expected" >&2
    exit 1
  fi
done

status=0
echo "e2e: PASSED"
