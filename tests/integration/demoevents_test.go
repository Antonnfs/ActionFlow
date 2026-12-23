//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"actionflow/internal/demoevents"
)

type demoEventJSON struct {
	EventID    string   `json:"event_id"`
	TaskID     string   `json:"task_id"`
	EventType  string   `json:"event_type"`
	Version    int      `json:"version"`
	OccurredAt string   `json:"occurred_at"`
	Fields     []string `json:"fields"`
	Published  bool     `json:"published"`
}

// readDemoEvents asks the demo-events handler, backed by pool, for one task.
func readDemoEvents(t *testing.T, pool *pgxpool.Pool, ws, taskID string) response {
	t.Helper()
	h := demoevents.NewHandler(demoevents.NewStore(pool, 10*time.Second), slog.New(slog.NewTextHandler(io.Discard, nil)))
	req := httptest.NewRequest(http.MethodGet, "/demo/events?task_id="+taskID, nil)
	req.Header.Set("X-Workspace-ID", ws)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return response{status: rec.Code, header: rec.Header(), body: rec.Body.Bytes()}
}

func demoEvents(t *testing.T, pool *pgxpool.Pool, ws, taskID string) []demoEventJSON {
	t.Helper()
	r := readDemoEvents(t, pool, ws, taskID)
	expectStatus(t, r, http.StatusOK)
	var body struct {
		Items []demoEventJSON `json:"items"`
	}
	if err := json.Unmarshal(r.body, &body); err != nil {
		t.Fatalf("decode events: %v (body %s)", err, r.body)
	}
	if body.Items == nil {
		t.Fatalf("items must be an array, not null: %s", r.body)
	}
	return body.Items
}

func TestDemoEventsReturnTheHistoryOfADeletedTask(t *testing.T) {
	a := startApp(t)
	ws := newWorkspace(t)
	const title = "Confidential synthetic title"
	task := a.create(t, ws, `{"title":"`+title+`"}`)
	a.create(t, ws, `{"title":"Another synthetic task"}`) // must not appear below
	path := "/v1/tasks/" + task.ID

	expectStatus(t, a.call(t, "PATCH", path, ws, `{"status":"in_progress","priority":"high"}`, "If-Match", `"1"`), http.StatusOK)
	expectStatus(t, a.call(t, "PATCH", path, ws, `{"status":"pending"}`, "If-Match", `"2"`), http.StatusConflict)
	expectStatus(t, a.call(t, "DELETE", path, ws, "", "If-Match", `"2"`), http.StatusNoContent)

	got := demoEvents(t, a.pool, ws, task.ID)
	want := []struct {
		eventType string
		version   int
		fields    []string
	}{
		{"TaskCreated", 1, []string{}},
		{"TaskUpdated", 2, []string{"priority", "status"}},
		{"TaskDeleted", 2, []string{}},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d events, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		e := got[i]
		if e.EventType != w.eventType || e.Version != w.version || !slices.Equal(e.Fields, w.fields) ||
			e.TaskID != task.ID || e.Published {
			t.Errorf("event %d = %+v, want %+v", i, e, w)
		}
	}
	if !parseTime(t, got[0].OccurredAt).Equal(parseTime(t, task.CreatedAt)) {
		t.Errorf("created event at %s, want %s", got[0].OccurredAt, task.CreatedAt)
	}
	if body := string(readDemoEvents(t, a.pool, ws, task.ID).body); strings.Contains(body, title) {
		t.Errorf("response contains task content: %s", body)
	}
}

func TestDemoEventsAreScopedToTheWorkspace(t *testing.T) {
	a := startApp(t)
	owner, other := newWorkspace(t), newWorkspace(t)
	task := a.create(t, owner, `{"title":"Synthetic task"}`)

	if got := demoEvents(t, a.pool, owner, task.ID); len(got) != 1 {
		t.Errorf("owner sees %d events, want 1", len(got))
	}
	if got := demoEvents(t, a.pool, other, task.ID); len(got) != 0 {
		t.Errorf("another workspace sees %+v", got)
	}
}

func TestDemoEventsAreBoundedAndShowPublication(t *testing.T) {
	a := startApp(t)
	ws, taskID := newWorkspace(t), uuid.NewString()
	// More rows than one response returns; only the first is published.
	if _, err := a.pool.Exec(context.Background(), `
		INSERT INTO outbox_events
			(event_id, workspace_id, aggregate_type, aggregate_id, event_type, version, occurred_at, payload, published_at)
		SELECT gen_random_uuid(), $1, 'task', $2, 'TaskUpdated', n, now(), '{"fields":["title"]}',
			CASE WHEN n = 1 THEN now() END
		FROM generate_series(1, 60) AS n`, ws, taskID); err != nil {
		t.Fatalf("insert events: %v", err)
	}

	got := demoEvents(t, a.pool, ws, taskID)
	if len(got) != 50 {
		t.Fatalf("got %d events, want 50", len(got))
	}
	for i, e := range got {
		if e.Version != i+1 || e.Published != (i == 0) {
			t.Fatalf("event %d = version %d, published %t", i, e.Version, e.Published)
		}
	}
}

func TestDemoEventsHideDatabaseErrors(t *testing.T) {
	pool, err := pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	pool.Close() // every query now fails

	r := readDemoEvents(t, pool, uuid.NewString(), uuid.NewString())
	expectStatus(t, r, http.StatusInternalServerError)
	if strings.Contains(string(r.body), "pool") {
		t.Errorf("internal error leaked: %s", r.body)
	}
}
