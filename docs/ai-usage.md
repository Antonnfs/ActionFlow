# AI Development Log

Tool: Claude Code (model: Claude Opus 5.5), running locally in VS Code.
No external AI provider is called by the service itself.

## 1. Planning (2026-12-16)

**Prompt (developer):** read SPEC.md as the source of truth; act as a senior backend
engineer; review ambiguities, contradictions, risks; evaluate the architecture; identify
concurrency/consistency/security issues; propose stack, structure and a phased plan with
acceptance criteria; separate required from optional; no code before approval.

**AI output:** review and plan. Key points raised:
- Optimistic concurrency is P1, but the P0 contract already requires If-Match → build it
  into the CRUD slice.
- 400 vs 422 split, If-Match rejection (400), list bound rejection (400), error precedence.
- Timestamp precision mismatch (Go ns vs PostgreSQL µs rounding) → normalise to µs.
- NUL bytes in text would cause PostgreSQL errors (500) → reject as 422.
- Replay-after-delete keeps task content in idempotency snapshots → privacy/erasure risk.
- Simplifications: merge domain + application into `internal/task`; generate IDs and
  timestamps in Go so the idempotency reservation is inserted complete (NOT NULL
  snapshot); conditional UPDATE without explicit transactions; Compose-backed test DB
  instead of Testcontainers; goose as an embedded library.
- Flagged that the folder sat inside an unrelated, dirty parent Git repo.

**Developer decisions:** name the project ActionFlow; init a local Git repo and commit
locally only; accept the status-code mapping, app-generated timestamps, goose +
Compose tests, GitHub Actions, and indefinite key retention for the prototype.

## 2. Implementation

**Prompt (developer):** "go forward" with the decisions above.

Slices (each committed locally after fmt/vet/build/tests):
1. Bootstrap, schema, domain, store, HTTP CRUD, idempotency, ETags.
2. Domain, transport, config and PostgreSQL integration tests.
3. OpenAPI, CI, demo script, README, architecture note, this log.

**Corrections and issues during the session**
- Context7 documentation quota was exhausted; goose's Provider API was verified by
  reading the module source in the local Go module cache instead.
- Image tags were checked to exist before pinning (`golang:1.26.5-alpine`,
  `postgres:18.7-alpine`, distroless). `postgres:19-alpine` resolved but no `19.x`
  minor tags did, so 18.7 was chosen.
- Docker Hub's anonymous pull rate limit was hit (partly by the tag checks). The same
  official images were pulled from the AWS ECR Public mirror and tagged locally; the
  repository still references Docker Hub. The `# syntax=` Dockerfile line was removed
  because it pulled an extra frontend image and is not needed.
- A local PostgreSQL already used port 5432 → Compose publishes the DB on 5433.
- Writing `.env.example` was denied by the local permission settings; it was not
  worked around. Variables are documented in README and compose.yaml has defaults.
  (Added later; see section 3.)
- A shell heredoc was blocked by a safety check; files were written with the editor
  tool instead.
- JSON output escaped `>` as `\u003e`; disabled HTML escaping.
- Refactored the auth wrapper to a method to drop an ad-hoc logger interface.

**Verification actually performed (local, macOS arm64, Go 1.26.5, Docker 27.4)**
- `gofmt -l`, `go vet ./...`, `go vet -tags=integration ./tests/...`: clean.
- `go test -race ./...`: pass (domain, transport, config).
- `make test-integration` against PostgreSQL 18.7 in Compose: 8 tests pass.
- Integration suite without `TEST_DATABASE_URL`: fails with an explicit message.
- Mutation check: removing the `version = $3` predicate made the concurrent-update test
  fail (2 winners instead of 1); the change was reverted.
- `make up`, `scripts/demo.sh` end to end; GET after `docker compose restart api`
  returned the task; SIGTERM logged graceful shutdown; `serve` without `DEV_AUTH=true`
  refused to start.
- Not verified: the GitHub Actions workflow (no remote/CI run); test coverage (not measured).
  (CI ran later; see section 4.)

## 3. Review-fix pass (2026-12-16)

**Task (developer):** resolve a list of AI code-review findings (bugs reproduced
against PostgreSQL, design, tests, cleanups); leave product/data-protection
decisions open; no commits.

**Changed**
- Bugs: `Idempotency-Key` limited to visible ASCII (a non-UTF-8 key used to reach
  PostgreSQL and return 500; now 400). Duplicate JSON fields rejected with 400,
  compared case-folded like `encoding/json`; `optionalString` also resets per call.
  Nil UUID rejected for workspace, path IDs, filters (400) and body fields (422).
- Design: exported `ErrMissingIdentity`/`ErrInvalidIdentity`; replays send
  `Idempotent-Replayed: true` and log `idempotent_replay=true`; migration 00002 adds
  an assignee list index and an `idempotency_keys(created_at)` index; unknown-field
  detection falls back to a generic 400 message; list bounds moved to `task`
  constants and validated by the service; on SIGTERM readiness returns 503 for a 5s
  drain before `Shutdown` (Compose `stop_grace_period: 25s`).
- Tests: worker goroutines no longer call `t.Fatal`; constraint tests assert SQLSTATE
  23514; new integration tests for DELETE-vs-PATCH races and same-key/different-payload
  races; `task.Service` unit tests with a fake store; transport tests for each fix.
- Cleanups: no double normalisation/validation in the service; `statusRecorder.Unwrap`;
  `Cache-Control: no-store`; Makefile `test-integration-run` used by CI.

**Verified (local):** `gofmt -l` clean; `go vet` (both tag sets) clean;
`go test -race ./...` pass; `go build` ok; integration suite (10 tests) pass against
PostgreSQL 18.7 on port 5433 (run directly, Compose stack untouched). Mutation check:
disabling the key-charset check made the integration test fail with 500. A locally
built binary returned ready 503 / live 200 after SIGTERM and then exited.

**`.env.example`:** writing it was again blocked by the local permission settings.
At the developer's request the AI wrote the same content as `env.example`; the
developer renamed it to `.env.example` and committed it.

**Deferred / not done:** CI actions still use version tags, not SHAs (no SHA was
verified). Left for human decision: snapshot-based replay instead of the stored
original response (SPEC §7 deviation) and its missing schema version; idempotency
retention/erasure (GDPR); UUIDv4 vs v7; control characters in titles; trusting client
`X-Request-ID`; `DEV_AUTH` defaulting to true in Compose; API healthcheck on a
distroless image; an `updated_at >= created_at` CHECK; readiness under pool exhaustion.

## 4. Publication and CI (2026-12-17)

- At the developer's request, commit author/committer in this repository was rewritten
  to the developer's chosen identity (repo-local git config); file contents unchanged.
- Pushed to a private GitHub repository; PR #1 opened from `fix/review-findings`.
- First GitHub Actions runs (push to `main`, and PR #1) passed every step: format
  check, vet, unit/transport tests, build, integration tests against a PostgreSQL 18.7
  service container, Docker build.

## 5. P2: outbox, cursor pagination, metrics (2026-12-17)

**Task (developer):** implement SPEC §3 P2 on branch `feat/p2`, in order outbox →
cursor pagination → observability → docs, each self-contained; working tree only (no
commits, no Docker Compose commands); secure defaults; truthful reporting.

**Developer decisions (given up front, not changed by the AI)**
- Transactional outbox with *thin* events (no task content; PATCH events list the
  submitted field names), no broker/publisher/relay and no delivery claim.
- Cursor pagination *alongside* offset; `next_cursor` returned in both modes; cursor
  encoding is a transport concern; filters fingerprinted into the cursor.
- Prometheus via `github.com/prometheus/client_golang` v1.25.0 with an injected
  registry (no global), served on a separate port (`METRICS_ADDR`), bounded labels.

**Implemented**
- Outbox: migration `00003_outbox_events.sql` (CHECKs, no FK to tasks, partial index
  on unpublished rows); `task.Event` with constructors and payload; the `Store` port's
  mutating methods take the event and persist it in the same transaction (plain
  `Create` now uses a transaction; conditional update/delete roll back when no row
  matched, keeping the 404/412 distinction).
- Cursor: `task.Position`, `ListFilter.After`, `Page.Next`; domain rule "no offset
  with a position"; keyset predicate in SQL; opaque base64url cursor with version and
  filter fingerprint (max 512 bytes) in `internal/httpapi`; OpenAPI 1.1.0.
- Metrics: `internal/metrics` (registry with Go/process collectors, HTTP counter and
  histogram by method/route pattern/status, replay and conflict counters, a pool
  collector fed by `pgxpool.Stat()` through a plain struct, `/metrics`-only handler);
  `METRICS_ADDR` config; second server with the same timeouts and graceful shutdown;
  `route` added to the request log; Compose publishes 9090 on 127.0.0.1.
- Design choices the AI made beyond the decisions: unknown HTTP methods are folded
  into `method="other"` (otherwise clients could create unbounded series); the
  catch-all 404 route is labelled `unmatched`; `METRICS_ADDR` equal to `HTTP_ADDR`
  fails startup; conflict series are pre-initialised at 0; the outbox `payload` must
  be a JSON object (CHECK); the cursor is not signed (it holds no secret and every
  query stays workspace-scoped).

**Verified (local, macOS arm64, Go 1.26.5, PostgreSQL 18.7 on port 5433)**
- `gofmt -l .` empty; `go vet ./...` and `go vet -tags=integration ./tests/...` clean;
  `go build ./...` ok; `go test -race -count=1 ./...` pass (config 2, httpapi 24,
  metrics 3, task 12 top-level tests); integration suite with `-race`: 16 top-level
  tests pass.
- Mutation checks (reverted afterwards): inserting the update event outside the
  transaction made the concurrent-PATCH test see 12 `TaskUpdated` events instead of 1;
  disabling the keyset predicate failed all four cursor integration tests (one of them
  also exposed a cross-workspace leak caused by the `OR`).
- `EXPLAIN` on `actionflow_test` with 200k synthetic rows inside a rolled-back
  transaction: the keyset row comparison is an index condition on
  `tasks_workspace_created_idx`, the status and assignee indexes (index-only scans),
  and the meeting index (bitmap scan + small sort at that selectivity); also with a
  generic plan using bind parameters. Priority has no dedicated index (filter on the
  workspace index), as before.
- A locally built binary against the test database (non-default ports): create 201,
  `/metrics` on the API port 404, `/v1/tasks` on the metrics port 404, pool/HTTP/Go/
  process series present, SIGTERM drained and stopped both servers. Its rows were
  deleted afterwards.

**Corrections and issues**
- A helper written for the cursor fingerprint took an interface, which would have
  panicked on a nil `*uuid.UUID`; it was changed to a concrete pointer before running.
- Context7 was not used; client_golang and pgxpool APIs were checked in the Go module
  cache source.
- PyYAML is not installed; OpenAPI and compose.yaml were parsed with Ruby's YAML
  library instead. `docker compose config`, `make up`, the demo script and a Docker
  image build were not run (Compose commands were out of scope for this task).
- `.env.example` could not be edited (permission settings); `METRICS_PORT=9090`
  still needs to be added there.

**Deferred / not done:** outbox relay/publisher and consumers; retention of outbox
rows (data-protection decision); tracing; authentication for `/metrics`; CI has not
run on this branch.

## Human review

- Plan decisions were approved by the developer (section 1).
- The developer requested an AI code review of the whole repository, received the
  findings, decided which to fix and which to leave as open decisions, had a separate
  AI agent apply the fixes, requested a second AI review of that pass, and approved
  committing and publishing the result as PR #1.
- On 2026-12-17 the developer reviewed PR #1 and approved it for merge into `main`.
  GitHub does not allow an author to approve their own PR, so the approval is recorded
  as a PR comment rather than a formal GitHub review. No reviewer other than the
  developer was involved.
- The P2 work (section 5) had not been reviewed by the developer when this entry was
  written.
