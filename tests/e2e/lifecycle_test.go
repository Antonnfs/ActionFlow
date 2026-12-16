//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// TestAIActionItemLifecycle drives an AI action item through its whole life
// the way the PHP monolith / gateway would, then checks the outbox it left.
func TestAIActionItemLifecycle(t *testing.T) {
	ws := newWorkspace(t)
	meeting := uuid.NewString()
	key := "e2e-" + uuid.NewString()
	const title, description = "Synthetic lifecycle item", "Synthetic lifecycle description"

	original := `{"title":"` + title + `","description":"` + description + `","meeting_id":"` + meeting +
		`","source":"ai","due_at":"2026-12-31T17:00:00+02:00"}`
	// Semantically equal: whitespace, padded title, explicit default priority
	// and null assignee, the same instant in another offset, reordered fields.
	equivalent := "{\n  \"source\": \"ai\",\n  \"due_at\": \"2026-12-31T10:00:00-05:00\",\n  \"priority\": \"normal\",\n" +
		"  \"assignee_id\": null,\n  \"meeting_id\": \"" + meeting + "\",\n  \"title\": \"  " + title + "  \",\n" +
		"  \"description\": \"" + description + "\"\n}"

	// 1. Create.
	first := create(t, ws, original, "Idempotency-Key", key)
	expectStatus(t, first, http.StatusCreated)
	created := first.task(t)
	expectHeader(t, first, "ETag", `"1"`)
	expectHeader(t, first, "Location", "/v1/tasks/"+created.ID)
	expectHeader(t, first, "Idempotent-Replayed", "")
	expectHeader(t, first, "Content-Type", "application/json")
	expectHeader(t, first, "Cache-Control", "no-store")
	if created.WorkspaceID != ws || created.MeetingID == nil || *created.MeetingID != meeting || created.Title != title ||
		created.Source != "ai" || created.Status != "pending" || created.Priority != "normal" || created.Version != 1 ||
		created.DueAt == nil || *created.DueAt != "2026-12-31T15:00:00Z" || created.AssigneeID != nil ||
		created.CreatedAt != created.UpdatedAt {
		t.Fatalf("unexpected created task: %s", first.body)
	}
	if _, err := uuid.Parse(created.ID); err != nil {
		t.Fatalf("id is not a UUID: %q", created.ID)
	}

	// 2. Retry with a semantically equal payload: identical 201, marked as replay.
	replay := create(t, ws, equivalent, "Idempotency-Key", key)
	expectReplayOf(t, first, replay)

	// 3. Same key, different payload: 409 problem.
	expectProblem(t, create(t, ws, strings.Replace(original, title, "Another synthetic item", 1), "Idempotency-Key", key),
		http.StatusConflict, "idempotency-key-conflict", "/v1/tasks")

	// 4. Read back through the Location header.
	got := get(t, first.header.Get("Location"), ws)
	expectStatus(t, got, http.StatusOK)
	expectHeader(t, got, "ETag", `"1"`)
	if !bytes.Equal(got.body, first.body) {
		t.Fatalf("GET body differs from create:\n got %s\nwant %s", got.body, first.body)
	}

	// 5. List the meeting's action items.
	if l := list(t, ws, "meeting_id="+meeting); len(l.Items) != 1 || l.Items[0].ID != created.ID || l.HasMore || l.NextCursor != nil {
		t.Fatalf("list by meeting: %+v", l)
	}

	id := created.ID
	// 6. Start work.
	r := patch(t, id, ws, `{"status":"in_progress"}`, `"1"`)
	expectStatus(t, r, http.StatusOK)
	expectHeader(t, r, "ETag", `"2"`)
	if p := r.task(t); p.Status != "in_progress" || p.Version != 2 || p.Title != title || p.UpdatedAt == p.CreatedAt {
		t.Fatalf("unexpected task after start: %s", r.body)
	}

	// 7. Stale ETag, 8. invalid transition.
	expectProblem(t, patch(t, id, ws, `{"priority":"low"}`, `"1"`), http.StatusPreconditionFailed, "stale-version", "/v1/tasks/"+id)
	expectProblem(t, patch(t, id, ws, `{"status":"pending"}`, `"2"`), http.StatusConflict, "invalid-transition", "/v1/tasks/"+id)

	// 9. Metadata edit.
	r = patch(t, id, ws, `{"priority":"high","description":"Synthetic revised description"}`, `"2"`)
	expectStatus(t, r, http.StatusOK)
	expectHeader(t, r, "ETag", `"3"`)
	if p := r.task(t); p.Priority != "high" || p.Description == nil || *p.Description != "Synthetic revised description" ||
		p.Status != "in_progress" || p.Version != 3 {
		t.Fatalf("unexpected task after metadata edit: %s", r.body)
	}

	// 10. Complete.
	r = patch(t, id, ws, `{"status":"completed"}`, `"3"`)
	expectStatus(t, r, http.StatusOK)
	expectHeader(t, r, "ETag", `"4"`)

	// 11. Terminal: metadata edits still allowed, status changes rejected.
	r = patch(t, id, ws, `{"title":"Synthetic lifecycle item (done)"}`, `"4"`)
	expectStatus(t, r, http.StatusOK)
	expectHeader(t, r, "ETag", `"5"`)
	if p := r.task(t); p.Status != "completed" || p.Title != "Synthetic lifecycle item (done)" || p.Version != 5 {
		t.Fatalf("unexpected task after terminal edit: %s", r.body)
	}
	expectProblem(t, patch(t, id, ws, `{"status":"pending"}`, `"5"`), http.StatusConflict, "invalid-transition", "/v1/tasks/"+id)

	// 12. Delete with the current ETag; the task is gone.
	expectProblem(t, del(t, id, ws, `"4"`), http.StatusPreconditionFailed, "stale-version", "/v1/tasks/"+id)
	d := del(t, id, ws, `"5"`)
	expectStatus(t, d, http.StatusNoContent)
	if len(d.body) != 0 {
		t.Fatalf("204 with a body: %s", d.body)
	}
	expectProblem(t, get(t, "/v1/tasks/"+id, ws), http.StatusNotFound, "not-found", "/v1/tasks/"+id)

	// 13. A replay after deletion still returns the original 201 snapshot.
	expectReplayOf(t, first, create(t, ws, original, "Idempotency-Key", key))

	t.Run("outbox", func(t *testing.T) {
		requireDB(t)
		events := outboxEvents(t, ws)
		type want struct {
			eventType string
			version   int
			fields    []string // nil: payload must be {}
		}
		wants := []want{
			{"TaskCreated", 1, nil},
			{"TaskUpdated", 2, []string{"status"}},
			{"TaskUpdated", 3, []string{"description", "priority"}},
			{"TaskUpdated", 4, []string{"status"}},
			{"TaskUpdated", 5, []string{"title"}},
			{"TaskDeleted", 5, nil},
		}
		if len(events) != len(wants) {
			t.Fatalf("%d outbox events, want %d (replays and rejected requests must record none): %+v", len(events), len(wants), events)
		}
		seen := map[string]bool{}
		for i, e := range events {
			w := wants[i]
			if e.EventType != w.eventType || e.Version != w.version || e.AggregateType != "task" || e.AggregateID != id ||
				e.WorkspaceID != ws || e.Published {
				t.Errorf("event %d = %+v, want %s v%d for task %s", i, e, w.eventType, w.version, id)
			}
			var payload map[string]json.RawMessage
			if err := json.Unmarshal([]byte(e.Payload), &payload); err != nil {
				t.Fatalf("event %d payload %q: %v", i, e.Payload, err)
			}
			if w.fields == nil {
				if len(payload) != 0 {
					t.Errorf("event %d payload = %s, want {}", i, e.Payload)
				}
			} else {
				var fields []string
				if len(payload) != 1 || json.Unmarshal(payload["fields"], &fields) != nil || !slices.Equal(fields, w.fields) {
					t.Errorf("event %d payload = %s, want fields %v", i, e.Payload, w.fields)
				}
			}
			if strings.Contains(strings.ToLower(e.Payload), "synthetic") {
				t.Errorf("event %d payload contains task content: %s", i, e.Payload)
			}
			if seen[e.EventID] {
				t.Errorf("duplicate event_id %s", e.EventID)
			}
			seen[e.EventID] = true
		}
	})
}

// TestManualTaskFlow: a user creates a task without an Idempotency-Key, then
// clears optional fields with null while omitted fields stay unchanged.
func TestManualTaskFlow(t *testing.T) {
	ws := newWorkspace(t)
	assignee := uuid.NewString()

	r := create(t, ws, `{"title":"  Book the follow-up room  ","description":"Synthetic notes","assignee_id":"`+assignee+
		`","due_at":"2027-01-15T09:30:00.123456789+01:00"}`)
	expectStatus(t, r, http.StatusCreated)
	expectHeader(t, r, "Idempotent-Replayed", "")
	expectHeader(t, r, "ETag", `"1"`)
	c := r.task(t)
	if c.Title != "Book the follow-up room" || c.Source != "manual" || c.Priority != "normal" || c.Status != "pending" ||
		c.MeetingID != nil || c.AssigneeID == nil || *c.AssigneeID != assignee || c.Description == nil ||
		c.DueAt == nil || *c.DueAt != "2027-01-15T08:30:00.123456Z" {
		t.Fatalf("unexpected manual task: %s", r.body)
	}
	for _, ts := range []string{c.CreatedAt, c.UpdatedAt} {
		tm, err := time.Parse(time.RFC3339Nano, ts)
		if err != nil || !strings.HasSuffix(ts, "Z") || tm.Nanosecond()%1000 != 0 {
			t.Fatalf("timestamp %q is not UTC with microsecond precision", ts)
		}
	}

	// Clearing with null.
	r = patch(t, c.ID, ws, `{"description":null,"assignee_id":null,"due_at":null}`, `"1"`)
	expectStatus(t, r, http.StatusOK)
	p := r.task(t)
	if p.Description != nil || p.AssigneeID != nil || p.DueAt != nil || p.Title != c.Title || p.Priority != c.Priority ||
		p.Status != c.Status || p.Source != "manual" || p.Version != 2 || p.CreatedAt != c.CreatedAt {
		t.Fatalf("unexpected task after clearing: %s", r.body)
	}

	// Omitted fields are preserved.
	r = patch(t, c.ID, ws, `{"priority":"low"}`, `"2"`)
	expectStatus(t, r, http.StatusOK)
	if p := r.task(t); p.Priority != "low" || p.Title != c.Title || p.Description != nil || p.Status != "pending" || p.Version != 3 {
		t.Fatalf("unexpected task after partial update: %s", r.body)
	}
	g := get(t, "/v1/tasks/"+c.ID, ws)
	expectStatus(t, g, http.StatusOK)
	expectHeader(t, g, "ETag", `"3"`)
	if !bytes.Equal(g.body, r.body) {
		t.Fatalf("GET differs from last PATCH:\n got %s\nwant %s", g.body, r.body)
	}

	// Without a key every POST creates a new task.
	again := mustCreate(t, ws, `{"title":"Book the follow-up room"}`)
	if again.ID == c.ID {
		t.Fatal("keyless create returned an existing task")
	}
}

// expectReplayOf checks that replay repeats original's 201 exactly (status,
// Location, ETag, body) and is marked with Idempotent-Replayed: true.
func expectReplayOf(t *testing.T, original, replay response) {
	t.Helper()
	expectStatus(t, replay, http.StatusCreated)
	expectHeader(t, replay, "Idempotent-Replayed", "true")
	for _, h := range []string{"Location", "ETag", "Content-Type"} {
		expectHeader(t, replay, h, original.header.Get(h))
	}
	if !bytes.Equal(replay.body, original.body) {
		t.Fatalf("replay body differs:\n got %s\nwant %s", replay.body, original.body)
	}
}

type outboxRow struct {
	EventID       string
	WorkspaceID   string
	AggregateType string
	AggregateID   string
	EventType     string
	Version       int
	Payload       string
	Published     bool
}

// outboxEvents reads the workspace's outbox rows in version order (read-only).
func outboxEvents(t *testing.T, ws string) []outboxRow {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	rows, err := db.Query(ctx, `
		SELECT event_id::text, workspace_id::text, aggregate_type, aggregate_id::text, event_type,
		       version, payload::text, published_at IS NOT NULL
		FROM outbox_events WHERE workspace_id = $1
		ORDER BY version, CASE event_type WHEN 'TaskCreated' THEN 0 WHEN 'TaskUpdated' THEN 1 ELSE 2 END`, ws)
	if err != nil {
		t.Fatalf("query outbox: %v", err)
	}
	defer rows.Close()
	var out []outboxRow
	for rows.Next() {
		var o outboxRow
		if err := rows.Scan(&o.EventID, &o.WorkspaceID, &o.AggregateType, &o.AggregateID, &o.EventType,
			&o.Version, &o.Payload, &o.Published); err != nil {
			t.Fatalf("scan outbox: %v", err)
		}
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("outbox rows: %v", err)
	}
	return out
}

func countEvents(t *testing.T, ws, eventType string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(context.Background(),
		`SELECT count(*) FROM outbox_events WHERE workspace_id = $1 AND event_type = $2`, ws, eventType).Scan(&n); err != nil {
		t.Fatalf("count events: %v", err)
	}
	return n
}
