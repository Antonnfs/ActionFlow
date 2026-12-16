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

## Human review

Plan decisions were approved by the developer (section 1). No human code review has
been recorded yet.
