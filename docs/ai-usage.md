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
Compose tests, GitHub Actions, and indefinite key retention for the prototype
(later replaced by a 30-day retention job; see section 7).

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
  (CI ran later, see section 4; coverage was measured in section 7.)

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
retention/erasure (GDPR; retention decided in section 7, erasure still open); UUIDv4 vs v7; control characters in titles; trusting client
`X-Request-ID`; `DEV_AUTH` defaulting to true in Compose; API healthcheck on a
distroless image; an `updated_at >= created_at` CHECK; readiness under pool exhaustion.

## 4. Publication and CI (2026-12-17)

- At the developer's request, commit author/committer in this repository was rewritten
  to the developer's chosen identity (repo-local git config); file contents unchanged.
- Pushed to a private GitHub repository; PR #1 opened from `fix/review-findings`.
- First GitHub Actions runs (push to `main`, and PR #1) passed every step: format
  check, vet, unit/transport tests, build, integration tests against a PostgreSQL 18.7
  service container, Docker build. PR #1 was merged after the developer's review.
- PR #2 (`feat/p2`: sections 5 and 6) was opened later the same day. Both CI jobs
  passed, including the first GitHub run of the new `e2e` job; after the developer's
  review a docs commit recorded it and PR #2 was merged into `main`.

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
  still needed to be added there (the developer added it in a separate commit).

**Deferred / not done:** outbox relay/publisher and consumers; retention of outbox
rows (data-protection decision); tracing; authentication for `/metrics`; CI has not
run on this branch. (Retention was added in section 7; CI ran on PR #2, section 4.)

## 6. End-to-end tests (2026-12-17)

**Task (developer):** add and run a black-box E2E suite against the real deployed
artifact (Docker image, Compose `migrate` service, `serve` configured only by
environment, real ports and PostgreSQL) on branch `feat/p2`; working tree only (no
commits); never touch the running `actionflow` Compose project; synthetic data only;
report doc/behaviour mismatches instead of bending tests; no production-code changes.

**Implemented**
- `tests/e2e/` (build tag `e2e`, standard `testing` plus pgx and google/uuid, no
  `internal/...` imports): 10 top-level tests with 43 subtests (53 results).
  Configured by `E2E_BASE_URL` (required: the package exits with `FAIL` without it),
  `E2E_METRICS_URL`, `E2E_DATABASE_URL`, `E2E_COMPOSE_PROJECT` (tests needing an unset
  one skip with a message). Tests run sequentially, so metric deltas are asserted
  exactly; every test uses random workspaces whose rows are deleted afterwards.
- Scenarios: startup (migrate container exited 0 and finished before `api` started;
  applied goose versions equal the repository's migration files; tables present),
  health, `X-Request-ID` echo/generation, `Cache-Control: no-store`
  (`TestStartupAndHealth`); AI lifecycle with replay of a semantically equal payload
  (whitespace, padded title, explicit default priority, null assignee, another UTC
  offset), key conflict, ETag/If-Match updates, 412, invalid transitions, terminal
  edits, delete, replay after delete, and its six outbox events with field-name-only
  payloads (`TestAIActionItemLifecycle`, `/outbox`); manual flow (`TestManualTaskFlow`);
  29 problem+json cases plus 422 pointers (`TestErrorContract`); tenant isolation and
  a foreign cursor (`TestTenantIsolation`); offset and cursor walks
  (`TestPagination`); 12 parallel PATCHes / keyed creates
  (`TestConcurrentPatchesWithSameETag`, `TestConcurrentKeyedCreates`); metric deltas
  and port separation (`TestMetrics`); SIGTERM stop/start of the `api` container
  (`TestRestartPersistenceAndGracefulShutdown`).
- `scripts/e2e.sh` + `make e2e`: checks its ports are free, `docker compose -p
  actionflow-e2e up -d --build --pull missing --wait db api` on ports 18080 / 19090 /
  15433, bounded readiness wait, `go test -count=1 -race -v -tags=e2e`, the demo as a
  smoke check (asserts 201/409/412/404/204 lines), `api`/`migrate` logs on failure,
  and `down -v --remove-orphans` of that project only, from an `EXIT` trap.
  `make vet` also vets `-tags=e2e`. CI: new `e2e` job running `make e2e`; the
  existing `test` job is unchanged.

**Verified (local, macOS arm64, Docker Compose v2.31, Go 1.26.5)**
- First `make e2e`: 9 of 10 top-level tests passed; `TestErrorContract/422 field
  pointers` failed (see findings). The failure path worked as intended: logs were
  dumped and the project removed (28 s wall time, image build cached).
- After adjusting that test: `make e2e` passed, 53/53 results, 0 skipped or failed; `go test`
  8.2 s (the restart test 6.7 s, dominated by the 5 s drain), 20 s wall time including
  the cached image build, start-up, demo and teardown. The restart test observed
  readiness 503 with liveness 200 during the drain, `exited 0` without OOM, the
  `draining` → `shutting down` → `stopped` log sequence and an identical task body and
  ETag after `start`.
- Without `E2E_BASE_URL` the suite prints `FAIL: e2e tests require E2E_BASE_URL` and
  fails. `gofmt -l .` empty; `go vet ./...`, `-tags=integration` and `-tags=e2e`
  clean; `go test -race -count=1 ./...` pass. Afterwards `docker compose -p
  actionflow-e2e ps -a` was empty and the `actionflow` containers kept running.

**Findings**
- No bug found; no production code changed. Documented behaviour matched for every
  asserted case.
- Observation (not documented either way): 422 field errors come in two rounds.
  Value-format errors (UUID, enum, timestamp) are reported together, but the title
  rule is only checked once those pass, so a body with a blank title *and* a bad
  enum returns no `/title` pointer. The test initially assumed one combined list; it
  now checks the two rounds separately. Whether to merge them is the developer's
  decision. (The developer kept the behaviour; it is documented in section 7.)
- `docker compose start api` also re-runs the one-shot `migrate` service (its
  `depends_on` condition); the second run logged `migrations up to date`.

**Deferred / not done:** the CI `e2e` job has not run on GitHub yet (it later passed on
PR #2, section 4); the stack's built
images (`actionflow-e2e-api`, `actionflow-e2e-migrate`) are kept for layer reuse and
not removed by `down -v`; no mutation testing of the E2E suite itself; readiness with
the database stopped is not exercised at E2E level (covered by unit tests).

## 7. Retention, validation and cursor notes (2026-12-17)

**Task (developer):** document the two-pass 422 validation and the unsigned cursor as
deliberate trade-offs; implement retention with 1 month for idempotency records and
3 months for outbox events, on branch `feat/retention`.

**Developer decisions:** keep both behaviours as they are; retention periods of 30 days
(idempotency) and 90 days (outbox). The AI noted that the periods are a data-protection
decision; the developer set them for the prototype, and the docs ask for confirmation
by the data-protection owner before production.

**Implemented**
- `internal/retention`: policy, `Store` port, runner (one purge at start-up, then every
  `RETENTION_INTERVAL`; errors are logged and retried, never stop the loop).
- `internal/postgres/retention.go`: batched deletes (1,000 rows per transaction,
  `FOR UPDATE SKIP LOCKED`), each batch behind `pg_try_advisory_xact_lock` so
  concurrent replicas skip instead of duplicating work and no lock outlives a
  transaction. Migration `00004` indexes `outbox_events(occurred_at)`.
- Configuration `IDEMPOTENCY_RETENTION` (720h), `OUTBOX_RETENTION` (2160h),
  `RETENTION_INTERVAL` (1h, `0` disables); periods below 1h are rejected so `1m`
  (a minute, not a month) cannot wipe records. One-shot `actionflow retention`
  command for external schedulers. Metrics: deleted rows per table, runs by outcome,
  last success timestamp.
- Docs: README (configuration, behaviour notes, Retention section, metrics, tests,
  limitations), architecture trade-offs, Compose passthrough of the three variables,
  OpenAPI 1.1.1 (keys expire after 30 days by default; the two 422 passes on the
  validation response). The 30-day key retention deliberately departs from SPEC §7,
  which let the prototype keep keys indefinitely.
- Documentation review at the developer's request: stale statements fixed across
  README, architecture note, OpenAPI and this log (indefinite key retention, CI status
  of the `e2e` job, "coverage not measured", PR #2 missing from section 4); earlier
  sections keep their original text with a pointer to where it changed.

**Verification (by the AI, on the developer's machine)**
- `gofmt`, `go vet` for all three build tags and `go test -race ./...` clean; coverage
  of `internal/retention` and `internal/config` 100%, `internal/metrics` 96.2%.
- Integration suite (19 tests, 3 new) passed against a throwaway PostgreSQL 18.7
  container. Two deliberate mutations (ignoring the purge lock; swapping the two
  cutoffs) each made the new tests fail.
- `make e2e` passed: 11 tests, 44 subtests, 0 skipped or failed, including the
  start-up retention run seen in metrics and `TestRetentionCommand`, which runs the
  one-shot command from the built image.

**Not done:** immediate erasure of idempotency snapshots when a task is deleted (they
expire within 30 days); merging the two 422 passes; cursor signing. CI has not run on
this branch yet.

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
- On 2026-12-17 the developer reviewed PR #2 (the P2 work in section 5 and the
  end-to-end tests in section 6) and approved it for merge into `main` after CI,
  including the new `e2e` job, passed. As with PR #1, the approval is recorded as a PR
  comment, and no reviewer other than the developer was involved.
- The retention work (section 7) had not been reviewed by the developer when that
  entry was written. PR #3 was merged into `main` at the developer's request after CI
  (`test` and `e2e`) passed; the developer then reviewed the code and confirmed it on
  2026-12-17. As before, the confirmation is recorded as a PR comment, and no reviewer
  other than the developer was involved.
