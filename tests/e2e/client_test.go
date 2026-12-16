//go:build e2e

package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

var httpClient = &http.Client{Timeout: 20 * time.Second}

type response struct {
	status int
	header http.Header
	body   []byte
}

type taskJSON struct {
	ID          string  `json:"id"`
	WorkspaceID string  `json:"workspace_id"`
	MeetingID   *string `json:"meeting_id"`
	Title       string  `json:"title"`
	Description *string `json:"description"`
	AssigneeID  *string `json:"assignee_id"`
	Status      string  `json:"status"`
	Priority    string  `json:"priority"`
	Source      string  `json:"source"`
	DueAt       *string `json:"due_at"`
	Version     int     `json:"version"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

type listJSON struct {
	Items      []taskJSON `json:"items"`
	Limit      int        `json:"limit"`
	Offset     int        `json:"offset"`
	HasMore    bool       `json:"has_more"`
	NextCursor *string    `json:"next_cursor"`
}

type problemJSON struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Detail    string `json:"detail"`
	Instance  string `json:"instance"`
	RequestID string `json:"request_id"`
	Errors    []struct {
		Pointer string `json:"pointer"`
		Detail  string `json:"detail"`
	} `json:"errors"`
}

// req describes one HTTP request. Body is sent with Content-Type
// application/json unless ContentType is set; headers are name/value pairs.
type req struct {
	Method      string
	URL         string // absolute; use api() or metricsPath() to build it
	Workspace   string
	Body        string
	ContentType string
	Headers     []string
}

func api(path string) string { return baseURL + path }

// do performs r without *testing.T, so worker goroutines can use it (they
// must not call t.Fatal); callers report errors on the test goroutine.
func do(r req) (response, error) {
	var body io.Reader
	if r.Body != "" {
		body = strings.NewReader(r.Body)
	}
	hr, err := http.NewRequest(r.Method, r.URL, body)
	if err != nil {
		return response{}, fmt.Errorf("%s %s: %w", r.Method, r.URL, err)
	}
	if r.Body != "" {
		ct := r.ContentType
		if ct == "" {
			ct = "application/json"
		}
		hr.Header.Set("Content-Type", ct)
	}
	if r.Workspace != "" {
		hr.Header.Set("X-Workspace-ID", r.Workspace)
	}
	for i := 0; i+1 < len(r.Headers); i += 2 {
		hr.Header.Set(r.Headers[i], r.Headers[i+1])
	}
	resp, err := httpClient.Do(hr)
	if err != nil {
		return response{}, fmt.Errorf("%s %s: %w", r.Method, r.URL, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return response{}, fmt.Errorf("%s %s: read body: %w", r.Method, r.URL, err)
	}
	return response{status: resp.StatusCode, header: resp.Header, body: b}, nil
}

// call is do for the test goroutine: transport errors fail the test.
func call(t *testing.T, r req) response {
	t.Helper()
	resp, err := do(r)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func get(t *testing.T, path, ws string) response {
	t.Helper()
	return call(t, req{Method: http.MethodGet, URL: api(path), Workspace: ws})
}

func create(t *testing.T, ws, body string, headers ...string) response {
	t.Helper()
	return call(t, req{Method: http.MethodPost, URL: api("/v1/tasks"), Workspace: ws, Body: body, Headers: headers})
}

func patch(t *testing.T, id, ws, body, ifMatch string) response {
	t.Helper()
	var h []string
	if ifMatch != "" {
		h = []string{"If-Match", ifMatch}
	}
	return call(t, req{Method: http.MethodPatch, URL: api("/v1/tasks/" + id), Workspace: ws, Body: body, Headers: h})
}

func del(t *testing.T, id, ws, ifMatch string) response {
	t.Helper()
	return call(t, req{Method: http.MethodDelete, URL: api("/v1/tasks/" + id), Workspace: ws, Headers: []string{"If-Match", ifMatch}})
}

func list(t *testing.T, ws, query string) listJSON {
	t.Helper()
	r := get(t, "/v1/tasks?"+query, ws)
	expectStatus(t, r, http.StatusOK)
	var l listJSON
	decode(t, r, &l)
	return l
}

func mustCreate(t *testing.T, ws, body string, headers ...string) taskJSON {
	t.Helper()
	r := create(t, ws, body, headers...)
	expectStatus(t, r, http.StatusCreated)
	return r.task(t)
}

func (r response) task(t *testing.T) taskJSON {
	t.Helper()
	var tj taskJSON
	decode(t, r, &tj)
	return tj
}

func (r response) problem(t *testing.T) problemJSON {
	t.Helper()
	var p problemJSON
	decode(t, r, &p)
	return p
}

func decode(t *testing.T, r response, v any) {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(r.body))
	dec.DisallowUnknownFields() // the documented schemas have additionalProperties: false
	if err := dec.Decode(v); err != nil {
		t.Fatalf("decode %T: %v (body %s)", v, err, r.body)
	}
}

func expectStatus(t *testing.T, r response, want int) {
	t.Helper()
	if r.status != want {
		t.Fatalf("status = %d, want %d (body %s)", r.status, want, r.body)
	}
}

func expectHeader(t *testing.T, r response, name, want string) {
	t.Helper()
	if got := r.header.Get(name); got != want {
		t.Fatalf("%s = %q, want %q", name, got, want)
	}
}

// expectProblem checks the RFC 9457 contract of an error response: status,
// media type, problem type slug, the documented members, request ID
// correlation and the absence of internal details.
func expectProblem(t *testing.T, r response, status int, slug, instance string) problemJSON {
	t.Helper()
	expectStatus(t, r, status)
	if ct := r.header.Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("Content-Type = %q, want application/problem+json", ct)
	}
	expectHeader(t, r, "Cache-Control", "no-store")
	p := r.problem(t)
	if p.Type != "urn:actionflow:problem:"+slug || p.Status != status || p.Title != http.StatusText(status) ||
		p.Instance != instance || p.RequestID == "" || p.RequestID != r.header.Get("X-Request-ID") {
		t.Fatalf("problem = %+v (X-Request-ID %q), want type %s, status %d, instance %s",
			p, r.header.Get("X-Request-ID"), slug, status, instance)
	}
	expectNoInternals(t, r.body)
	return p
}

// internalMarkers would indicate a leaked database or runtime error.
var internalMarkers = []string{"SQLSTATE", "pgx", "postgres", "pq:", "sql:", "SELECT", "INSERT", "UPDATE ",
	"duplicate key", "violates", "goroutine", "panic", "runtime error", ".go:"}

func expectNoInternals(t *testing.T, body []byte) {
	t.Helper()
	for _, m := range internalMarkers {
		if bytes.Contains(body, []byte(m)) {
			t.Fatalf("response leaks internal detail %q: %s", m, body)
		}
	}
}
