package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"

	"actionflow/internal/metrics"
	"actionflow/internal/task"
)

const (
	testWS     = "00000000-0000-4000-8000-0000000000aa"
	testMeetID = "00000000-0000-4000-8000-0000000000bb"
	nilUUID    = "00000000-0000-0000-0000-000000000000"
)

// memStore is an in-memory task.Store for transport tests. It does not try to
// prove database concurrency guarantees; integration tests cover those.
// Committed events are recorded in events.
type memStore struct {
	mu     sync.Mutex
	tasks  map[uuid.UUID]task.Task
	keys   map[string]task.IdempotentCreate
	events []task.Event
}

func newMemStore() *memStore {
	return &memStore{tasks: map[uuid.UUID]task.Task{}, keys: map[string]task.IdempotentCreate{}}
}

func (m *memStore) Create(_ context.Context, t task.Task, e task.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tasks[t.ID] = t
	m.events = append(m.events, e)
	return nil
}

func (m *memStore) CreateIdempotent(_ context.Context, t task.Task, e task.Event, op, key string, h []byte) (task.IdempotentCreate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := t.WorkspaceID.String() + "/" + op + "/" + key
	if rec, ok := m.keys[k]; ok {
		rec.Replayed = true
		return rec, nil
	}
	m.tasks[t.ID] = t
	m.events = append(m.events, e)
	m.keys[k] = task.IdempotentCreate{Task: t, RequestHash: h}
	return m.keys[k], nil
}

func (m *memStore) Get(_ context.Context, ws, id uuid.UUID) (task.Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[id]
	if !ok || t.WorkspaceID != ws {
		return task.Task{}, task.ErrNotFound
	}
	return t, nil
}

func (m *memStore) List(_ context.Context, ws uuid.UUID, f task.ListFilter) ([]task.Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var all []task.Task
	for _, t := range m.tasks {
		if t.WorkspaceID != ws ||
			(f.Status != nil && t.Status != *f.Status) || (f.Priority != nil && t.Priority != *f.Priority) ||
			(f.MeetingID != nil && (t.MeetingID == nil || *t.MeetingID != *f.MeetingID)) ||
			(f.AssigneeID != nil && (t.AssigneeID == nil || *t.AssigneeID != *f.AssigneeID)) {
			continue
		}
		all = append(all, t)
	}
	// created_at DESC, id DESC, like the PostgreSQL store.
	slices.SortFunc(all, func(a, b task.Task) int {
		if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
			return c
		}
		return bytes.Compare(b.ID[:], a.ID[:])
	})
	if f.After != nil {
		i := slices.IndexFunc(all, func(t task.Task) bool {
			c := f.After.CreatedAt.Compare(t.CreatedAt)
			return c > 0 || (c == 0 && bytes.Compare(t.ID[:], f.After.ID[:]) < 0)
		})
		if i < 0 {
			i = len(all)
		}
		all = all[i:]
	}
	all = all[min(f.Offset, len(all)):]
	return all[:min(f.Limit, len(all))], nil
}

func (m *memStore) UpdateIfVersion(_ context.Context, t task.Task, expected int, e task.Event) (task.Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.tasks[t.ID]
	if !ok || cur.WorkspaceID != t.WorkspaceID {
		return task.Task{}, task.ErrNotFound
	}
	if cur.Version != expected {
		return task.Task{}, task.ErrVersionMismatch
	}
	m.tasks[t.ID] = t
	m.events = append(m.events, e)
	return t, nil
}

func (m *memStore) DeleteIfVersion(_ context.Context, ws, id uuid.UUID, expected int, e task.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.tasks[id]
	if !ok || cur.WorkspaceID != ws {
		return task.ErrNotFound
	}
	if cur.Version != expected {
		return task.ErrVersionMismatch
	}
	delete(m.tasks, id)
	m.events = append(m.events, e)
	return nil
}

type pingFunc func(context.Context) error

func (f pingFunc) Ping(ctx context.Context) error { return f(ctx) }

func newTestHandler(t *testing.T, db Pinger) *Handler {
	t.Helper()
	h, _ := newInstrumentedHandler(t, db)
	return h
}

// newInstrumentedHandler also returns the handler's own metrics registry.
func newInstrumentedHandler(t *testing.T, db Pinger) (*Handler, *prometheus.Registry) {
	t.Helper()
	if db == nil {
		db = pingFunc(func(context.Context) error { return nil })
	}
	now := func() time.Time { return time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC) }
	svc := task.NewService(newMemStore(), now, uuid.New)
	reg := prometheus.NewRegistry()
	return NewHandler(svc, DevHeaderAuthenticator{}, db, discardLog(), metrics.NewHTTP(reg)), reg
}

func discardLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

type req struct {
	method, path, body string
	headers            map[string]string
}

func do(t *testing.T, h http.Handler, r req) *httptest.ResponseRecorder {
	t.Helper()
	httpReq := httptest.NewRequest(r.method, r.path, strings.NewReader(r.body))
	if r.body != "" {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	httpReq.Header.Set(workspaceHeader, testWS)
	for k, v := range r.headers {
		if v == "" {
			httpReq.Header.Del(k)
		} else {
			httpReq.Header.Set(k, v)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httpReq)
	return rec
}

func decodeProblem(t *testing.T, rec *httptest.ResponseRecorder) problem {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("Content-Type = %q, want application/problem+json (body %s)", ct, rec.Body)
	}
	var p problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("decode problem: %v", err)
	}
	if p.Status != rec.Code || p.Type == "" || p.Title == "" || p.Instance == "" {
		t.Fatalf("incomplete problem: %+v", p)
	}
	return p
}

func createTask(t *testing.T, h http.Handler, body string) taskResponse {
	t.Helper()
	rec := do(t, h, req{method: "POST", path: "/v1/tasks", body: body})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: status %d body %s", rec.Code, rec.Body)
	}
	var tr taskResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil {
		t.Fatal(err)
	}
	return tr
}

func TestCreateSuccess(t *testing.T) {
	h := newTestHandler(t, nil)
	rec := do(t, h, req{method: "POST", path: "/v1/tasks",
		body: `{"title":"  Recap  ","meeting_id":"` + testMeetID + `","source":"ai","due_at":"2026-01-01T02:00:00+02:00"}`})
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d body %s", rec.Code, rec.Body)
	}
	var tr taskResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &tr)
	if rec.Header().Get("Location") != "/v1/tasks/"+tr.ID || rec.Header().Get("ETag") != `"1"` {
		t.Fatalf("headers: %v", rec.Header())
	}
	if tr.Title != "Recap" || tr.Status != "pending" || tr.Priority != "normal" || tr.Source != "ai" ||
		tr.WorkspaceID != testWS || *tr.DueAt != "2026-01-01T00:00:00Z" || tr.Version != 1 {
		t.Fatalf("unexpected body: %+v", tr)
	}
}

func TestCreateRejections(t *testing.T) {
	h := newTestHandler(t, nil)
	long := strings.Repeat("a", MaxBodyBytes)
	tests := []struct {
		name    string
		r       req
		status  int
		pointer string
	}{
		{"missing identity", req{body: `{"title":"x"}`, headers: map[string]string{workspaceHeader: ""}}, 401, ""},
		{"invalid identity", req{body: `{"title":"x"}`, headers: map[string]string{workspaceHeader: "nope"}}, 400, ""},
		{"nil workspace", req{body: `{"title":"x"}`, headers: map[string]string{workspaceHeader: nilUUID}}, 400, ""},
		{"no content type", req{body: `{"title":"x"}`, headers: map[string]string{"Content-Type": ""}}, 415, ""},
		{"wrong content type", req{body: `{"title":"x"}`, headers: map[string]string{"Content-Type": "text/plain"}}, 415, ""},
		{"oversized", req{body: `{"title":"x","description":"` + long + `"}`}, 413, ""},
		{"malformed", req{body: `{"title":`}, 400, ""},
		{"trailing json", req{body: `{"title":"x"} {}`}, 400, ""},
		{"trailing garbage", req{body: `{"title":"x"}x`}, 400, ""},
		{"not an object", req{body: `["x"]`}, 400, ""},
		{"null body", req{body: `null`}, 400, ""},
		{"invalid utf8", req{body: "{\"title\":\"\xff\"}"}, 400, ""},
		{"unknown field", req{body: `{"title":"x","status":"completed"}`}, 400, ""},
		{"client id", req{body: `{"title":"x","id":"` + testMeetID + `"}`}, 400, ""},
		{"client workspace", req{body: `{"title":"x","workspace_id":"` + testMeetID + `"}`}, 400, ""},
		{"wrong type", req{body: `{"title":5}`}, 400, ""},
		{"long idempotency key", req{body: `{"title":"x"}`, headers: map[string]string{"Idempotency-Key": strings.Repeat("k", 129)}}, 400, ""},
		{"non-UTF-8 idempotency key", req{body: `{"title":"x"}`, headers: map[string]string{"Idempotency-Key": "k\xff"}}, 400, ""},
		{"non-ASCII idempotency key", req{body: `{"title":"x"}`, headers: map[string]string{"Idempotency-Key": "ключ"}}, 400, ""},
		{"idempotency key with space", req{body: `{"title":"x"}`, headers: map[string]string{"Idempotency-Key": "a b"}}, 400, ""},
		{"duplicate field", req{body: `{"title":"a","title":"b"}`}, 400, ""},
		{"duplicate null then value", req{body: `{"title":null,"title":"x"}`}, 400, ""},
		{"case-folded duplicate", req{body: `{"title":"a","TITLE":"b"}`}, 400, ""},
		{"nil meeting uuid", req{body: `{"title":"x","meeting_id":"` + nilUUID + `"}`}, 422, "/meeting_id"},
		{"nil assignee uuid", req{body: `{"title":"x","assignee_id":"` + nilUUID + `"}`}, 422, "/assignee_id"},
		{"missing title", req{body: `{}`}, 422, "/title"},
		{"null title", req{body: `{"title":null}`}, 422, "/title"},
		{"blank title", req{body: `{"title":"   "}`}, 422, "/title"},
		{"long title", req{body: `{"title":"` + strings.Repeat("ж", 201) + `"}`}, 422, "/title"},
		{"NUL title", req{body: `{"title":"a\u0000b"}`}, 422, "/title"},
		{"bad meeting uuid", req{body: `{"title":"x","meeting_id":"123"}`}, 422, "/meeting_id"},
		{"bad assignee uuid", req{body: `{"title":"x","assignee_id":"{` + testMeetID + `}"}`}, 422, "/assignee_id"},
		{"bad priority", req{body: `{"title":"x","priority":"urgent"}`}, 422, "/priority"},
		{"bad source", req{body: `{"title":"x","source":"bot"}`}, 422, "/source"},
		{"bad due_at", req{body: `{"title":"x","due_at":"tomorrow"}`}, 422, "/due_at"},
		{"ai without meeting", req{body: `{"title":"x","source":"ai"}`}, 422, "/meeting_id"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.r.method, tc.r.path = "POST", "/v1/tasks"
			rec := do(t, h, tc.r)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tc.status, rec.Body)
			}
			p := decodeProblem(t, rec)
			if tc.pointer != "" && (len(p.Errors) == 0 || p.Errors[0].Pointer != tc.pointer) {
				t.Fatalf("errors = %+v, want pointer %q", p.Errors, tc.pointer)
			}
		})
	}
}

func TestPatchNullAndOmitted(t *testing.T) {
	h := newTestHandler(t, nil)
	created := createTask(t, h, `{"title":"t","description":"d","assignee_id":"`+testMeetID+`","due_at":"2026-05-01T00:00:00Z","priority":"high"}`)
	path := "/v1/tasks/" + created.ID

	rec := do(t, h, req{method: "PATCH", path: path, body: `{"description":null,"assignee_id":null,"due_at":null}`,
		headers: map[string]string{"If-Match": `"1"`}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body)
	}
	var got taskResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got.Description != nil || got.AssigneeID != nil || got.DueAt != nil {
		t.Fatalf("null did not clear: %+v", got)
	}
	if got.Title != "t" || got.Priority != "high" || got.Version != 2 || rec.Header().Get("ETag") != `"2"` {
		t.Fatalf("omitted fields not preserved or version not bumped: %+v", got)
	}
}

func TestPatchRejections(t *testing.T) {
	h := newTestHandler(t, nil)
	created := createTask(t, h, `{"title":"t"}`)
	path := "/v1/tasks/" + created.ID
	tests := []struct {
		name    string
		path    string
		body    string
		ifMatch string
		status  int
	}{
		{"missing If-Match", path, `{"title":"x"}`, "", 428},
		{"wildcard", path, `{"title":"x"}`, "*", 400},
		{"weak", path, `{"title":"x"}`, `W/"1"`, 400},
		{"multiple", path, `{"title":"x"}`, `"1", "2"`, 400},
		{"unquoted", path, `{"title":"x"}`, `1`, 400},
		{"zero", path, `{"title":"x"}`, `"0"`, 400},
		{"not a number", path, `{"title":"x"}`, `"abc"`, 400},
		{"stale", path, `{"title":"x"}`, `"7"`, 412},
		{"empty patch", path, `{}`, `"1"`, 422},
		{"null title", path, `{"title":null}`, `"1"`, 422},
		{"null status", path, `{"status":null}`, `"1"`, 422},
		{"bad status", path, `{"status":"done"}`, `"1"`, 422},
		{"bad assignee", path, `{"assignee_id":"x"}`, `"1"`, 422},
		{"nil assignee", path, `{"assignee_id":"` + nilUUID + `"}`, `"1"`, 422},
		{"duplicate null then value", path, `{"description":null,"description":"new"}`, `"1"`, 400},
		{"duplicate required field", path, `{"title":null,"title":"x"}`, `"1"`, 400},
		{"nil path id", "/v1/tasks/" + nilUUID, `{"title":"x"}`, `"1"`, 400},
		{"immutable meeting_id", path, `{"meeting_id":null}`, `"1"`, 400},
		{"immutable source", path, `{"source":"ai"}`, `"1"`, 400},
		{"client version", path, `{"version":5}`, `"1"`, 400},
		{"bad path id", "/v1/tasks/not-a-uuid", `{"title":"x"}`, `"1"`, 400},
		{"unknown task", "/v1/tasks/" + uuid.NewString(), `{"title":"x"}`, `"1"`, 404},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(t, h, req{method: "PATCH", path: tc.path, body: tc.body, headers: map[string]string{"If-Match": tc.ifMatch}})
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tc.status, rec.Body)
			}
			decodeProblem(t, rec)
		})
	}
}

func TestDeleteRequiresIfMatch(t *testing.T) {
	h := newTestHandler(t, nil)
	created := createTask(t, h, `{"title":"t"}`)
	path := "/v1/tasks/" + created.ID
	if rec := do(t, h, req{method: "DELETE", path: path}); rec.Code != 428 {
		t.Fatalf("missing If-Match: status %d", rec.Code)
	}
	if rec := do(t, h, req{method: "DELETE", path: path, headers: map[string]string{"If-Match": `"2"`}}); rec.Code != 412 {
		t.Fatalf("stale: status %d", rec.Code)
	}
	if rec := do(t, h, req{method: "DELETE", path: path, headers: map[string]string{"If-Match": `"1"`}}); rec.Code != 204 {
		t.Fatalf("delete: status %d", rec.Code)
	}
	if rec := do(t, h, req{method: "GET", path: path}); rec.Code != 404 {
		t.Fatalf("get after delete: status %d", rec.Code)
	}
}

func TestListQueryValidation(t *testing.T) {
	h := newTestHandler(t, nil)
	for _, q := range []string{
		"limit=0", "limit=101", "limit=x", "offset=-1", "offset=10001", "status=done", "priority=p0",
		"meeting_id=1", "assignee_id=x", "sort=title", "status=pending&status=completed",
		"meeting_id=" + nilUUID, "assignee_id=" + nilUUID,
		// Unreadable parts must not be dropped silently: the list would look filtered.
		"status=completed;limit=1", "limit=1;", "status=pending&limit=1;offset=0", "status=%zz", "%zz=1",
	} {
		t.Run(q, func(t *testing.T) {
			rec := do(t, h, req{method: "GET", path: "/v1/tasks?" + q})
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rec.Code)
			}
			decodeProblem(t, rec)
		})
	}

	rec := do(t, h, req{method: "GET", path: "/v1/tasks"})
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"items":[],"limit":20,"offset":0,"has_more":false,"next_cursor":null}` {
		t.Fatalf("empty list: %d %s", rec.Code, rec.Body)
	}
	rec = do(t, h, req{method: "GET", path: "/v1/tasks?limit=100&offset=10000&status=pending&priority=low&meeting_id=" + testMeetID})
	if rec.Code != 200 {
		t.Fatalf("boundary values: %d %s", rec.Code, rec.Body)
	}
}

func TestRoutingProblems(t *testing.T) {
	h := newTestHandler(t, nil)
	if rec := do(t, h, req{method: "GET", path: "/nope"}); rec.Code != 404 {
		t.Fatalf("unknown route: %d", rec.Code)
	} else {
		decodeProblem(t, rec)
	}
	rec := do(t, h, req{method: "PUT", path: "/v1/tasks/" + uuid.NewString()})
	if rec.Code != 405 || rec.Header().Get("Allow") == "" {
		t.Fatalf("unsupported method: %d %v", rec.Code, rec.Header())
	}
	decodeProblem(t, rec)
	if rec := do(t, h, req{method: "GET", path: "/v1/tasks/123"}); rec.Code != 400 {
		t.Fatalf("bad id: %d", rec.Code)
	}
}

func TestReadiness(t *testing.T) {
	ok := newTestHandler(t, nil)
	if rec := do(t, ok, req{method: "GET", path: "/health/ready"}); rec.Code != 200 {
		t.Fatalf("ready: %d", rec.Code)
	}
	failing := newTestHandler(t, pingFunc(func(context.Context) error { return errors.New("down") }))
	if rec := do(t, failing, req{method: "GET", path: "/health/ready"}); rec.Code != 503 {
		t.Fatalf("not ready: %d", rec.Code)
	} else if strings.Contains(rec.Body.String(), "down") {
		t.Fatal("readiness leaked internal error detail")
	}
	if rec := do(t, failing, req{method: "GET", path: "/health/live"}); rec.Code != 200 {
		t.Fatalf("live must not depend on DB: %d", rec.Code)
	}
}

// TestReadinessUnreachableDatabase uses a real pgx pool pointed at a closed
// port, so no Docker is required.
func TestReadinessUnreachableDatabase(t *testing.T) {
	pool, err := pgxpool.New(context.Background(), "postgres://u:p@127.0.0.1:1/db?connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	h := newTestHandler(t, pool)
	if rec := do(t, h, req{method: "GET", path: "/health/ready"}); rec.Code != 503 {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
}

func TestRequestIDPropagation(t *testing.T) {
	h := newTestHandler(t, nil)
	rec := do(t, h, req{method: "GET", path: "/health/live", headers: map[string]string{"X-Request-ID": "abc-123"}})
	if rec.Header().Get("X-Request-ID") != "abc-123" {
		t.Fatalf("valid request id not propagated: %v", rec.Header())
	}
	rec = do(t, h, req{method: "GET", path: "/health/live", headers: map[string]string{"X-Request-ID": "bad id\n"}})
	if got := rec.Header().Get("X-Request-ID"); got == "" || strings.ContainsAny(got, " \n") {
		t.Fatalf("unsafe request id not replaced: %q", got)
	}
}

func TestReadinessWhileDraining(t *testing.T) {
	h := newTestHandler(t, nil)
	h.StartDraining()
	rec := do(t, h, req{method: "GET", path: "/health/ready"})
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("ready while draining: status %d", rec.Code)
	}
	decodeProblem(t, rec)
	if rec := do(t, h, req{method: "GET", path: "/health/live"}); rec.Code != http.StatusOK {
		t.Fatalf("live while draining: status %d", rec.Code)
	}
	if rec := do(t, h, req{method: "GET", path: "/v1/tasks"}); rec.Code != http.StatusOK {
		t.Fatalf("in-flight API traffic must still be served while draining: status %d", rec.Code)
	}
}

func TestIdempotentReplayIsMarked(t *testing.T) {
	h := newTestHandler(t, nil)
	r := req{method: "POST", path: "/v1/tasks", body: `{"title":"x"}`, headers: map[string]string{"Idempotency-Key": "key-1"}}
	first := do(t, h, r)
	replay := do(t, h, r)
	if first.Code != http.StatusCreated || replay.Code != http.StatusCreated {
		t.Fatalf("statuses %d, %d", first.Code, replay.Code)
	}
	if got := first.Header().Get(replayedHeader); got != "" {
		t.Fatalf("original response must not be marked as replay, got %q", got)
	}
	if got := replay.Header().Get(replayedHeader); got != "true" {
		t.Fatalf("%s = %q, want true", replayedHeader, got)
	}
	if first.Body.String() != replay.Body.String() || first.Header().Get("ETag") != replay.Header().Get("ETag") ||
		first.Header().Get("Location") != replay.Header().Get("Location") {
		t.Fatal("replay must equal the original response")
	}
}

func TestCacheControlNoStore(t *testing.T) {
	h := newTestHandler(t, nil)
	created := do(t, h, req{method: "POST", path: "/v1/tasks", body: `{"title":"x"}`})
	var tr taskResponse
	_ = json.Unmarshal(created.Body.Bytes(), &tr)
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"create":  created,
		"get":     do(t, h, req{method: "GET", path: "/v1/tasks/" + tr.ID}),
		"list":    do(t, h, req{method: "GET", path: "/v1/tasks"}),
		"problem": do(t, h, req{method: "GET", path: "/v1/tasks/" + uuid.NewString()}),
	} {
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s: Cache-Control = %q, want no-store", name, got)
		}
	}
}

type authFunc func(*http.Request) (uuid.UUID, error)

func (f authFunc) Authenticate(r *http.Request) (uuid.UUID, error) { return f(r) }

// TestCustomAuthenticatorErrors checks that an Authenticator outside the dev
// adapter can signal 401/400 by wrapping the exported sentinel errors.
func TestCustomAuthenticatorErrors(t *testing.T) {
	tests := []struct {
		err    error
		status int
	}{
		{fmt.Errorf("token absent: %w", ErrMissingIdentity), http.StatusUnauthorized},
		{fmt.Errorf("bad claim: %w", ErrInvalidIdentity), http.StatusBadRequest},
		{errors.New("identity provider unavailable"), http.StatusInternalServerError},
	}
	for _, tc := range tests {
		svc := task.NewService(newMemStore(), time.Now, uuid.New)
		h := NewHandler(svc, authFunc(func(*http.Request) (uuid.UUID, error) { return uuid.Nil, tc.err }),
			pingFunc(func(context.Context) error { return nil }), discardLog(), metrics.NewHTTP(prometheus.NewRegistry()))
		rec := do(t, h, req{method: "GET", path: "/v1/tasks"})
		if rec.Code != tc.status {
			t.Errorf("%v: status %d, want %d", tc.err, rec.Code, tc.status)
		}
		if p := decodeProblem(t, rec); strings.Contains(p.Detail, "unavailable") {
			t.Errorf("internal error detail leaked: %q", p.Detail)
		}
	}
}

func TestStatusRecorderSupportsResponseController(t *testing.T) {
	var flushErr error
	h := withObservability(discardLog(), metrics.NewHTTP(prometheus.NewRegistry()), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		flushErr = http.NewResponseController(w).Flush()
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if flushErr != nil || !rec.Flushed {
		t.Fatalf("Flush through statusRecorder: err=%v flushed=%v", flushErr, rec.Flushed)
	}
}

func TestOptionalStringResetsBetweenCalls(t *testing.T) {
	var o optionalString
	if err := o.UnmarshalJSON([]byte(`null`)); err != nil {
		t.Fatal(err)
	}
	if err := o.UnmarshalJSON([]byte(`"new"`)); err != nil {
		t.Fatal(err)
	}
	if !o.Set || o.Null || o.Value != "new" {
		t.Fatalf("state after null then value: %+v", o)
	}
}

func TestDescribeDecodeErrorUnknownField(t *testing.T) {
	tests := map[string]string{
		`json: unknown field "x"`:         `unknown field "x"`,
		`json: some future unknown field`: "request body contains an unknown field",
		`something unrelated went wrong`:  "request body is invalid",
	}
	for in, want := range tests {
		if got := describeDecodeError(errors.New(in)); got != want {
			t.Errorf("describeDecodeError(%q) = %q, want %q", in, got, want)
		}
	}
}
