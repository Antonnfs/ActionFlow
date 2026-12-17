# ActionFlow — Meeting Action Items Service

A small, independently deployable REST backend for action items that come out of
meetings. It is a take-home prototype: Go, PostgreSQL, `net/http`, `pgx/v5`, `slog`.
No transcription, LLM calls or frontend are included.

- Contract: [api/openapi.yaml](api/openapi.yaml)
- Architecture note: [docs/architecture.md](docs/architecture.md)
- AI development log: [docs/ai-usage.md](docs/ai-usage.md)
- Specification: [SPEC.md](SPEC.md)

## Features

- Workspace-scoped CRUD for action items with validation and a status lifecycle.
- Optimistic concurrency (`ETag` / `If-Match`) and idempotent creates (`Idempotency-Key`).
- Offset **and** cursor (keyset) pagination with filters.
- Transactional outbox: thin `TaskCreated` / `TaskUpdated` / `TaskDeleted` events
  written in the same transaction as each mutation (no publisher yet).
- Prometheus metrics on a separate port; structured request logs; health endpoints.

> **Security warning.** The only identity adapter is `DEV_AUTH=true`, which trusts the
> `X-Workspace-ID` header from any client. It is **insecure** and exists for local demos
> only. It is not production authentication and provides no real tenant security.

## Prerequisites

- Docker with Compose v2 (for the stack and integration tests)
- Go 1.26.5 (only for running tests/builds outside Docker)
- `make`, `curl`, `bash`

## Quick start

```sh
make up      # builds the image, starts PostgreSQL, runs migrations, starts the API
make demo    # scripted walkthrough (see below)
make down    # stop (data volume kept; `docker compose down -v` wipes it)
```

The API listens on `http://localhost:8080`, Prometheus metrics on
`http://localhost:9090/metrics`, PostgreSQL on host port `5433` (chosen to avoid
clashing with a locally installed PostgreSQL). All are published on 127.0.0.1 only.

## Migrations

Versioned SQL lives in [migrations/](migrations/) and is embedded into the binary.
They run as a **single, explicit step**: the one-shot `migrate` Compose service
(`actionflow migrate`) must complete successfully before `api` starts. A PostgreSQL
advisory lock serialises concurrent runners. Run it manually with `make migrate`.

## Configuration

| Variable | Default (Compose) | Meaning |
|---|---|---|
| `DATABASE_URL` | `postgres://actionflow:actionflow@db:5432/actionflow?sslmode=disable` | Required. Pool size via `pool_max_conns=N` URL parameter. |
| `HTTP_ADDR` | `:8080` | Listen address. |
| `DEV_AUTH` | `true` | Must be exactly `true`, otherwise `serve` refuses to start (no identity adapter). |
| `METRICS_ADDR` | `:9090` (api service) | Optional listen address of the separate Prometheus `/metrics` server. Empty (the binary's default) = no metrics server. Must differ from `HTTP_ADDR`. |

Compose also reads `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`, `DB_PORT`,
`API_PORT` and `METRICS_PORT` (host port for metrics, default `9090`) from the shell or
a local `.env` file. The defaults are local-only
development values, not secrets. To override them, start from the template:
`cp .env.example .env` (`.env` is git-ignored).

Fixed operational bounds: HTTP read-header 5s / read 10s / write 15s / idle 60s,
16 KiB headers, 64 KiB bodies, 5s per database call, 2s readiness ping (the
metrics server uses the same HTTP timeouts). On
SIGINT/SIGTERM `/health/ready` returns 503 for a 5s drain (so load balancers stop
routing; liveness stays 200), then the API server and then the metrics server shut
down gracefully within 15s; a second signal exits immediately. Compose sets `stop_grace_period: 25s` to cover both.

## API examples

All `/v1/tasks` requests need `X-Workspace-ID`. Identifiers below are synthetic.

```sh
WS=11111111-1111-4111-8111-111111111111
MEETING=22222222-2222-4222-8222-222222222222

# Create (optionally idempotent)
curl -i -X POST localhost:8080/v1/tasks \
  -H "X-Workspace-ID: $WS" -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: create-123' \
  -d "{\"title\":\"Send recap\",\"meeting_id\":\"$MEETING\",\"source\":\"ai\",\"due_at\":\"2026-12-31T17:00:00Z\"}"
# -> 201, Location: /v1/tasks/{id}, ETag: "1"

# Get / list with filters
curl -i localhost:8080/v1/tasks/$ID -H "X-Workspace-ID: $WS"
curl "localhost:8080/v1/tasks?meeting_id=$MEETING&status=pending&limit=20" -H "X-Workspace-ID: $WS"
# -> {"items":[...],"limit":20,"offset":0,"has_more":true,"next_cursor":"eyJ2Ijox..."}
# Next page: same filters plus the returned cursor (instead of offset)
curl "localhost:8080/v1/tasks?meeting_id=$MEETING&status=pending&limit=20&cursor=$NEXT_CURSOR" -H "X-Workspace-ID: $WS"

# Partial update: omitted = unchanged, null = clear; If-Match is required
curl -i -X PATCH localhost:8080/v1/tasks/$ID \
  -H "X-Workspace-ID: $WS" -H 'Content-Type: application/json' -H 'If-Match: "1"' \
  -d '{"status":"in_progress","assignee_id":null}'
# -> 200, ETag: "2"

# Delete (hard delete); If-Match is required
curl -i -X DELETE localhost:8080/v1/tasks/$ID -H "X-Workspace-ID: $WS" -H 'If-Match: "2"'
# -> 204

curl localhost:8080/health/live
curl localhost:8080/health/ready   # 503 when the database is unreachable
```

Errors are `application/problem+json` (RFC 9457) with `type`, `title`, `status`,
`detail`, `instance`, `request_id` and, for 422, `errors[{pointer, detail}]`.

## Behaviour notes (decisions)

- **Status codes:** 400 for malformed JSON, trailing data, unknown fields, duplicate
  fields, wrong JSON types, invalid UTF-8 and bad query/header/path values; 422 for
  well-typed but invalid values (UUID/enum/timestamp strings, title length, `null` on
  required fields, empty PATCH, `source=ai` without `meeting_id`). PATCH with
  `meeting_id`/`source` is an unknown field (400) because they are immutable.
- **Duplicate JSON fields** (e.g. `{"title":null,"title":"x"}`) are rejected with 400
  rather than silently applying the last one. Field names are matched
  case-insensitively (Go `encoding/json`), so `title` and `TITLE` also count as duplicates.
- **UUIDs** must be canonical (36 characters, hyphenated) and not the nil UUID
  `00000000-0000-0000-0000-000000000000`: nil `X-Workspace-ID`, path IDs and list
  filters → 400; nil `meeting_id`/`assignee_id` in a body → 422.
- **Lifecycle:** `pending → in_progress | completed | cancelled`, `in_progress →
  completed | cancelled`; repeating the same status is allowed; otherwise terminal (409).
  Metadata edits on terminal tasks are allowed.
- **Versioning:** every successful PATCH increments `version`, even if the submitted
  values equal the current ones — the client's write intent is what is versioned and
  it keeps ETag semantics simple.
- **If-Match:** exactly one strong tag holding a positive integer (`"3"`). Wildcard,
  weak and multiple tags → 400. Stale → 412. Precedence on PATCH:
  415 → 413/400 → 428/400 → 422 → 404 → 412 → 409.
- **Idempotency:** the key is scoped per workspace and operation. The request hash is
  computed over the *normalized* input (trimmed title, defaults, UTC microsecond
  timestamps), so semantically equal retries match. A replay returns the original 201
  snapshot even after the task was updated or deleted (its ETag `"1"` may then be stale).
  Failed requests store nothing. Keys are retained indefinitely in this prototype.
  Keys must be 1–128 visible ASCII characters (`!`–`~`, no spaces); anything else → 400.
  A replayed response carries `Idempotent-Replayed: true` (absent on the original) and
  is logged as `idempotent replay` with `request_id` and `idempotent_replay=true` (no
  task content), so replay rates can be monitored. The record stores a task snapshot
  and re-renders the 201 from it, rather than storing the raw original
  response/headers as SPEC §7 describes; the snapshot has no schema version. Both are
  open decisions.
- **Caching:** task, list, health and problem responses send `Cache-Control: no-store`
  because they carry tenant data.
- **Title length** counts Unicode code points after trimming; `description` is stored
  as sent (`""` is distinct from `null`).
- **Timestamps** are generated by the service (UTC, microsecond precision) and
  `due_at` is normalised the same way; past due dates are allowed.
- **Pagination:** `created_at DESC, id DESC`, in two modes with one response shape
  (`items`, `limit`, `offset`, `has_more`, `next_cursor`).
  - *Offset mode* (`offset`, unchanged): concurrent inserts or deletes between page
    requests can shift items (skips/duplicates).
  - *Cursor mode* (`cursor`): keyset pagination, `(created_at, id) < (last item)`,
    served by the existing `(workspace_id[, filter], created_at DESC, id DESC)`
    indexes. Stable under concurrent writes: no duplicates, and tasks that existed
    for the whole walk are not skipped; tasks created meanwhile are not returned.
  - `next_cursor` is returned in both modes whenever `has_more` is true (else
    `null`), so clients can start with a plain first page and then follow it.
  - The cursor is opaque base64url JSON (version, last item's `created_at` and `id`,
    and a fingerprint of the filters). It is not signed: it holds no secret and
    every query is still scoped by the caller's workspace, so a foreign cursor can
    never reveal another workspace's tasks. `cursor` + `offset`, a cursor used with
    different filters, or a malformed, oversized (> 512 bytes), wrong-version or
    tampered cursor → 400. `limit` may change between pages.
  - Unknown or repeated query parameters → 400; `limit` 1–100, `offset` 0–10000. The
    bounds are domain constants (`task.DefaultListLimit`, `MaxListLimit`,
    `MaxListOffset`) enforced by the service as well as the HTTP layer, which also
    rejects an offset combined with a cursor position.

## Outbox (events)

Every successful create, PATCH and DELETE inserts one row into `outbox_events` in the
**same transaction** as the task change (migration `00003_outbox_events.sql`):
`event_id`, `workspace_id`, `aggregate_type` (`task`), `aggregate_id` (task ID),
`event_type` (`TaskCreated` | `TaskUpdated` | `TaskDeleted`), `version`, `occurred_at`,
`payload`, `published_at` (always NULL for now).

- **Thin events (data minimisation):** no title, description or other task content.
  `payload` is `{"fields":[...]}` with the *names* of the submitted PATCH fields for
  `TaskUpdated` (e.g. `{"fields":["status","title"]}`), and `{}` otherwise. Consumers
  fetch current state through the API.
- **Version:** `1` for `TaskCreated`, the new version for `TaskUpdated`, the deleted
  version (the `If-Match` value) for `TaskDeleted`. `occurred_at` is the mutation's
  timestamp (`created_at` / `updated_at`; the service clock for deletes).
- **No event** for an idempotent replay or a failed mutation (validation, 404, 412,
  409, or any rollback). Events have no foreign key to `tasks`, so `TaskDeleted`
  survives the hard delete.
- **No publisher or relay is implemented** and nothing is delivered anywhere. A
  partial index on unpublished rows (`occurred_at, event_id`) is ready for a future
  at-least-once relay; consumers will then need to be idempotent (dedupe by
  `event_id`, order per task by `version`).
- **Retention:** outbox rows are kept indefinitely until a relay/retention job exists.
  They hold no task content but do hold workspace and task IDs; the retention period
  is a decision for the data-protection owner.

## Metrics

With `METRICS_ADDR` set (Compose: `:9090`), a second HTTP server serves only
`GET /metrics` (Prometheus text format) from a dedicated registry; it does not serve
the task API, and the API port does not serve `/metrics`. Scrape locally with:

```sh
curl localhost:9090/metrics
```

| Metric | Type | Labels |
|---|---|---|
| `actionflow_http_requests_total` | counter | `method`, `route`, `status` |
| `actionflow_http_request_duration_seconds` | histogram | `method`, `route`, `status` |
| `actionflow_idempotent_replays_total` | counter | — |
| `actionflow_conflicts_total` | counter | `reason`: `stale_version`, `invalid_transition`, `idempotency_conflict` |
| `actionflow_db_pool_{acquired,idle,total,max}_connections` | gauge | — |
| `actionflow_db_pool_acquires_total`, `_acquire_duration_seconds_total`, `_empty_acquires_total`, `_canceled_acquires_total` | counter | — |
| `go_*`, `process_*` | Go runtime and process collectors | — |

Labels are bounded: `route` is the matched route pattern (e.g. `/v1/tasks/{id}`, or
`unmatched`), never the raw path; methods outside the standard set are folded into
`other`; no IDs, workspaces or query strings. The `/metrics` endpoint has no
authentication — keep it on a private network (Compose binds it to 127.0.0.1). The
per-request log line also includes `route`.

## Demo

`make demo` (or `./scripts/demo.sh`, needs only bash and curl) runs against the
running stack: creates an AI action item, retries it (identical replay), conflicts
with a changed payload (409), lists by meeting, updates with an ETag, shows a stale
update (412) and an invalid transition (409), demonstrates tenant isolation (404 /
empty list) and missing identity (401), deletes, and replays after deletion.

## Tests

```sh
make test               # domain + httptest transport + config tests, with -race; no Docker
make test-integration   # starts the Compose DB, creates actionflow_test, runs real-PostgreSQL tests
make test-integration-run  # same tests against an existing TEST_DATABASE_URL (no Docker; used by CI)
make check              # fmt-check, vet, test, build, test-integration
make e2e                # black-box tests against the Docker image in an isolated Compose stack
```

Integration tests (`-tags=integration`) fail — not skip — when `TEST_DATABASE_URL`
is missing. Each test uses a random workspace and deletes its rows (tasks,
idempotency keys, outbox events) afterwards. They cover CRUD and persistence across a
service restart, tenant isolation, filters / ordering / pagination boundaries,
concurrent PATCHes with one ETag (exactly one success and exactly one `TaskUpdated`
event), concurrent DELETE vs PATCH with one ETag (exactly one success, the other
404/412), idempotent replay/conflict/cross-workspace independence, concurrent
same-key creates with the same payload (exactly one row and one event) and with
different payloads (one 201, the rest 409), rollback leaving no reservation and no
event, replay after update/delete, DB CHECK constraints (asserting SQLSTATE 23514),
one outbox event per create/PATCH/DELETE with the expected fields and no task content
(none for replays, 404, 409, 412, 422 or cross-tenant attempts), and cursor
pagination (every task exactly once, stable when tasks are inserted between pages
while offset mode repeats one, filters, cursor/offset/filter mismatches → 400, a
foreign workspace's cursor only returns the caller's tasks).

Unit and transport tests (no Docker) cover the domain (including event construction
and the no-event cases), `task.Service` with a fake store, the HTTP layer with an
in-memory store (including cursor validation and metrics: route-pattern labels,
conflict/replay counters, `/metrics` not served on the API port), the metrics package
(`/metrics` served from the injected registry only, pool collector with fake
statistics) and configuration. Readiness with an unreachable database and while
draining is tested without Docker. Coverage has not been measured.

### End-to-end tests

`make e2e` (`scripts/e2e.sh`, needs Docker with Compose v2, Go, `curl`) tests the real
deployed artifact as a black box: it builds the image from the `Dockerfile`, starts
`db` and `api` in a **separate Compose project `actionflow-e2e`** (its own volume and
host ports: API `18080`, metrics `19090`, PostgreSQL `15433`, all on 127.0.0.1; the
migrations are applied by the `migrate` service first), waits for `/health/ready`,
runs `go test -race -tags=e2e ./tests/e2e/...` over the network, runs
`scripts/demo.sh` against it as a smoke check, prints the `api`/`migrate` logs on
failure and always removes its own project with `docker compose -p actionflow-e2e
down -v`. It never touches the default `actionflow` project, and it stops early if
one of its ports is taken (override with `E2E_API_PORT`, `E2E_METRICS_PORT`,
`E2E_DB_PORT`, `E2E_PROJECT`). Images already present locally are not pulled again.

The tests (`tests/e2e`, build tag `e2e`, no imports of `internal/...`) read
`E2E_BASE_URL` (required; they fail without it), `E2E_METRICS_URL`,
`E2E_DATABASE_URL` (read-only outbox/schema checks and cleanup of the tests' own
workspaces) and `E2E_COMPOSE_PROJECT` (restart test); tests needing an unset variable
are skipped with a message. They cover startup (migrate exited 0 before `api`
started, all migrations applied), health, `X-Request-ID` and `Cache-Control`; the AI
action-item lifecycle (keyed create, semantically equal replay, key conflict, ETag
updates, stale/invalid-transition rejections, terminal edits, delete, replay after
delete) and the outbox events it leaves; a manual task flow (null clearing, omitted
fields kept, `due_at` normalised); the problem+json error contract (401, 400, 404,
405 + `Allow`, 412, 413, 415, 422 pointers, 428); tenant isolation including a
foreign cursor; offset and cursor pagination; concurrent PATCHes with one ETag and
concurrent same-key creates; metric deltas on the separate metrics port; and a
SIGTERM stop/start of the `api` container (readiness 503 while draining, clean exit
0 with the `draining` → `shutting down` → `stopped` log sequence, task unchanged
afterwards).

## Layout

```
cmd/api/              composition root: `actionflow serve|migrate`
internal/task/        domain model, lifecycle, validation, use cases, Store port (no HTTP/SQL)
internal/httpapi/     handlers, DTOs, strict decoding, problem+json, identity, middleware
internal/postgres/    pgx Store implementation (tasks + outbox in one transaction), migration runner
internal/metrics/     Prometheus registry, HTTP/outcome instruments, DB pool collector, /metrics handler
internal/config/      environment configuration
migrations/           versioned SQL (embedded)
tests/integration/    real-PostgreSQL API tests
tests/e2e/            black-box tests against the Compose stack (`make e2e`)
api/openapi.yaml      OpenAPI 3.1 contract
scripts/demo.sh       demo walkthrough
scripts/e2e.sh        e2e runner (isolated Compose project, always torn down)
```

## Limitations

- Insecure development identity; no RBAC, no service-principal distinction, and
  `source=ai` is not restricted to trusted integrations.
- `meeting_id` / `assignee_id` are only syntax-checked; existence and membership are
  owned by the PHP monolith and not verified.
- Hard deletes; offset mode still drifts under concurrent writes (use cursor mode);
  idempotency records kept forever (they also keep task content after deletion — see
  the architecture note on retention/erasure). An index on
  `idempotency_keys.created_at` exists for a future TTL job, but the retention period
  and erasure of snapshots are a decision for the data-protection owner.
- Outbox events are recorded but **never published**: no relay, broker or consumer
  exists, and outbox rows are retained indefinitely (retention is for the
  data-protection owner). `occurred_at` comes from the app clock, so it is not a
  global commit order across replicas.
- No distributed tracing. `/metrics` is unauthenticated (private network only).
- CI (GitHub Actions) runs format check, vet, unit/transport tests, build, integration
  tests against a PostgreSQL service container and a Docker build; it passes on `main`
  and PR #1. A separate `e2e` job runs `make e2e` on `ubuntu-latest`; it has only been
  run locally so far, not on GitHub. The actions are pinned by version tag, not commit SHA.
