package demoevents

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

const (
	testWorkspace = "11111111-1111-4111-8111-111111111111"
	testTask      = "22222222-2222-4222-8222-222222222222"
)

type fakeReader struct {
	events             []Event
	err                error
	workspaceID, tasks uuid.UUID
	calls              int
}

func (f *fakeReader) ListByTask(_ context.Context, workspaceID, taskID uuid.UUID) ([]Event, error) {
	f.calls++
	f.workspaceID, f.tasks = workspaceID, taskID
	return f.events, f.err
}

func do(t *testing.T, reader Reader, method, target string, workspaces ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	for _, ws := range workspaces {
		req.Header.Add(workspaceHeader, ws)
	}
	rec := httptest.NewRecorder()
	NewHandler(reader, slog.New(slog.NewTextHandler(io.Discard, nil))).ServeHTTP(rec, req)
	return rec
}

func TestListReturnsEventsOfTheWorkspace(t *testing.T) {
	reader := &fakeReader{events: []Event{
		{ID: uuid.New(), TaskID: uuid.MustParse(testTask), Type: "TaskCreated", Version: 1, OccurredAt: time.Unix(0, 0)},
		{ID: uuid.New(), TaskID: uuid.MustParse(testTask), Type: "TaskUpdated", Version: 2, OccurredAt: time.Unix(1, 0), Fields: []string{"status"}},
	}}
	rec := do(t, reader, http.MethodGet, "/demo/events?task_id="+testTask, testWorkspace)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	if reader.workspaceID.String() != testWorkspace || reader.tasks.String() != testTask {
		t.Errorf("reader called with %s, %s", reader.workspaceID, reader.tasks)
	}
	var body struct{ Items []eventResponse }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Items) != 2 || body.Items[0].Fields == nil || body.Items[1].Fields[0] != "status" {
		t.Errorf("items = %+v", body.Items)
	}
}

func TestListRejectsBadInputWithoutReading(t *testing.T) {
	valid := "/demo/events?task_id=" + testTask
	tests := map[string]struct {
		target     string
		workspaces []string
		want       int
	}{
		"no workspace":        {valid, nil, http.StatusUnauthorized},
		"malformed workspace": {valid, []string{"x"}, http.StatusBadRequest},
		"nil workspace":       {valid, []string{uuid.Nil.String()}, http.StatusBadRequest},
		"two workspaces":      {valid, []string{testWorkspace, testWorkspace}, http.StatusBadRequest},
		"no task":             {"/demo/events", []string{testWorkspace}, http.StatusBadRequest},
		"malformed task":      {"/demo/events?task_id=1%27--", []string{testWorkspace}, http.StatusBadRequest},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			reader := &fakeReader{}
			rec := do(t, reader, http.MethodGet, tt.target, tt.workspaces...)
			if rec.Code != tt.want || reader.calls != 0 {
				t.Errorf("status = %d (want %d), reader calls = %d", rec.Code, tt.want, reader.calls)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
				t.Errorf("content type = %q", ct)
			}
		})
	}
}

func TestListHidesInternalErrors(t *testing.T) {
	rec := do(t, &fakeReader{err: errors.New("secret detail")}, http.MethodGet, "/demo/events?task_id="+testTask, testWorkspace)
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "secret") {
		t.Errorf("status = %d, body %s", rec.Code, rec.Body)
	}
}

func TestOnlyReadsAreServed(t *testing.T) {
	for _, method := range []string{http.MethodPost, http.MethodPatch, http.MethodDelete} {
		if rec := do(t, &fakeReader{}, method, "/demo/events?task_id="+testTask, testWorkspace); rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: status = %d", method, rec.Code)
		}
	}
}
