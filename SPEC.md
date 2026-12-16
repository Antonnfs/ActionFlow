# Meeting Action Items Service — Technical Specification

## 1. Assignment and objective
Build a small, independently deployable REST backend for managing action items arising from meetings. The existing product is an AI meeting notetaker with a PHP monolith and React frontend; action items are a planned capability. This is a standalone take-home prototype, not a claim about the existing internal architecture. Do not implement transcription, LLM calls or a frontend.

Timebox: 3–4 hours. Deliver working persistence, validation, tests, a short README and an architecture note of at most one page, including actual AI usage. Prefer a complete, understandable solution over additional infrastructure.

## 2. Instructions for Claude Code
- Inspect the repository before editing. Preserve existing conventions where appropriate. If empty, initialize the project.
- First propose a concise implementation plan, assumptions and acceptance criteria; then implement in small vertical slices. Flag material ambiguities rather than silently changing the contract.
- Use Go, PostgreSQL, pgx/v5, standard net/http (Go 1.22+ routing) and slog. Choose a supported Go version available locally and pin it in go.mod and Dockerfile. Use versioned SQL migrations and a small migration runner or Goose. Prefer explicit SQL and minimal dependencies. Use the standard testing package; Testcontainers is optional if a Compose-backed test database is simpler.
- Keep domain rules independent of HTTP and PostgreSQL. Use explicit dependency injection at the composition root; no generic repositories, DI framework, CQRS or event sourcing.
- Run formatting, vet, tests and build after each relevant slice. Never fabricate test results, coverage, AI usage or production readiness. Report commands, outcomes and blockers. Do not claim a test passed if Docker or dependencies are unavailable.
- Do not add secrets, contact external AI providers, push commits or deploy without permission. Do not overwrite unrelated files.
- Keep a concise AI development log recording actual prompts/tasks, decisions, corrections and verification. Human review must be recorded only after it happens.

## 3. Scope and priorities
P0 (required): persistent CRUD, validation, task lifecycle, workspace-scoped queries, documented local identity adapter, migrations, tests, README, architecture note, reproducible local startup.
P1 (high-value): atomic create idempotency, optimistic concurrency via ETag/If-Match, concurrency integration tests, OpenAPI contract, health endpoints and CI. Implement idempotency and optimistic concurrency before cosmetic extras; if time is short, disclose any missing P1 explicitly.
P2 (optional): transactional outbox with atomic event persistence, cursor pagination, additional observability. Do not implement a broker or publisher merely for demonstration. Finish P0/P1 and verify before starting P2.

## 4. Domain model
Task fields (JSON snake_case):
- id: server-generated UUID.
- workspace_id: UUID derived exclusively from authenticated context; immutable.
- meeting_id: optional UUID reference owned by PHP; immutable after creation.
- title: required, trimmed, 1–200 Unicode characters.
- description: optional string, max 5000 Unicode characters.
- assignee_id: optional UUID reference owned by PHP.
- status: pending | in_progress | completed | cancelled; initially pending.
- priority: low | normal | high; default normal.
- source: manual | ai; default manual; immutable. AI source requires meeting_id and is reserved for trusted integration identities in production.
- due_at: optional RFC3339 timestamp; allow past deadlines (overdue tasks are valid).
- version: positive integer, initially 1.
- created_at, updated_at: server-generated UTC timestamps.

Lifecycle: pending -> in_progress, completed, cancelled; in_progress -> completed, cancelled. Completed and cancelled are terminal for status transitions; metadata edits remain allowed. Repeating the same status is allowed. Reject invalid transitions with 409. A successful PATCH increments version even if the submitted value is unchanged; document this choice. Hard delete is acceptable for the prototype. No cross-database foreign keys; PHP owns meeting/user/workspace existence and membership. Production must validate references and authorization via a trusted integration; prototype validates UUID syntax only.

## 5. API contract
Base path /v1/tasks. JSON requests/responses. All task endpoints require workspace identity.

| Method | Path | Success | Behavior |
|---|---|---|---|
| POST | /v1/tasks | 201 | Create; Location and ETag; optional Idempotency-Key |
| GET | /v1/tasks | 200 | Filtered paginated list |
| GET | /v1/tasks/{id} | 200 | Task and ETag |
| PATCH | /v1/tasks/{id} | 200 | Partial update; If-Match required |
| DELETE | /v1/tasks/{id} | 204 | Delete; If-Match required |
| GET | /health/live | 200 | Process alive |
| GET | /health/ready | 200/503 | Bounded DB ping |

POST accepts title, description, meeting_id, assignee_id, priority, source, due_at. PATCH accepts title, description, assignee_id, priority, status, due_at only. Distinguish omitted fields from explicit null; null clears nullable fields and is invalid for required fields. Reject empty PATCH, unknown fields, malformed JSON, trailing JSON, oversized bodies (64 KiB), invalid UUIDs/enums/timestamps. Require application/json for body requests (415 otherwise). Do not accept client-controlled id, workspace_id, version or timestamps.

List filters: status, priority, meeting_id, assignee_id. limit defaults to 20, max 100; offset defaults to 0, nonnegative and capped at 10000. Sort created_at DESC, id DESC. Fetch limit+1 to derive has_more. Response: {"items":[],"limit":20,"offset":0,"has_more":false}. Empty results are 200. Document offset pagination drift under concurrent writes; cursor pagination is a future improvement.

Errors: RFC 9457-style application/problem+json with type, title, status, detail, instance and optional field errors. 400 malformed request/invalid query or header; 401 missing identity; 404 missing or cross-workspace resource; 409 invalid transition or conflicting idempotency key; 412 stale If-Match; 413 oversized body; 415 unsupported media; 422 semantic field validation; 428 missing If-Match; 500 sanitized unexpected error. Do not leak SQL or internal details.

## 6. Identity and tenant isolation
For local demo only, accept X-Workspace-ID (UUID) when explicit DEV_AUTH=true. Fail startup if no identity adapter is configured. Clearly mark this mechanism as insecure and not production authentication. Do not trust this header from public clients in production. Every task read, list, update, delete and idempotency lookup must scope by workspace. Return 404 for cross-tenant access. No real user-level RBAC is implemented; production integration must enforce workspace membership and task permissions and distinguish service principals from users. Never claim full tenant security based on a spoofable header.

## 7. Persistence and concurrency
Use PostgreSQL with a tasks table, UUID primary key, NOT NULL and CHECK constraints for required fields, enum values and positive version; timestamptz for dates. Index (workspace_id, created_at DESC, id DESC) and (workspace_id, status, created_at DESC, id DESC). Add other indexes only when justified. Use parameterized SQL and context-aware pgxpool calls. Keep all data ownership within this service.

### Optimistic concurrency
Return a strong ETag such as "1" for individual task representations. PATCH and DELETE require one quoted positive integer If-Match; reject unsupported wildcard/multiple/weak tags explicitly. Load the workspace-scoped task, check expected version, validate domain transition, then atomically update with WHERE id = $id AND workspace_id = $workspace AND version = $expected; increment version and RETURNING. Delete uses the same predicate. If no row is affected, distinguish missing resource from stale version using a scoped lookup. Concurrent updates must not overwrite one another. Return 412 for stale versions and 404 for absent resources. No process-local mutex as a substitute for database guarantees.

### Create idempotency
Optional Idempotency-Key: opaque nonempty value, max 128 bytes. Scope by workspace and operation (create_task). Normalize validated input including defaults and UTC timestamps, then compute SHA-256 over a deterministic typed representation. Store key, request hash, original response snapshot, status and relevant headers in a separate idempotency table with a unique composite key. Do not rely on a foreign key that cascades on task deletion.

Within one DB transaction, attempt INSERT reservation ON CONFLICT DO NOTHING. The winner creates the task and stores the original response before commit. A competing request waits for the unique constraint resolution; if it loses, read the committed reservation in a subsequent statement under READ COMMITTED, compare hash, and replay the original 201 response and headers or return 409 for different input. Rollback releases reservation on failure. No committed incomplete reservations. Without key, create normally. Replay is the original snapshot even after later updates/deletion; document this behavior. Prototype retains keys indefinitely; production needs a bounded retention policy and documented retry window. Do not promise exactly-once delivery.

## 8. Architecture and repository layout
Suggested structure (collapse trivial packages where useful):
```
cmd/api/main.go
internal/task/domain/        # entity, lifecycle, domain errors
internal/task/application/   # use cases and consumer-owned ports
internal/task/adapters/http/ # DTOs, handlers, error mapping
internal/task/adapters/postgres/ # SQL, transactions
internal/platform/          # config, server, database, identity
migrations/
api/openapi.yaml
tests/integration/
docs/architecture.md
docs/ai-usage.md
Dockerfile
compose.yaml
Makefile
README.md
```
Dependency direction: HTTP adapter -> application -> domain; PostgreSQL adapter implements application ports; composition root wires them. Prefer narrow, task-specific persistence operations that express atomicity (e.g. CreateIdempotent, UpdateIfVersion). Avoid exposing pgx transactions to domain/application solely to demonstrate a pattern. Domain invariants live in domain; HTTP handles transport validation; DB enforces structural invariants. Use one deployable service, not multiple microservices.

## 9. Operational baseline
Environment configuration: HTTP_ADDR, DATABASE_URL, DEV_AUTH. Provide safe local defaults via Compose and .env.example, not production secrets. Configure bounded HTTP read-header/read/write/idle timeouts, request body limits, DB pool and query deadlines. Handle SIGTERM/SIGINT with graceful shutdown. Structured request logs with request ID, status and duration; avoid logging task content, credentials or full request bodies. Health readiness checks database connectivity. Migrations must run before readiness/startup through a documented single migration step. Provide make up/down/test/test-integration (or equivalent documented commands). CI should format-check, vet, test, build and run DB integration tests if supported. Pin dependencies; no Kubernetes or Redis.

## 10. Verification and acceptance criteria
Use table-driven domain tests, httptest transport tests and real PostgreSQL integration tests. Mocks alone cannot establish database concurrency guarantees. Tests should be isolated, deterministic and clean up resources. Integration tests must fail clearly when explicitly requested without a DB; unit tests should not require Docker. Run go test -race where supported (not a replacement for DB concurrency tests).

Required scenarios:
- Create valid task; persist across service restart; retrieve, list, patch, delete.
- Reject invalid title, UUID, enum, timestamp, unknown fields, malformed/trailing JSON, null required fields and empty PATCH.
- Verify optional field clearing and omitted field preservation.
- Test all allowed and forbidden status transitions.
- Filter list, stable ordering, pagination boundaries and empty result.
- Cross-workspace get/list/update/delete cannot expose or mutate data; missing identity rejected.
- Missing If-Match -> 428; stale -> 412; successful update increments version; two concurrent updates with same version yield exactly one success.
- Same key and same payload -> same original response; different payload -> 409; same key in different workspace independent; concurrent same-key requests create exactly one row; rollback leaves no orphan reservation; replay after update/delete returns original snapshot.
- Readiness responds correctly when DB is unavailable if practical.

Acceptance: fresh clone can be started using README instructions; migrations apply; curl examples match API; tests and build pass in the actual environment or blockers are clearly reported; OpenAPI matches implemented endpoints; no unfinished placeholders in required paths. Report actual coverage only if measured.

## 11. Integration and scaling — architecture note requirements
Keep docs/architecture.md to roughly 400–500 words (one page), including AI usage summary. Explain actual implementation vs future work:
- PHP owns users, meetings, workspaces and existing authentication; task service owns tasks. Start with REST integration, service authentication, bounded retries with idempotency keys and stable external identifiers. Avoid shared table writes. Use a gateway/BFF or reverse proxy for React routing and trusted identity propagation; production service validates authorization. No assumptions about actual PHP framework or auth protocol.
- React consumes OpenAPI-generated types/client if desired; uses list filters, pagination, ETags/If-Match, refetch on 412, field-level errors. No frontend implementation required.
- Stateless API replicas behind a load balancer; PostgreSQL constraints and conditional updates work across replicas. Monitor latency, DB pool saturation, query plans, conflicts and idempotency replay rate. Tune indexes/pool first; replicas, cache and partitioning only when measured needs justify them. Avoid stale replicas for read-after-write or authorization-sensitive operations.
- Future async integration: transactional outbox, at-least-once publication, idempotent consumers. If optional outbox implemented, persist TaskCreated/TaskUpdated/TaskDeleted in the same transaction, include event_id, aggregate_id, workspace_id, version, event_type and occurred_at; do not claim delivery without a publisher. No event for idempotent replay or failed mutation.
- Explain trade-offs: prototype identity, offset pagination, hard deletion, idempotency retention, external reference validation, no real monolith integration. Record actual AI assistance and verification, not invented human review.

## 12. README and demo
README: purpose, prerequisites, one-command startup, migrations, environment, example curl requests with demo identity, test commands, architecture note link, limitations. Provide a short repeatable demo (script or documented commands): create an AI action item; retry same request; conflict with changed payload; list by meeting; update with ETag; demonstrate stale update and invalid transition; show tenant isolation; run tests. Do not require React or a real AI provider.

## 13. Implementation plan / timebox
1. 0–25 min: inspect repo, plan, bootstrap, schema, Compose.
2. 25–85 min: domain, repository, HTTP CRUD, validation and tenant scope.
3. 85–140 min: atomic idempotency and optimistic concurrency.
4. 140–190 min: domain/HTTP/DB tests, fix failures.
5. 190–225 min: README, one-page note, OpenAPI, CI, health and demo verification.
6. Remaining time: review and simplify; optional outbox only if required work is verified.

These estimates are targets, not guarantees. At the end report implemented scope, deferred features, test/build commands and actual results, remaining risks and decisions requiring human review. Prioritize a reliable core over optional work.
