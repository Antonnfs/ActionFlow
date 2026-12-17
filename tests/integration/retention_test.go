//go:build integration

package integration

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"actionflow/internal/postgres"
	"actionflow/internal/retention"
)

// Retention purges are global (not workspace-scoped), so these tests assert
// on their own workspace's rows rather than on total deleted counts, which
// may include expired rows left in the shared test database.

const (
	idemRetention   = 30 * 24 * time.Hour
	outboxRetention = 90 * 24 * time.Hour
)

func cutoffs(now time.Time) retention.Cutoffs {
	return retention.Cutoffs{IdempotencyKeys: now.Add(-idemRetention), OutboxEvents: now.Add(-outboxRetention)}
}

func exec(t *testing.T, a *app, sql string, args ...any) {
	t.Helper()
	if _, err := a.pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func TestRetentionPurgesOnlyExpiredRows(t *testing.T) {
	a := startApp(t)
	ws := newWorkspace(t)
	now := time.Now()

	// Four keyed creates: four idempotency rows and four TaskCreated events.
	for _, key := range []string{"expired-1", "expired-2", "kept-recent", "kept-boundary"} {
		a.create(t, ws, `{"title":"Retention `+key+`"}`, "Idempotency-Key", key)
	}
	age := map[string]time.Duration{
		"expired-1":     idemRetention + 24*time.Hour,
		"expired-2":     idemRetention + time.Minute,
		"kept-recent":   time.Hour,
		"kept-boundary": idemRetention - time.Minute,
	}
	for key, d := range age {
		exec(t, a, `UPDATE idempotency_keys SET created_at = $1 WHERE workspace_id = $2 AND idempotency_key = $3`,
			now.Add(-d), ws, key)
	}
	// Outbox: age events by the task they describe; 2 expired, 2 kept.
	outboxAge := map[string]time.Duration{
		"expired-1":     outboxRetention + 24*time.Hour,
		"expired-2":     outboxRetention + time.Minute,
		"kept-recent":   idemRetention + 24*time.Hour, // older than the idempotency period, younger than the outbox one
		"kept-boundary": outboxRetention - time.Minute,
	}
	for key, d := range outboxAge {
		exec(t, a, `UPDATE outbox_events SET occurred_at = $1
			WHERE workspace_id = $2 AND aggregate_id = (
				SELECT id FROM tasks WHERE workspace_id = $2 AND title = $3)`,
			now.Add(-d), ws, "Retention "+key)
	}

	// Batch size 1 exercises the multi-batch loop.
	store := postgres.NewRetentionStore(a.pool, 1, 10*time.Second)
	res, err := store.Purge(context.Background(), cutoffs(now))
	if err != nil || res.Skipped {
		t.Fatalf("Purge = %+v, %v", res, err)
	}
	if res.IdempotencyKeys < 2 || res.OutboxEvents < 2 {
		t.Fatalf("Purge deleted %+v, want at least 2 of each", res)
	}

	rows, err := a.pool.Query(context.Background(),
		`SELECT idempotency_key FROM idempotency_keys WHERE workspace_id = $1 ORDER BY idempotency_key`, ws)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 || keys[0] != "kept-boundary" || keys[1] != "kept-recent" {
		t.Fatalf("idempotency keys left = %v, want [kept-boundary kept-recent]", keys)
	}
	if n := countRows(t, a.pool, `SELECT count(*) FROM outbox_events WHERE workspace_id = $1`, ws); n != 2 {
		t.Fatalf("outbox events left = %d, want 2", n)
	}
	// Retention never touches the tasks themselves.
	if n := countRows(t, a.pool, `SELECT count(*) FROM tasks WHERE workspace_id = $1`, ws); n != 4 {
		t.Fatalf("tasks left = %d, want 4", n)
	}

	// A second run has nothing of ours left to delete.
	if _, err := store.Purge(context.Background(), cutoffs(now)); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, a.pool, `SELECT count(*) FROM idempotency_keys WHERE workspace_id = $1`, ws); n != 2 {
		t.Fatalf("second run changed kept keys: %d left", n)
	}
}

func TestExpiredIdempotencyKeyCreatesANewTask(t *testing.T) {
	a := startApp(t)
	ws := newWorkspace(t)
	body := `{"title":"Send the recap"}`

	first := a.create(t, ws, body, "Idempotency-Key", "recap-1")
	exec(t, a, `UPDATE idempotency_keys SET created_at = now() - interval '31 days' WHERE workspace_id = $1`, ws)
	store := postgres.NewRetentionStore(a.pool, 1000, 10*time.Second)
	if _, err := store.Purge(context.Background(), cutoffs(time.Now())); err != nil {
		t.Fatal(err)
	}

	// Documented trade-off: after the retention period a retried request is
	// no longer deduplicated and creates a second task.
	again := a.call(t, "POST", "/v1/tasks", ws, body, "Idempotency-Key", "recap-1")
	expectStatus(t, again, http.StatusCreated)
	if again.header.Get("Idempotent-Replayed") != "" || again.task(t).ID == first.ID {
		t.Fatalf("expired key replayed: header %q, id %s (first %s)",
			again.header.Get("Idempotent-Replayed"), again.task(t).ID, first.ID)
	}
	// The new reservation is fresh, so the key deduplicates again.
	replay := a.call(t, "POST", "/v1/tasks", ws, body, "Idempotency-Key", "recap-1")
	if replay.header.Get("Idempotent-Replayed") != "true" || replay.task(t).ID != again.task(t).ID {
		t.Fatalf("new reservation not replayed: %d %s", replay.status, replay.body)
	}
}

func TestRetentionSkipsWhileAnotherInstancePurges(t *testing.T) {
	a := startApp(t)
	ws := newWorkspace(t)
	a.create(t, ws, `{"title":"Locked"}`, "Idempotency-Key", "locked-1")
	exec(t, a, `UPDATE idempotency_keys SET created_at = now() - interval '31 days' WHERE workspace_id = $1`, ws)

	// Simulate another instance mid-batch by holding the purge lock.
	ctx := context.Background()
	other, err := a.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Rollback(ctx) //nolint:errcheck // no-op after commit
	var got bool
	if err := other.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock($1)`, postgres.RetentionLockKey).Scan(&got); err != nil || !got {
		t.Fatalf("take lock: %v %v", got, err)
	}

	store := postgres.NewRetentionStore(a.pool, 1000, 10*time.Second)
	res, err := store.Purge(ctx, cutoffs(time.Now()))
	if err != nil || !res.Skipped || res.IdempotencyKeys != 0 {
		t.Fatalf("Purge while locked = %+v, %v; want skipped", res, err)
	}
	if n := countRows(t, a.pool, `SELECT count(*) FROM idempotency_keys WHERE workspace_id = $1`, ws); n != 1 {
		t.Fatalf("skipped purge deleted rows: %d left", n)
	}

	if err := other.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if res, err := store.Purge(ctx, cutoffs(time.Now())); err != nil || res.Skipped {
		t.Fatalf("Purge after release = %+v, %v", res, err)
	}
	if n := countRows(t, a.pool, `SELECT count(*) FROM idempotency_keys WHERE workspace_id = $1`, ws); n != 0 {
		t.Fatalf("expired key survived: %d left", n)
	}
}
