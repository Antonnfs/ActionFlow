# ActionFlow — Meeting Action Items Service

A small, independently deployable REST backend for action items that come out of
meetings. It is a take-home prototype: Go, PostgreSQL, `net/http`, `pgx/v5`, `slog`.
No transcription, LLM calls or frontend are included.

- Contract: [api/openapi.yaml](api/openapi.yaml)
- Architecture note: [docs/architecture.md](docs/architecture.md)
- AI development log: [docs/ai-usage.md](docs/ai-usage.md)
- Specification: [SPEC.md](SPEC.md)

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

The API listens on `http://localhost:8080`, PostgreSQL on host port `5433`
(chosen to avoid clashing with a locally installed PostgreSQL).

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

Compose also reads `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`, `DB_PORT` and
`API_PORT` from the shell or a local `.env` file. The defaults are local-only
development values, not secrets. To override them, start from the template:
`cp .env.example .env` (`.env` is git-ignored).

Fixed operational bounds: HTTP read-header 5s / read 10s / write 15s / idle 60s,
16 KiB headers, 64 KiB bodies, 5s per database call, 2s readiness ping. On
SIGINT/SIGTERM `/health/ready` returns 503 for a 5s drain (so load balancers stop
routing; liveness stays 200), then the server shuts down gracefully within 15s; a
second signal exits immediately. Compose sets `stop_grace_period: 25s` to cover both.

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
curl "localhost:8080/v1/tasks?meeting_id=$MEETING&status=pending&limit=20&offset=0" -H "X-Workspace-ID: $WS"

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
- **Pagination:** offset-based, `created_at DESC, id DESC`. Concurrent inserts or
  deletes between page requests can shift items (skips/duplicates); cursor pagination
  is the future fix. Unknown or repeated query parameters → 400; `limit` 1–100,
  `offset` 0–10000. The bounds are domain constants (`task.DefaultListLimit`,
  `MaxListLimit`, `MaxListOffset`) enforced by the service as well as the HTTP layer.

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
make check              # fmt-check, vet, test, build, test-integration (what CI runs)
```

Integration tests (`-tags=integration`) fail — not skip — when `TEST_DATABASE_URL`
is missing. Each test uses a random workspace and deletes its rows afterwards. They
cover CRUD and persistence across a service restart, tenant isolation, filters /
ordering / pagination boundaries, concurrent PATCHes with one ETag (exactly one
success), concurrent DELETE vs PATCH with one ETag (exactly one success, the other
404/412), idempotent replay/conflict/cross-workspace independence, concurrent
same-key creates with the same payload (exactly one row) and with different payloads
(one 201, the rest 409), rollback leaving no reservation, replay after update/delete,
and DB CHECK constraints (asserting SQLSTATE 23514). `task.Service` has unit tests
with a fake store (Update error precedence, create replay/conflict, list bounds).
Readiness with an unreachable database and while draining is tested without Docker.
Coverage has not been measured.

## Layout

```
cmd/api/              composition root: `actionflow serve|migrate`
internal/task/        domain model, lifecycle, validation, use cases, Store port (no HTTP/SQL)
internal/httpapi/     handlers, DTOs, strict decoding, problem+json, identity, middleware
internal/postgres/    pgx Store implementation, migration runner
internal/config/      environment configuration
migrations/           versioned SQL (embedded)
tests/integration/    real-PostgreSQL API tests
api/openapi.yaml      OpenAPI 3.1 contract
scripts/demo.sh       demo walkthrough
```

## Limitations

- Insecure development identity; no RBAC, no service-principal distinction, and
  `source=ai` is not restricted to trusted integrations.
- `meeting_id` / `assignee_id` are only syntax-checked; existence and membership are
  owned by the PHP monolith and not verified.
- Hard deletes; offset pagination; idempotency records kept forever (they also keep
  task content after deletion — see the architecture note on retention/erasure). An
  index on `idempotency_keys.created_at` exists for a future TTL job, but the retention
  period and erasure of snapshots are a decision for the data-protection owner.
- No outbox/events, metrics or tracing (P2, not implemented).
- CI (GitHub Actions) runs format check, vet, unit/transport tests, build, integration
  tests against a PostgreSQL service container and a Docker build; it passes on `main`
  and PR #1. The actions are pinned by version tag, not commit SHA.
