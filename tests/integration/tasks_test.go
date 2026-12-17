//go:build integration

package integration

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"actionflow/internal/task"
)

func TestCRUDPersistsAcrossRestart(t *testing.T) {
	ws := newWorkspace(t)
	meeting := uuid.NewString()

	first := startApp(t)
	created := first.create(t, ws, `{"title":"Send recap","description":"to the team","meeting_id":"`+meeting+`","priority":"high","due_at":"2026-01-02T03:04:05.123456789+02:00"}`)
	if created.DueAt == nil || *created.DueAt != "2026-01-02T01:04:05.123456Z" {
		t.Fatalf("due_at not normalized to UTC microseconds: %v", created.DueAt)
	}
	first.stop() // simulate a service restart: new pool, new server

	second := startApp(t)
	path := "/v1/tasks/" + created.ID
	got := second.call(t, "GET", path, ws, "")
	expectStatus(t, got, http.StatusOK)
	if !bytes.Equal(bytes.TrimSpace(got.body), bytes.TrimSpace(mustJSON(t, created))) || got.header.Get("ETag") != `"1"` {
		t.Fatalf("task after restart differs:\n got %s\nwant %s", got.body, mustJSON(t, created))
	}

	if l := second.list(t, ws, "meeting_id="+meeting); len(l.Items) != 1 || l.Items[0].ID != created.ID {
		t.Fatalf("list by meeting: %+v", l)
	}

	patched := second.call(t, "PATCH", path, ws, `{"status":"in_progress","description":null}`, "If-Match", `"1"`)
	expectStatus(t, patched, http.StatusOK)
	p := patched.task(t)
	if p.Version != 2 || p.Status != "in_progress" || p.Description != nil || p.Title != "Send recap" ||
		p.Priority != "high" || p.UpdatedAt == p.CreatedAt || patched.header.Get("ETag") != `"2"` {
		t.Fatalf("unexpected patch result: %+v", p)
	}

	expectStatus(t, second.call(t, "PATCH", path, ws, `{"title":"x"}`), http.StatusPreconditionRequired)
	expectStatus(t, second.call(t, "PATCH", path, ws, `{"title":"x"}`, "If-Match", `"1"`), http.StatusPreconditionFailed)
	expectStatus(t, second.call(t, "PATCH", path, ws, `{"status":"pending"}`, "If-Match", `"2"`), http.StatusConflict)
	expectStatus(t, second.call(t, "DELETE", path, ws, "", "If-Match", `"1"`), http.StatusPreconditionFailed)
	expectStatus(t, second.call(t, "DELETE", path, ws, "", "If-Match", `"2"`), http.StatusNoContent)
	expectStatus(t, second.call(t, "GET", path, ws, ""), http.StatusNotFound)
	expectStatus(t, second.call(t, "DELETE", path, ws, "", "If-Match", `"2"`), http.StatusNotFound)
	expectStatus(t, second.call(t, "PATCH", path, ws, `{"title":"x"}`, "If-Match", `"2"`), http.StatusNotFound)
}

func TestTenantIsolation(t *testing.T) {
	a := startApp(t)
	owner, other := newWorkspace(t), newWorkspace(t)
	created := a.create(t, owner, `{"title":"private"}`)
	path := "/v1/tasks/" + created.ID

	expectStatus(t, a.call(t, "GET", path, other, ""), http.StatusNotFound)
	expectStatus(t, a.call(t, "PATCH", path, other, `{"title":"hijack"}`, "If-Match", `"1"`), http.StatusNotFound)
	expectStatus(t, a.call(t, "DELETE", path, other, "", "If-Match", `"1"`), http.StatusNotFound)
	if l := a.list(t, other, ""); len(l.Items) != 0 {
		t.Fatalf("other workspace sees tasks: %+v", l.Items)
	}
	expectStatus(t, a.call(t, "GET", path, "", ""), http.StatusUnauthorized)
	expectStatus(t, a.call(t, "GET", "/v1/tasks", "", ""), http.StatusUnauthorized)
	expectStatus(t, a.call(t, "GET", "/v1/tasks", "00000000-0000-0000-0000-000000000000", ""), http.StatusBadRequest)

	after := a.call(t, "GET", path, owner, "")
	expectStatus(t, after, http.StatusOK)
	if tj := after.task(t); tj.Title != "private" || tj.Version != 1 {
		t.Fatalf("task mutated by another workspace: %+v", tj)
	}
}

func TestListFiltersOrderingAndPagination(t *testing.T) {
	a := startApp(t)
	ws := newWorkspace(t)
	meetingA, meetingB, assignee := uuid.NewString(), uuid.NewString(), uuid.NewString()

	var all []taskJSON
	for i, body := range []string{
		`{"title":"a1","meeting_id":"` + meetingA + `","priority":"high"}`,
		`{"title":"a2","meeting_id":"` + meetingA + `","assignee_id":"` + assignee + `"}`,
		`{"title":"b1","meeting_id":"` + meetingB + `","priority":"low"}`,
		`{"title":"n1"}`,
		`{"title":"n2","assignee_id":"` + assignee + `","priority":"high"}`,
	} {
		tj := a.create(t, ws, body)
		if i == 1 {
			r := a.call(t, "PATCH", "/v1/tasks/"+tj.ID, ws, `{"status":"completed"}`, "If-Match", `"1"`)
			expectStatus(t, r, http.StatusOK)
			tj = r.task(t)
		}
		all = append(all, tj)
	}
	// Expected order: created_at DESC, id DESC.
	sort.Slice(all, func(i, j int) bool {
		if all[i].CreatedAt != all[j].CreatedAt {
			return parseTime(t, all[i].CreatedAt).After(parseTime(t, all[j].CreatedAt))
		}
		return all[i].ID > all[j].ID
	})

	full := a.list(t, ws, "")
	if got := ids(full.Items); strings.Join(got, ",") != strings.Join(ids(all), ",") || full.HasMore || full.Limit != 20 {
		t.Fatalf("unfiltered order:\n got %v\nwant %v", got, ids(all))
	}

	// Paginate with limit=2 and compare against the full ordering.
	var paged []taskJSON
	for offset := 0; ; offset += 2 {
		page := a.list(t, ws, "limit=2&offset="+itoa(offset))
		paged = append(paged, page.Items...)
		wantMore := offset+2 < len(all)
		if page.HasMore != wantMore {
			t.Fatalf("offset %d: has_more = %v, want %v", offset, page.HasMore, wantMore)
		}
		if !page.HasMore {
			break
		}
	}
	if strings.Join(ids(paged), ",") != strings.Join(ids(all), ",") {
		t.Fatalf("pagination order mismatch:\n got %v\nwant %v", ids(paged), ids(all))
	}
	if exact := a.list(t, ws, "limit=5"); exact.HasMore || len(exact.Items) != 5 {
		t.Fatalf("limit equal to total must not report has_more: %+v", exact)
	}
	if beyond := a.list(t, ws, "offset=10000"); len(beyond.Items) != 0 || beyond.HasMore {
		t.Fatalf("offset beyond end: %+v", beyond)
	}

	filters := map[string][]string{
		"meeting_id=" + meetingA:                   {"a1", "a2"},
		"meeting_id=" + meetingB:                   {"b1"},
		"assignee_id=" + assignee:                  {"a2", "n2"},
		"priority=high":                            {"a1", "n2"},
		"status=completed":                         {"a2"},
		"status=pending&priority=high":             {"a1", "n2"},
		"status=cancelled":                         {},
		"meeting_id=" + uuid.NewString():           {},
		"meeting_id=" + meetingA + "&priority=low": {},
	}
	for query, want := range filters {
		got := titles(a.list(t, ws, query).Items)
		sort.Strings(got)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("filter %q: got %v want %v", query, got, want)
		}
	}
}

// TestConcurrentUpdatesSameVersion verifies the conditional UPDATE: of N
// writers holding the same ETag, exactly one wins and the rest get 412.
func TestConcurrentUpdatesSameVersion(t *testing.T) {
	a := startApp(t)
	ws := newWorkspace(t)
	created := a.create(t, ws, `{"title":"race"}`)
	path := "/v1/tasks/" + created.ID

	const writers = 12
	statuses := statusesOf(runConcurrently(t, writers, func(i int) (response, error) {
		return a.do("PATCH", path, ws, `{"title":"writer `+itoa(i)+`"}`, "If-Match", `"1"`)
	}))
	if ok, stale := count(statuses, 200), count(statuses, 412); ok != 1 || stale != writers-1 {
		t.Fatalf("want 1x200 and %dx412, got %v", writers-1, statuses)
	}
	final := a.call(t, "GET", path, ws, "").task(t)
	if final.Version != 2 {
		t.Fatalf("final version = %d, want 2", final.Version)
	}
	if n := countEvents(t, a.pool, ws, task.EventTaskUpdated); n != 1 {
		t.Fatalf("TaskUpdated events = %d, want exactly 1 (only the winner)", n)
	}
}

func TestIdempotentCreate(t *testing.T) {
	a := startApp(t)
	ws, otherWS := newWorkspace(t), newWorkspace(t)
	meeting := uuid.NewString()
	body := `{"title":"Follow up","meeting_id":"` + meeting + `","source":"ai","due_at":"2026-02-01T10:00:00+01:00"}`
	// Same normalized input: whitespace, explicit defaults and another offset for the same instant.
	equivalent := `{"title":" Follow up ","meeting_id":"` + meeting + `","source":"ai","priority":"normal","due_at":"2026-02-01T09:00:00Z"}`

	first := a.call(t, "POST", "/v1/tasks", ws, body, "Idempotency-Key", "key-1")
	expectStatus(t, first, http.StatusCreated)
	replay := a.call(t, "POST", "/v1/tasks", ws, equivalent, "Idempotency-Key", "key-1")
	assertSameResponse(t, first, replay)
	if first.header.Get("Idempotent-Replayed") != "" || replay.header.Get("Idempotent-Replayed") != "true" {
		t.Fatalf("Idempotent-Replayed: original %q, replay %q", first.header.Get("Idempotent-Replayed"), replay.header.Get("Idempotent-Replayed"))
	}

	conflict := a.call(t, "POST", "/v1/tasks", ws, `{"title":"Something else"}`, "Idempotency-Key", "key-1")
	expectStatus(t, conflict, http.StatusConflict)
	if !strings.Contains(string(conflict.body), "idempotency-key-conflict") {
		t.Fatalf("conflict body: %s", conflict.body)
	}

	other := a.call(t, "POST", "/v1/tasks", otherWS, body, "Idempotency-Key", "key-1")
	expectStatus(t, other, http.StatusCreated)
	if other.task(t).ID == first.task(t).ID {
		t.Fatal("same key in another workspace must create an independent task")
	}
	if n := countRows(t, a.pool, "SELECT count(*) FROM tasks WHERE workspace_id = $1", ws); n != 1 {
		t.Fatalf("tasks in workspace = %d, want 1", n)
	}

	// Replay returns the original snapshot even after update and deletion.
	path := first.header.Get("Location")
	expectStatus(t, a.call(t, "PATCH", path, ws, `{"title":"changed"}`, "If-Match", `"1"`), http.StatusOK)
	assertSameResponse(t, first, a.call(t, "POST", "/v1/tasks", ws, body, "Idempotency-Key", "key-1"))
	expectStatus(t, a.call(t, "DELETE", path, ws, "", "If-Match", `"2"`), http.StatusNoContent)
	assertSameResponse(t, first, a.call(t, "POST", "/v1/tasks", ws, body, "Idempotency-Key", "key-1"))
	if n := countRows(t, a.pool, "SELECT count(*) FROM tasks WHERE workspace_id = $1", ws); n != 0 {
		t.Fatalf("replay after delete must not recreate the task, found %d", n)
	}

	// Non-ASCII bytes (legal HTTP obs-text) used to reach PostgreSQL and fail with 500.
	expectStatus(t, a.call(t, "POST", "/v1/tasks", ws, `{"title":"x"}`, "Idempotency-Key", "k\xff"), http.StatusBadRequest)

	// Without a key, identical requests create distinct tasks.
	x, y := a.create(t, ws, `{"title":"no key"}`), a.create(t, ws, `{"title":"no key"}`)
	if x.ID == y.ID {
		t.Fatal("requests without Idempotency-Key must not be deduplicated")
	}
}

func TestConcurrentIdempotentCreate(t *testing.T) {
	a := startApp(t)
	ws := newWorkspace(t)
	const clients = 12
	responses := runConcurrently(t, clients, func(int) (response, error) {
		return a.do("POST", "/v1/tasks", ws, `{"title":"once"}`, "Idempotency-Key", "concurrent-key")
	})
	for i := range responses {
		expectStatus(t, responses[i], http.StatusCreated)
		assertSameResponse(t, responses[0], responses[i])
	}
	if n := countRows(t, a.pool, "SELECT count(*) FROM tasks WHERE workspace_id = $1", ws); n != 1 {
		t.Fatalf("tasks created = %d, want exactly 1", n)
	}
	if n := countRows(t, a.pool, "SELECT count(*) FROM idempotency_keys WHERE workspace_id = $1", ws); n != 1 {
		t.Fatalf("idempotency records = %d, want 1", n)
	}
	if n := countEvents(t, a.pool, ws, ""); n != 1 {
		t.Fatalf("outbox events = %d, want exactly 1 (replays record none)", n)
	}
}

// TestIdempotencyRollbackLeavesNoReservation forces the task insert to fail
// after the key was reserved (a DB CHECK violation that bypasses domain
// validation) and verifies the reservation is rolled back with it.
func TestIdempotencyRollbackLeavesNoReservation(t *testing.T) {
	a := startApp(t)
	ws := newWorkspace(t)
	wsID := uuid.MustParse(ws)
	now := task.NormalizeTime(time.Now())
	invalid := task.Task{
		ID: uuid.New(), WorkspaceID: wsID, Title: strings.Repeat("x", task.MaxTitleLength+1),
		Status: task.StatusPending, Priority: task.PriorityNormal, Source: task.SourceManual,
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	_, err := a.store.CreateIdempotent(context.Background(), invalid, task.NewTaskCreated(uuid.New(), invalid),
		task.OperationCreate, "rollback-key", []byte("hash"))
	expectCheckViolation(t, err)
	if n := countRows(t, a.pool, "SELECT count(*) FROM idempotency_keys WHERE workspace_id = $1", wsID); n != 0 {
		t.Fatalf("orphan reservation left behind: %d rows", n)
	}
	if n := countRows(t, a.pool, "SELECT count(*) FROM tasks WHERE workspace_id = $1", wsID); n != 0 {
		t.Fatalf("task row left behind: %d rows", n)
	}
	if n := countEvents(t, a.pool, ws, ""); n != 0 {
		t.Fatalf("outbox event left behind: %d rows", n)
	}
	// The key is free again: a valid request with it succeeds.
	expectStatus(t, a.call(t, "POST", "/v1/tasks", ws, `{"title":"ok"}`, "Idempotency-Key", "rollback-key"), http.StatusCreated)
}

func TestDatabaseConstraints(t *testing.T) {
	a := startApp(t)
	ws := uuid.MustParse(newWorkspace(t))
	now := task.NormalizeTime(time.Now())
	valid := task.Task{
		WorkspaceID: ws, Title: "ok", Status: task.StatusPending, Priority: task.PriorityNormal,
		Source: task.SourceManual, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	for name, mutate := range map[string]func(*task.Task){
		"bad status":         func(t *task.Task) { t.Status = "done" },
		"bad priority":       func(t *task.Task) { t.Priority = "p0" },
		"bad source":         func(t *task.Task) { t.Source = "bot" },
		"zero version":       func(t *task.Task) { t.Version = 0 },
		"empty title":        func(t *task.Task) { t.Title = "" },
		"ai without meeting": func(t *task.Task) { t.Source = task.SourceAI },
	} {
		tk := valid
		tk.ID = uuid.New()
		mutate(&tk)
		t.Run(name, func(t *testing.T) {
			expectCheckViolation(t, a.store.Create(context.Background(), tk, task.NewTaskCreated(uuid.New(), tk)))
		})
	}
	// Every insert failed, so every transaction rolled back its event too.
	if n := countEvents(t, a.pool, ws.String(), ""); n != 0 {
		t.Fatalf("outbox events after failed creates: %d, want 0", n)
	}
}

const sqlstateCheckViolation = "23514"

// expectCheckViolation asserts err is a PostgreSQL check_violation (23514),
// not an unrelated failure such as a connection or syntax error.
func expectCheckViolation(t *testing.T, err error) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != sqlstateCheckViolation {
		t.Fatalf("want PostgreSQL check_violation (23514), got %v", err)
	}
}

// TestConcurrentDeleteAndPatchSameVersion races a DELETE against a PATCH
// holding the same ETag: exactly one succeeds. If DELETE wins the PATCH sees
// no task (404); if PATCH wins the DELETE's version is stale (412).
func TestConcurrentDeleteAndPatchSameVersion(t *testing.T) {
	a := startApp(t)
	ws := newWorkspace(t)
	const rounds = 10
	outcomes := map[string]int{}
	for round := 0; round < rounds; round++ {
		path := "/v1/tasks/" + a.create(t, ws, `{"title":"contested"}`).ID
		rs := runConcurrently(t, 2, func(i int) (response, error) {
			if i == 0 {
				return a.do("DELETE", path, ws, "", "If-Match", `"1"`)
			}
			return a.do("PATCH", path, ws, `{"title":"edited"}`, "If-Match", `"1"`)
		})
		del, patch := rs[0].status, rs[1].status
		after := a.call(t, "GET", path, ws, "")
		switch {
		case del == http.StatusNoContent && patch == http.StatusNotFound:
			outcomes["delete won"]++
			expectStatus(t, after, http.StatusNotFound)
		case patch == http.StatusOK && del == http.StatusPreconditionFailed:
			outcomes["patch won"]++
			expectStatus(t, after, http.StatusOK)
			if tj := after.task(t); tj.Version != 2 || tj.Title != "edited" {
				t.Fatalf("round %d: unexpected task after winning patch: %+v", round, tj)
			}
		default:
			t.Fatalf("round %d: DELETE %d, PATCH %d; want exactly one success (bodies %s | %s)",
				round, del, patch, rs[0].body, rs[1].body)
		}
	}
	t.Logf("outcomes over %d rounds: %v", rounds, outcomes)
}

// TestConcurrentIdempotentCreateDifferentPayloads sends one key with
// different payloads at once: exactly one request creates the task, every
// other one is a 409 conflict, and only one task row exists.
func TestConcurrentIdempotentCreateDifferentPayloads(t *testing.T) {
	a := startApp(t)
	ws := newWorkspace(t)
	const clients = 12
	rs := runConcurrently(t, clients, func(i int) (response, error) {
		return a.do("POST", "/v1/tasks", ws, `{"title":"payload `+itoa(i)+`"}`, "Idempotency-Key", "contested-key")
	})
	statuses := statusesOf(rs)
	if created, conflicts := count(statuses, http.StatusCreated), count(statuses, http.StatusConflict); created != 1 || conflicts != clients-1 {
		t.Fatalf("want 1x201 and %dx409, got %v", clients-1, statuses)
	}
	var winner taskJSON
	for _, r := range rs {
		if r.status == http.StatusCreated {
			winner = r.task(t)
		}
	}
	if n := countRows(t, a.pool, "SELECT count(*) FROM tasks WHERE workspace_id = $1", ws); n != 1 {
		t.Fatalf("tasks created = %d, want exactly 1", n)
	}
	if n := countRows(t, a.pool, "SELECT count(*) FROM tasks WHERE workspace_id = $1 AND id = $2 AND title = $3",
		ws, winner.ID, winner.Title); n != 1 {
		t.Fatalf("stored task does not match the 201 response %+v", winner)
	}
	if n := countRows(t, a.pool, "SELECT count(*) FROM idempotency_keys WHERE workspace_id = $1", ws); n != 1 {
		t.Fatalf("idempotency records = %d, want 1", n)
	}
}

func assertSameResponse(t *testing.T, want, got response) {
	t.Helper()
	expectStatus(t, got, want.status)
	for _, h := range []string{"Location", "ETag", "Content-Type"} {
		if want.header.Get(h) != got.header.Get(h) {
			t.Fatalf("header %s = %q, want %q", h, got.header.Get(h), want.header.Get(h))
		}
	}
	if !bytes.Equal(want.body, got.body) {
		t.Fatalf("body differs:\n got %s\nwant %s", got.body, want.body)
	}
}

// runConcurrently starts n goroutines that block on a shared barrier, then
// run fn. Workers never touch t; transport errors are collected and reported
// here, on the test goroutine.
func runConcurrently(t *testing.T, n int, fn func(i int) (response, error)) []response {
	t.Helper()
	results := make([]response, n)
	errs := make([]error, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results[i], errs[i] = fn(i)
		}()
	}
	close(start)
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatalf("concurrent requests failed: %v", err)
	}
	return results
}

func statusesOf(rs []response) []int {
	out := make([]int, len(rs))
	for i, r := range rs {
		out[i] = r.status
	}
	return out
}
