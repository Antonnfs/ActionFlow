//go:build integration

package integration

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type response struct {
	status int
	header http.Header
	body   []byte
}

func (r response) task(t *testing.T) taskJSON {
	t.Helper()
	var tj taskJSON
	if err := json.Unmarshal(r.body, &tj); err != nil {
		t.Fatalf("decode task: %v (body %s)", err, r.body)
	}
	return tj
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

// call performs a request as workspace ws and fails the test on transport
// errors. Extra headers come in name/value pairs. Use only on the test goroutine.
func (a *app) call(t *testing.T, method, path, ws, body string, headers ...string) response {
	t.Helper()
	r, err := a.do(method, path, ws, body, headers...)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// do is call without *testing.T, safe to use from worker goroutines (which
// must not call t.Fatal); the caller reports errors on the test goroutine.
func (a *app) do(method, path, ws, body string, headers ...string) (response, error) {
	var rdr io.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, a.server.URL+path, rdr)
	if err != nil {
		return response{}, fmt.Errorf("%s %s: %w", method, path, err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if ws != "" {
		req.Header.Set("X-Workspace-ID", ws)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	resp, err := a.server.Client().Do(req)
	if err != nil {
		return response{}, fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return response{}, fmt.Errorf("%s %s: read body: %w", method, path, err)
	}
	return response{status: resp.StatusCode, header: resp.Header, body: b}, nil
}

func (a *app) create(t *testing.T, ws, body string, headers ...string) taskJSON {
	t.Helper()
	r := a.call(t, "POST", "/v1/tasks", ws, body, headers...)
	if r.status != http.StatusCreated {
		t.Fatalf("create: status %d body %s", r.status, r.body)
	}
	return r.task(t)
}

func (a *app) list(t *testing.T, ws, query string) listJSON {
	t.Helper()
	r := a.call(t, "GET", "/v1/tasks?"+query, ws, "")
	if r.status != http.StatusOK {
		t.Fatalf("list %q: status %d body %s", query, r.status, r.body)
	}
	var l listJSON
	if err := json.Unmarshal(r.body, &l); err != nil {
		t.Fatal(err)
	}
	return l
}

func expectStatus(t *testing.T, r response, want int) {
	t.Helper()
	if r.status != want {
		t.Fatalf("status = %d, want %d (body %s)", r.status, want, r.body)
	}
}
