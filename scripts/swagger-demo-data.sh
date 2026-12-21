#!/usr/bin/env bash
# Seeds a fresh demo workspace through the API and writes a ready-to-paste
# sheet for the Swagger UI walkthrough (`make docs`) to demo-data/swagger-demo.md.
# Requires bash, curl and a running stack (`make up`). All identifiers are
# synthetic and random, so every run starts from a clean workspace.
set -euo pipefail

BASE="${BASE_URL:-http://localhost:8080}"
SWAGGER="${SWAGGER_URL:-http://localhost:${SWAGGER_PORT:-8081}}"
OUT="${OUT:-demo-data/swagger-demo.md}"

uuid() { od -An -N16 -tx1 /dev/urandom | tr -d ' \n' | sed -E 's/^(.{8})(.{4}).(.{3}).(.{3})(.{12})$/\1-\2-4\3-8\4-\5/'; }
WS="$(uuid)"        # demo workspace
OTHER_WS="$(uuid)"  # another tenant
MEETING="$(uuid)"   # meeting owned by the (simulated) PHP monolith
ASSIGNEE="$(uuid)"  # user owned by the (simulated) PHP monolith
KEY="demo-$(uuid)"  # idempotency key for the live create

field() { sed -n "s/.*\"$1\":\"\\([^\"]*\\)\".*/\\1/p" | head -1; }

# create BODY: creates a task in the demo workspace and prints its id.
create() {
  curl -sS -f -X POST "$BASE/v1/tasks" -H "X-Workspace-ID: $WS" \
    -H 'Content-Type: application/json' -d "$1" | field id
}

# set_status ID STATUS: moves a freshly created task (version 1) to STATUS.
set_status() {
  curl -sS -f -o /dev/null -X PATCH "$BASE/v1/tasks/$1" -H "X-Workspace-ID: $WS" \
    -H 'Content-Type: application/json' -H 'If-Match: "1"' -d "{\"status\":\"$2\"}"
}

if ! curl -sS -f -o /dev/null "$BASE/health/ready"; then
  echo "API at $BASE is not ready; start the stack with: make up" >&2
  exit 1
fi

# Five tasks from one meeting (three pages at limit=2) and one manual task.
create "{\"title\":\"Draft the Q1 roadmap summary\",\"meeting_id\":\"$MEETING\",\"source\":\"ai\",\"priority\":\"high\",\"assignee_id\":\"$ASSIGNEE\",\"due_at\":\"2027-01-15T12:00:00Z\"}" >/dev/null
create "{\"title\":\"Book a follow-up session with the design team\",\"meeting_id\":\"$MEETING\",\"source\":\"ai\"}" >/dev/null
# Plain assignments: inside "$(...)" bash would brace-expand the JSON bodies.
id=$(create "{\"title\":\"Collect feedback on the onboarding flow\",\"meeting_id\":\"$MEETING\",\"source\":\"ai\",\"priority\":\"low\",\"assignee_id\":\"$ASSIGNEE\"}")
set_status "$id" in_progress
id=$(create "{\"title\":\"Update the risk register\",\"meeting_id\":\"$MEETING\",\"source\":\"manual\"}")
set_status "$id" completed
id=$(create "{\"title\":\"Share the meeting notes\",\"meeting_id\":\"$MEETING\",\"source\":\"ai\"}")
set_status "$id" cancelled
create "{\"title\":\"Renew the staging TLS certificate\",\"priority\":\"high\"}" >/dev/null

mkdir -p "$(dirname "$OUT")"
sed -e "s|{{WS}}|$WS|g" -e "s|{{OTHER_WS}}|$OTHER_WS|g" -e "s|{{MEETING}}|$MEETING|g" \
  -e "s|{{ASSIGNEE}}|$ASSIGNEE|g" -e "s|{{KEY}}|$KEY|g" -e "s|{{SWAGGER}}|$SWAGGER|g" \
  -e "s|{{GENERATED}}|$(date -u +%Y-%m-%dT%H:%M:%SZ)|g" >"$OUT" <<'EOF'
# ActionFlow — Swagger UI demo sheet

Generated {{GENERATED}} by `scripts/swagger-demo-data.sh`. All identifiers are
synthetic. Run `make demo-data` again for a clean workspace (for example after a
rehearsal: the idempotency key below is then already used).

Swagger UI: {{SWAGGER}} (start with `make docs`)

| Name | Value |
|---|---|
| Workspace (`X-Workspace-ID`) | `{{WS}}` |
| Other workspace | `{{OTHER_WS}}` |
| Meeting (`meeting_id`) | `{{MEETING}}` |
| Assignee (`assignee_id`) | `{{ASSIGNEE}}` |
| `Idempotency-Key` | `{{KEY}}` |
| Nil UUID | `00000000-0000-0000-0000-000000000000` |

Seeded in the workspace: five tasks from the meeting (two `pending`, one
`in_progress`, one `completed`, one `cancelled`) and one manual task without a
meeting.

Swagger tips: "Try it out" is already on; fill the fields and press Execute.
Response headers (`etag`, `location`, `idempotent-replayed`) are listed under
the response body. Type `If-Match` with its quotes: `"1"`. Swagger may pre-fill
`limit=20` and `offset=0`; **clear `offset` whenever you send `cursor`**,
otherwise the API answers 400 ("cursor and offset must not be combined").

## A. Health

1. `GET /health/ready` → 200 `{"status":"ok"}`.

## B. List, filters, pagination — `GET /v1/tasks`

2. `X-Workspace-ID` = workspace, `meeting_id` = meeting, `limit` = 2 →
   200, 2 items (newest first), `has_more: true`, `next_cursor`. Copy `next_cursor`.
3. Same fields plus `cursor` = the copied value, `offset` cleared → the next
   2 items, none repeated. Once more with the new cursor → 1 item, `has_more: false`.
4. Leave a cursor in the `cursor` field and add `status` = `pending` → 400:
   the cursor was issued for different filters.
5. Clear `cursor`, set `status` = `in_progress` → 1 item.
6. `X-Workspace-ID` = other workspace, `meeting_id` = meeting → 200, `items: []`
   (tenant isolation).

## C. Create, idempotency, validation — `POST /v1/tasks`

7. `X-Workspace-ID` = workspace, `Idempotency-Key` = the key, body:

   ```json
   {
     "title": "Send the pricing summary to the client",
     "meeting_id": "{{MEETING}}",
     "source": "ai",
     "priority": "high",
     "assignee_id": "{{ASSIGNEE}}",
     "due_at": "2027-01-29T17:00:00+02:00"
   }
   ```

   → 201, `location`, `etag: "1"`, `due_at` normalised to UTC
   (`2027-01-29T15:00:00Z`). **Copy the `id`: it is TASK_ID below.**
8. Execute again unchanged → 201 with the same `id` and
   `idempotent-replayed: true`; no second task. (Adding spaces around the
   title still replays: the request hash is computed after normalisation.)
9. Same key, change the title to `"A different task"` → 409
   `idempotency-key-conflict`.
10. Clear `Idempotency-Key`. Body `{"title": "Check the budget", "source": "ai"}`
    → 422, pointer `/meeting_id` (AI items must reference a meeting).
11. Body `{"title": "Check the budget", "due_at": "next friday", "assignee_id": "not-a-uuid"}`
    → 422 with both errors at once.
12. Body `{"title": "Check the budget", "status": "completed"}` → 400 unknown
    field (`status` is not client-settable on create).

## D. Optimistic concurrency and lifecycle — `/v1/tasks/{id}`, id = TASK_ID

13. `GET` → 200, `etag: "1"`.
14. `PATCH`, `If-Match` = `"1"`, body `{"status": "in_progress"}` → 200, `etag: "2"`.
15. `PATCH`, `If-Match` = `"1"` again, body `{"priority": "low"}` → 412
    `stale-version` (someone else's write won; refetch and retry).
16. `PATCH`, `If-Match` = `"2"`, body `{"status": "pending"}` → 409
    `invalid-transition`.
17. `PATCH`, `If-Match` = `"2"`, body
    `{"description": "Pricing v2 attached", "assignee_id": null}` → 200,
    `etag: "3"`: description set, assignee cleared by `null`, omitted fields kept.
18. `GET` with `X-Workspace-ID` = other workspace → 404 (not 403: existence is
    not revealed).
19. `GET` with `X-Workspace-ID` = nil UUID → 400.

## E. Delete and replay

20. `PATCH`, `If-Match` = `"3"`, body `{"status": "completed"}` → `etag: "4"`.
21. `DELETE`, `If-Match` = `"4"` → 204. `GET` → 404.
22. `POST /v1/tasks` with the key and the body from step 7 → 201 with the
    original snapshot (`version: 1`, `status: pending`) and
    `idempotent-replayed: true`, although the task is gone.

## F. Evidence outside Swagger

Outbox of TASK_ID (replace the placeholder):

```sh
docker compose exec db psql -U actionflow -d actionflow -c \
  "SELECT event_type, version, payload, occurred_at FROM outbox_events
   WHERE aggregate_id = 'TASK_ID' ORDER BY version, occurred_at;"
```

Expected: `TaskCreated` v1, `TaskUpdated` v2 `["status"]`, v3
`["assignee_id", "description"]`, v4 `["status"]`, `TaskDeleted` v4. Nothing for
the replays, 409s, 412, 422s or the other workspace; no task content.

Metrics:

```sh
curl -s localhost:9090/metrics | grep -E 'actionflow_(conflicts|idempotent_replays)_total'
```

Not reachable from Swagger (it enforces required parameters): 401 without
`X-Workspace-ID` and 428 without `If-Match`. Show those with `make demo` or curl.
EOF

echo "Seeded workspace $WS; demo sheet written to $OUT"
