# ActionFlow — Architecture Note

**Implemented.** One stateless Go service owns the `tasks`, `idempotency_keys` and
`outbox_events` tables. Layers: `internal/task` (entity, lifecycle, events, use cases,
a consumer-owned `Store` port; no HTTP/SQL), `internal/httpapi` (transport,
problem+json), `internal/postgres` (pgx, explicit SQL), `internal/metrics`
(Prometheus), `internal/retention` (purge job), wired in `cmd/api`. PostgreSQL enforces structural invariants.

**Consistency.** PATCH/DELETE are conditional writes
(`WHERE id AND workspace_id AND version = $expected`), so exactly one concurrent
writer wins and the rest get 412. Keyed creates insert a *complete* reservation (request hash +
task snapshot) with `ON CONFLICT DO NOTHING`, then the task, in one transaction;
same-key requests block on the primary key and then replay or return 409. A rollback
removes the reservation. Both guarantees are verified against real PostgreSQL.
Cursor pagination uses a keyset predicate `(created_at, id) < (…)`.

**Integration with the PHP monolith (future).** PHP keeps users, meetings, workspaces
and authentication; this service owns tasks and never writes PHP tables. Start with
REST: PHP or a gateway calls the API with service credentials, bounded retries and `Idempotency-Key`s, referencing stable external IDs. React
reaches the service through a gateway/BFF that authenticates the user and propagates
a *verified* identity; the service then authorises workspace membership and task
permissions and distinguishes service principals (allowed to create `source=ai`) from
users. The `X-Workspace-ID` header is a spoofable stand-in. React can generate types
from OpenAPI, follow `next_cursor`, send `If-Match`, refetch on 412 and render field
errors.

**Scaling and observability.** Stateless replicas behind a load balancer; constraints
and conditional updates hold across replicas. Prometheus metrics on a separate port
cover latency per route, DB pool saturation, conflicts by reason and idempotency
replays. Tune indexes and pool size first; add replicas, caching or partitioning only
when measured, never serving read-after-write or authorisation-sensitive reads from
lagging replicas. No tracing yet.

**Async.** *Implemented:* a transactional outbox — each create/PATCH/DELETE writes one
thin event (IDs, type, version, timestamp, changed field names; no task content) in
the mutation's transaction; none on replay or failure. *Future:* an at-least-once
relay/publisher and idempotent consumers (dedupe by `event_id`, order by `version`).

**Trade-offs.**
- *Identity:* development-only header; no RBAC.
- *Validation:* format errors (HTTP) and domain rules are reported in two 422 passes.
- *Pagination:* offset mode drifts under concurrent writes; cursor mode does not. The
  cursor is unsigned; workspace scoping protects data.
- *Deletion:* hard delete; only a thin `TaskDeleted` event remains.
- *Retention:* a batched, lock-guarded job deletes idempotency records after 30 days
  and outbox events after 90; the data-protection owner should confirm the periods.
- *References:* meeting/assignee IDs are syntax-checked only.
- *Timestamps:* app clock; replica skew can affect ordering.
- *No real monolith integration* was built or tested.

**AI usage.** Built with Claude Code (Claude Opus 5.5) from SPEC.md: it proposed the
plan (approved by the developer), wrote code, tests and docs, ran fmt/vet/tests/build,
the demo and mutation checks, and fixed AI review findings. The developer directed
the review pass and approved PR #1 (CI passed). P2 followed the developer's design
decisions and was approved in PR #2; the developer set the retention periods and
reviewed them in PR #3. See
[ai-usage.md](ai-usage.md).
