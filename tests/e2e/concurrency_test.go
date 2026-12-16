//go:build e2e

package e2e

import (
	"bytes"
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"
)

const workers = 12

// parallel runs fn(i) for i in [0, workers) after a common start barrier and
// returns the responses and transport errors. Workers never touch *testing.T.
func parallel(fn func(i int) req) ([]response, []error) {
	resps := make([]response, workers)
	errs := make([]error, workers)
	var ready, done sync.WaitGroup
	start := make(chan struct{})
	ready.Add(workers)
	done.Add(workers)
	for i := range workers {
		go func() {
			defer done.Done()
			r := fn(i)
			ready.Done()
			<-start
			resps[i], errs[i] = do(r)
		}()
	}
	ready.Wait()
	close(start)
	done.Wait()
	return resps, errs
}

func failOnErrors(t *testing.T, errs []error) {
	t.Helper()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("worker %d: %v", i, err)
		}
	}
}

func TestConcurrentPatchesWithSameETag(t *testing.T) {
	ws := newWorkspace(t)
	created := mustCreate(t, ws, `{"title":"Synthetic contended task"}`)

	resps, errs := parallel(func(i int) req {
		return req{Method: http.MethodPatch, URL: api("/v1/tasks/" + created.ID), Workspace: ws,
			Body: fmt.Sprintf(`{"title":"Synthetic writer %d"}`, i), Headers: []string{"If-Match", `"1"`}}
	})
	failOnErrors(t, errs)
	var ok, stale int
	var winner taskJSON
	for _, r := range resps {
		switch r.status {
		case http.StatusOK:
			ok++
			winner = r.task(t)
		case http.StatusPreconditionFailed:
			stale++
			expectProblem(t, r, http.StatusPreconditionFailed, "stale-version", "/v1/tasks/"+created.ID)
		default:
			t.Fatalf("unexpected status %d: %s", r.status, r.body)
		}
	}
	if ok != 1 || stale != workers-1 {
		t.Fatalf("got %d × 200 and %d × 412, want 1 and %d", ok, stale, workers-1)
	}
	g := get(t, "/v1/tasks/"+created.ID, ws)
	expectStatus(t, g, http.StatusOK)
	expectHeader(t, g, "ETag", `"2"`)
	if got := g.task(t); got.Version != 2 || got.Title != winner.Title {
		t.Fatalf("final task %s does not match the single winner %q", g.body, winner.Title)
	}
	if db != nil {
		if n := countEvents(t, ws, "TaskUpdated"); n != 1 {
			t.Fatalf("%d TaskUpdated events, want 1", n)
		}
	}
}

func TestConcurrentKeyedCreates(t *testing.T) {
	ws := newWorkspace(t)
	key := "e2e-race-" + uuid.NewString()
	body := `{"title":"Synthetic racing create","meeting_id":"` + uuid.NewString() + `","source":"ai"}`

	resps, errs := parallel(func(int) req {
		return req{Method: http.MethodPost, URL: api("/v1/tasks"), Workspace: ws, Body: body,
			Headers: []string{"Idempotency-Key", key}}
	})
	failOnErrors(t, errs)
	var originals int
	for i, r := range resps {
		expectStatus(t, r, http.StatusCreated)
		if r.header.Get("Idempotent-Replayed") == "" {
			originals++
		}
		if !bytes.Equal(r.body, resps[0].body) || r.header.Get("Location") != resps[0].header.Get("Location") ||
			r.header.Get("ETag") != `"1"` {
			t.Fatalf("response %d differs:\n got %s %v\nwant %s %v", i, r.body, r.header, resps[0].body, resps[0].header)
		}
	}
	if originals != 1 {
		t.Fatalf("%d responses without Idempotent-Replayed, want exactly 1", originals)
	}
	if l := list(t, ws, ""); len(l.Items) != 1 {
		t.Fatalf("%d tasks created, want 1", len(l.Items))
	}
	if db != nil {
		if n := countEvents(t, ws, "TaskCreated"); n != 1 {
			t.Fatalf("%d TaskCreated events, want 1", n)
		}
	}
}
