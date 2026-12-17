//go:build integration

package integration

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"actionflow/internal/task"
)

type outboxRow struct {
	EventID       string
	WorkspaceID   string
	AggregateType string
	AggregateID   string
	EventType     string
	Version       int
	OccurredAt    time.Time
	Payload       string
	Published     bool
}

// outboxEvents returns the workspace's outbox rows in version order.
func outboxEvents(t *testing.T, pool *pgxpool.Pool, ws string) []outboxRow {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT event_id::text, workspace_id::text, aggregate_type, aggregate_id::text, event_type,
		       version, occurred_at, payload::text, published_at IS NOT NULL
		FROM outbox_events WHERE workspace_id = $1 ORDER BY version, occurred_at`, ws)
	if err != nil {
		t.Fatalf("query outbox: %v", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (outboxRow, error) {
		var o outboxRow
		err := r.Scan(&o.EventID, &o.WorkspaceID, &o.AggregateType, &o.AggregateID, &o.EventType,
			&o.Version, &o.OccurredAt, &o.Payload, &o.Published)
		return o, err
	})
	if err != nil {
		t.Fatalf("scan outbox: %v", err)
	}
	return out
}

// countEvents counts the workspace's outbox rows, optionally of one type.
func countEvents(t *testing.T, pool *pgxpool.Pool, ws string, eventType task.EventType) int {
	t.Helper()
	return countRows(t, pool,
		`SELECT count(*) FROM outbox_events WHERE workspace_id = $1 AND ($2 = '' OR event_type = $2)`,
		ws, string(eventType))
}

func TestOutboxRecordsOneEventPerMutation(t *testing.T) {
	a := startApp(t)
	ws := newWorkspace(t)
	const title, description = "Confidential synthetic title", "Confidential synthetic description"

	expectEvents := func(step string, want int) []outboxRow {
		t.Helper()
		got := outboxEvents(t, a.pool, ws)
		if len(got) != want {
			t.Fatalf("%s: %d outbox events, want %d: %+v", step, len(got), want, got)
		}
		return got
	}
	checkEvent := func(e outboxRow, taskID, eventType string, version int, at string, payload string) {
		t.Helper()
		if e.WorkspaceID != ws || e.AggregateType != "task" || e.AggregateID != taskID || e.EventType != eventType ||
			e.Version != version || !e.OccurredAt.Equal(parseTime(t, at)) || e.Payload != payload || e.Published {
			t.Fatalf("unexpected %s event: %+v (want task %s v%d at %s payload %s)", eventType, e, taskID, version, at, payload)
		}
		if strings.Contains(e.Payload, "Confidential") {
			t.Fatalf("event payload contains task content: %s", e.Payload)
		}
	}

	body := `{"title":"` + title + `","description":"` + description + `"}`
	first := a.call(t, "POST", "/v1/tasks", ws, body, "Idempotency-Key", "outbox-key")
	expectStatus(t, first, http.StatusCreated)
	created := first.task(t)
	events := expectEvents("create", 1)
	checkEvent(events[0], created.ID, "TaskCreated", 1, created.CreatedAt, `{}`)

	// Replay and idempotency conflict record nothing.
	expectStatus(t, a.call(t, "POST", "/v1/tasks", ws, body, "Idempotency-Key", "outbox-key"), http.StatusCreated)
	expectStatus(t, a.call(t, "POST", "/v1/tasks", ws, `{"title":"other"}`, "Idempotency-Key", "outbox-key"), http.StatusConflict)
	expectEvents("replay and conflict", 1)

	path := "/v1/tasks/" + created.ID
	patched := a.call(t, "PATCH", path, ws, `{"status":"in_progress","description":null}`, "If-Match", `"1"`)
	expectStatus(t, patched, http.StatusOK)
	updated := patched.task(t)
	events = expectEvents("patch", 2)
	checkEvent(events[1], created.ID, "TaskUpdated", 2, updated.UpdatedAt, `{"fields": ["description", "status"]}`)

	// Failed mutations record nothing.
	expectStatus(t, a.call(t, "PATCH", path, ws, `{"title":"x"}`, "If-Match", `"1"`), http.StatusPreconditionFailed)
	expectStatus(t, a.call(t, "PATCH", path, ws, `{"status":"pending"}`, "If-Match", `"2"`), http.StatusConflict)
	expectStatus(t, a.call(t, "PATCH", path, ws, `{}`, "If-Match", `"2"`), http.StatusUnprocessableEntity)
	expectStatus(t, a.call(t, "PATCH", path, ws, `{"title":"x"}`), http.StatusPreconditionRequired)
	expectStatus(t, a.call(t, "PATCH", "/v1/tasks/"+uuid.NewString(), ws, `{"title":"x"}`, "If-Match", `"1"`), http.StatusNotFound)
	expectStatus(t, a.call(t, "DELETE", path, ws, "", "If-Match", `"1"`), http.StatusPreconditionFailed)
	expectEvents("failed mutations", 2)

	expectStatus(t, a.call(t, "DELETE", path, ws, "", "If-Match", `"2"`), http.StatusNoContent)
	events = expectEvents("delete", 3)
	if events[2].EventType != "TaskDeleted" {
		t.Fatalf("third event = %+v, want TaskDeleted", events[2])
	}
	// occurred_at for a delete comes from the service clock, so only bound it.
	if d := events[2].OccurredAt; d.Before(parseTime(t, updated.UpdatedAt)) || d.After(time.Now().Add(time.Minute)) {
		t.Fatalf("TaskDeleted occurred_at out of range: %v", d)
	}
	checkEvent(events[2], created.ID, "TaskDeleted", 2, events[2].OccurredAt.Format(time.RFC3339Nano), `{}`)

	// The event survives the hard delete; a repeated delete records nothing.
	expectStatus(t, a.call(t, "DELETE", path, ws, "", "If-Match", `"2"`), http.StatusNotFound)
	expectEvents("delete of a missing task", 3)

	ids := map[string]bool{}
	for _, e := range events {
		ids[e.EventID] = true
	}
	if len(ids) != 3 {
		t.Fatalf("event IDs are not unique: %+v", events)
	}
}

func TestOutboxCrossTenantAttemptsRecordNothing(t *testing.T) {
	a := startApp(t)
	owner, other := newWorkspace(t), newWorkspace(t)
	created := a.create(t, owner, `{"title":"private"}`)
	path := "/v1/tasks/" + created.ID
	expectStatus(t, a.call(t, "PATCH", path, other, `{"title":"hijack"}`, "If-Match", `"1"`), http.StatusNotFound)
	expectStatus(t, a.call(t, "DELETE", path, other, "", "If-Match", `"1"`), http.StatusNotFound)
	if n := countEvents(t, a.pool, other, ""); n != 0 {
		t.Fatalf("cross-tenant attempts recorded %d events", n)
	}
	if n := countEvents(t, a.pool, owner, ""); n != 1 {
		t.Fatalf("owner events = %d, want 1 (TaskCreated)", n)
	}
}
