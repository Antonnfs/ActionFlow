#!/usr/bin/env bash
# Repeatable ActionFlow demo against a running stack (`make up`).
# Requires only bash and curl. Uses synthetic, randomly generated identifiers.
set -euo pipefail

BASE="${BASE_URL:-http://localhost:8080}"
uuid() { od -An -N16 -tx1 /dev/urandom | tr -d ' \n' | sed -E 's/^(.{8})(.{4}).(.{3}).(.{3})(.{12})$/\1-\2-4\3-8\4-\5/'; }
WS="$(uuid)"        # demo workspace
OTHER_WS="$(uuid)"  # another tenant
MEETING="$(uuid)"   # meeting owned by the (simulated) PHP monolith
KEY="demo-$(uuid)"  # idempotency key

step() { printf '\n\033[1m== %s\033[0m\n' "$*"; }
# req METHOD PATH WORKSPACE [curl args...]: prints status line, ETag/Location and body.
req() {
  local method=$1 path=$2 ws=$3; shift 3
  curl -sS -i -X "$method" "$BASE$path" -H "X-Workspace-ID: $ws" "$@" \
    | tr -d '\r' | grep -Ei '^(HTTP/|etag:|location:)|^\{' || true
}
field() { sed -n "s/.*\"$1\":\"\\([^\"]*\\)\".*/\\1/p" | head -1; }

AI_TASK="{\"title\":\"Send the pricing summary to the client\",\"meeting_id\":\"$MEETING\",\"source\":\"ai\",\"priority\":\"high\",\"due_at\":\"2026-12-31T17:00:00+02:00\"}"

step "Readiness"
curl -sS "$BASE/health/ready"; echo

step "1. Create an AI action item (Idempotency-Key: $KEY)"
CREATED="$(req POST /v1/tasks "$WS" -H 'Content-Type: application/json' -H "Idempotency-Key: $KEY" -d "$AI_TASK")"
echo "$CREATED"
ID="$(echo "$CREATED" | field id)"

step "2. Retry the same request -> identical 201 replay, no new task"
req POST /v1/tasks "$WS" -H 'Content-Type: application/json' -H "Idempotency-Key: $KEY" -d "$AI_TASK"

step "3. Same key, changed payload -> 409"
req POST /v1/tasks "$WS" -H 'Content-Type: application/json' -H "Idempotency-Key: $KEY" \
  -d "{\"title\":\"A different task\",\"meeting_id\":\"$MEETING\",\"source\":\"ai\"}"

step "4. List action items of the meeting"
req GET "/v1/tasks?meeting_id=$MEETING" "$WS"

step "5. Start work with If-Match: \"1\" -> 200, ETag \"2\""
req PATCH "/v1/tasks/$ID" "$WS" -H 'Content-Type: application/json' -H 'If-Match: "1"' -d '{"status":"in_progress"}'

step "6. Stale update with If-Match: \"1\" -> 412"
req PATCH "/v1/tasks/$ID" "$WS" -H 'Content-Type: application/json' -H 'If-Match: "1"' -d '{"priority":"low"}'

step "7. Invalid transition in_progress -> pending -> 409"
req PATCH "/v1/tasks/$ID" "$WS" -H 'Content-Type: application/json' -H 'If-Match: "2"' -d '{"status":"pending"}'

step "8. Tenant isolation: another workspace gets 404 and an empty list"
req GET "/v1/tasks/$ID" "$OTHER_WS"
req GET "/v1/tasks?meeting_id=$MEETING" "$OTHER_WS"

step "9. Missing identity -> 401"
curl -sS "$BASE/v1/tasks"; echo

step "10. Complete, then delete with the current ETag"
req PATCH "/v1/tasks/$ID" "$WS" -H 'Content-Type: application/json' -H 'If-Match: "2"' -d '{"status":"completed"}'
req DELETE "/v1/tasks/$ID" "$WS" -H 'If-Match: "3"'

step "11. Replay after deletion still returns the original 201 snapshot"
req POST /v1/tasks "$WS" -H 'Content-Type: application/json' -H "Idempotency-Key: $KEY" -d "$AI_TASK"

printf '\nDemo finished. Run the tests with: make test && make test-integration\n'
