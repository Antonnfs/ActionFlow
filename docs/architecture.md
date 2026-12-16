# ActionFlow — Architecture Note

**Implemented.** One stateless Go service owns the `tasks` and `idempotency_keys`
tables. Layers: `internal/task` (entity, lifecycle, use cases, a consumer-owned
`Store` port; no HTTP/SQL imports), `internal/httpapi` (transport validation,
problem+json), `internal/postgres` (pgx, explicit SQL), wired in `cmd/api`.
PostgreSQL enforces structural invariants with NOT NULL/CHECK constraints.

**Consistency.** PATCH/DELETE are conditional writes
(`WHERE id AND workspace_id AND version = $expected`); under READ COMMITTED a
concurrent writer re-checks the predicate and matches nothing, so exactly one wins
and the rest get 412. Keyed creates insert a *complete* reservation (request hash +
task snapshot) with `ON CONFLICT DO NOTHING`, then the task, in one transaction;
same-key requests block on the primary key and then replay or return 409. A rollback
removes the reservation. Both guarantees are verified against real PostgreSQL.

**Integration with the PHP monolith (future).** PHP keeps users, meetings, workspaces
and authentication; this service owns tasks and never writes PHP tables (and vice
versa). Start with REST: PHP or a gateway calls the API with service credentials,
bounded retries and `Idempotency-Key`s, referencing stable external IDs. React
reaches the service through a gateway/BFF or reverse proxy that authenticates the
user and propagates a *verified* identity; the service then authorises workspace
membership and task permissions and distinguishes service principals (allowed to
create `source=ai`) from users. The `X-Workspace-ID` header is a spoofable stand-in.
React can generate types from the OpenAPI file, use list filters and pagination,
send `If-Match`, refetch on 412 and render field-level errors.

**Scaling.** Run stateless replicas behind a load balancer; constraints and
conditional updates hold across replicas. On SIGTERM readiness fails for 5s before
graceful shutdown. Watch p95 latency, pool saturation, query plans, 412/409 rates and
idempotency replay rate (replays are logged and marked `Idempotent-Replayed`). Tune indexes and pool size first;
add read replicas, caching or partitioning only when measurements justify it, and
never serve read-after-write or authorisation-sensitive reads from lagging replicas.

**Async (future).** A transactional outbox (TaskCreated/Updated/Deleted with
event_id, aggregate_id, workspace_id, version, event_type, occurred_at, written in
the mutation's transaction) plus an at-least-once publisher and idempotent
consumers. No event on replay or failed mutation. Not implemented.

**Trade-offs.**
- *Identity:* development-only header; no RBAC.
- *Pagination:* offset; drifts under concurrent writes; cursor pagination later.
- *Deletion:* hard delete, no audit trail.
- *Idempotency retention:* kept forever; snapshots retain task text after deletion,
  which conflicts with data minimisation and erasure. Production needs a TTL (a
  `created_at` index exists) and snapshot erasure — for the data-protection owner.
- *References:* meeting/assignee IDs are syntax-checked only.
- *Timestamps:* app clock (enables complete reservation rows); minor skew between
  replicas can affect `created_at` ordering.
- *No real monolith integration* was built or tested.

**AI usage.** Built with Claude Code (Claude Opus 5.5) from SPEC.md: it proposed the
plan and decisions (approved by the developer), wrote the code, tests and docs, ran
fmt/vet/tests/build, the demo and mutation checks, and fixed AI code-review findings. Details and corrections are
in [ai-usage.md](ai-usage.md). The developer directed the AI review and fix pass;
independent human code review (PR #1) is pending. CI passes on GitHub Actions.
