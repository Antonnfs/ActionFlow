//go:build e2e

package e2e

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// TestErrorContract checks the problem+json contract of each documented error
// over the wire, against the deployed binary.
func TestErrorContract(t *testing.T) {
	ws := newWorkspace(t)
	existing := mustCreate(t, ws, `{"title":"Synthetic error-contract target"}`)
	taskPath := "/v1/tasks/" + existing.ID
	const nilUUID = "00000000-0000-0000-0000-000000000000"
	tooLarge := `{"title":"x","description":"` + strings.Repeat("a", 70<<10) + `"}`

	cases := []struct {
		name     string
		r        req
		status   int
		slug     string
		instance string
		allow    string // expected Allow header for 405
	}{
		{"missing identity", req{Method: "GET", URL: api("/v1/tasks")}, 401, "unauthenticated", "/v1/tasks", ""},
		{"missing identity on create", req{Method: "POST", URL: api("/v1/tasks"), Body: `{"title":"x"}`}, 401, "unauthenticated", "/v1/tasks", ""},
		{"malformed workspace", req{Method: "GET", URL: api("/v1/tasks"), Workspace: "not-a-uuid"}, 400, "bad-request", "/v1/tasks", ""},
		{"nil workspace", req{Method: "GET", URL: api("/v1/tasks"), Workspace: nilUUID}, 400, "bad-request", "/v1/tasks", ""},
		{"malformed task id", req{Method: "GET", URL: api("/v1/tasks/not-a-uuid"), Workspace: ws}, 400, "bad-request", "/v1/tasks/not-a-uuid", ""},
		{"nil task id", req{Method: "GET", URL: api("/v1/tasks/" + nilUUID), Workspace: ws}, 400, "bad-request", "/v1/tasks/" + nilUUID, ""},
		{"unknown task", req{Method: "GET", URL: api("/v1/tasks/" + uuid.NewString()), Workspace: ws}, 404, "not-found", "", ""},
		{"unsupported media type", req{Method: "POST", URL: api("/v1/tasks"), Workspace: ws, Body: `{"title":"x"}`, ContentType: "text/plain"}, 415, "unsupported-media-type", "/v1/tasks", ""},
		{"body over 64 KiB", req{Method: "POST", URL: api("/v1/tasks"), Workspace: ws, Body: tooLarge}, 413, "payload-too-large", "/v1/tasks", ""},
		{"malformed JSON", req{Method: "POST", URL: api("/v1/tasks"), Workspace: ws, Body: `{"title":`}, 400, "bad-request", "/v1/tasks", ""},
		{"unknown field", req{Method: "POST", URL: api("/v1/tasks"), Workspace: ws, Body: `{"title":"x","status":"completed"}`}, 400, "bad-request", "/v1/tasks", ""},
		{"trailing JSON", req{Method: "POST", URL: api("/v1/tasks"), Workspace: ws, Body: `{"title":"x"} {"title":"y"}`}, 400, "bad-request", "/v1/tasks", ""},
		{"duplicate field", req{Method: "POST", URL: api("/v1/tasks"), Workspace: ws, Body: `{"title":"x","title":"y"}`}, 400, "bad-request", "/v1/tasks", ""},
		{"wrong JSON type", req{Method: "POST", URL: api("/v1/tasks"), Workspace: ws, Body: `{"title":42}`}, 400, "bad-request", "/v1/tasks", ""},
		{"invalid Idempotency-Key", req{Method: "POST", URL: api("/v1/tasks"), Workspace: ws, Body: `{"title":"x"}`, Headers: []string{"Idempotency-Key", "has space"}}, 400, "bad-request", "/v1/tasks", ""},
		{"immutable field on PATCH", req{Method: "PATCH", URL: api(taskPath), Workspace: ws, Body: `{"source":"ai"}`, Headers: []string{"If-Match", `"1"`}}, 400, "bad-request", taskPath, ""},
		{"missing If-Match", req{Method: "PATCH", URL: api(taskPath), Workspace: ws, Body: `{"title":"x"}`}, 428, "precondition-required", taskPath, ""},
		{"missing If-Match on DELETE", req{Method: "DELETE", URL: api(taskPath), Workspace: ws}, 428, "precondition-required", taskPath, ""},
		{"weak If-Match", req{Method: "PATCH", URL: api(taskPath), Workspace: ws, Body: `{"title":"x"}`, Headers: []string{"If-Match", `W/"1"`}}, 400, "bad-request", taskPath, ""},
		{"wildcard If-Match", req{Method: "PATCH", URL: api(taskPath), Workspace: ws, Body: `{"title":"x"}`, Headers: []string{"If-Match", "*"}}, 400, "bad-request", taskPath, ""},
		{"multiple If-Match tags", req{Method: "DELETE", URL: api(taskPath), Workspace: ws, Headers: []string{"If-Match", `"1", "2"`}}, 400, "bad-request", taskPath, ""},
		{"empty PATCH", req{Method: "PATCH", URL: api(taskPath), Workspace: ws, Body: `{}`, Headers: []string{"If-Match", `"1"`}}, 422, "validation-error", taskPath, ""},
		{"unknown query parameter", req{Method: "GET", URL: api("/v1/tasks?colour=red"), Workspace: ws}, 400, "bad-request", "/v1/tasks", ""},
		{"limit out of range", req{Method: "GET", URL: api("/v1/tasks?limit=101"), Workspace: ws}, 400, "bad-request", "/v1/tasks", ""},
		{"semicolon as query separator", req{Method: "GET", URL: api("/v1/tasks?status=completed;limit=1"), Workspace: ws}, 400, "bad-request", "/v1/tasks", ""},
		{"malformed cursor", req{Method: "GET", URL: api("/v1/tasks?cursor=not-a-cursor"), Workspace: ws}, 400, "bad-request", "/v1/tasks", ""},
		{"405 on collection", req{Method: "DELETE", URL: api("/v1/tasks"), Workspace: ws}, 405, "method-not-allowed", "/v1/tasks", "GET, HEAD, POST"},
		{"405 on item", req{Method: "PUT", URL: api(taskPath), Workspace: ws, Body: `{"title":"x"}`}, 405, "method-not-allowed", taskPath, "GET, HEAD, PATCH, DELETE"},
		{"unknown route", req{Method: "GET", URL: api("/v2/tasks"), Workspace: ws}, 404, "not-found", "/v2/tasks", ""},
		{"metrics not on API port", req{Method: "GET", URL: api("/metrics")}, 404, "not-found", "/metrics", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := call(t, tc.r)
			instance := tc.instance
			if instance == "" {
				instance = strings.TrimPrefix(tc.r.URL, baseURL)
			}
			expectProblem(t, r, tc.status, tc.slug, instance)
			if tc.allow != "" {
				expectHeader(t, r, "Allow", tc.allow)
			}
		})
	}

	t.Run("422 field pointers", func(t *testing.T) {
		// Value-format errors (UUID, enum, timestamp) are reported together;
		// the title rule is checked in a separate request because the service
		// validates it only once the values are well-formed (observed behaviour).
		r := create(t, ws, `{"title":"x","priority":"urgent","source":"robot","meeting_id":"not-a-uuid","assignee_id":"`+
			nilUUID+`","due_at":"tomorrow"}`)
		p := expectProblem(t, r, http.StatusUnprocessableEntity, "validation-error", "/v1/tasks")
		var pointers []string
		for _, e := range p.Errors {
			if e.Detail == "" {
				t.Errorf("field error without detail: %+v", e)
			}
			pointers = append(pointers, e.Pointer)
		}
		slices.Sort(pointers)
		want := []string{"/assignee_id", "/due_at", "/meeting_id", "/priority", "/source"}
		if !slices.Equal(pointers, want) {
			t.Fatalf("pointers = %v, want %v (body %s)", pointers, want, r.body)
		}
		for _, title := range []string{"   ", strings.Repeat("é", 201)} {
			p := expectProblem(t, create(t, ws, `{"title":"`+title+`"}`), http.StatusUnprocessableEntity, "validation-error", "/v1/tasks")
			if len(p.Errors) != 1 || p.Errors[0].Pointer != "/title" {
				t.Fatalf("title %q: errors = %+v, want one /title error", title, p.Errors)
			}
		}
	})

	t.Run("422 ai without meeting and null required fields", func(t *testing.T) {
		p := expectProblem(t, create(t, ws, `{"title":"x","source":"ai"}`), 422, "validation-error", "/v1/tasks")
		if len(p.Errors) != 1 || p.Errors[0].Pointer != "/meeting_id" {
			t.Fatalf("errors = %+v, want one /meeting_id error", p.Errors)
		}
		p = expectProblem(t, patch(t, existing.ID, ws, `{"title":null,"status":null}`, `"1"`), 422, "validation-error", taskPath)
		var pointers []string
		for _, e := range p.Errors {
			pointers = append(pointers, e.Pointer)
		}
		slices.Sort(pointers)
		if !slices.Equal(pointers, []string{"/status", "/title"}) {
			t.Fatalf("pointers = %v, want [/status /title]", pointers)
		}
	})

	t.Run("rejected requests changed nothing", func(t *testing.T) {
		g := get(t, taskPath, ws)
		expectStatus(t, g, http.StatusOK)
		expectHeader(t, g, "ETag", `"1"`)
		if l := list(t, ws, ""); len(l.Items) != 1 {
			t.Fatalf("workspace has %d tasks after rejected requests, want 1", len(l.Items))
		}
	})
}
