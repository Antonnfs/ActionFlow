//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestTenantIsolation(t *testing.T) {
	a, b := newWorkspace(t), newWorkspace(t)
	meeting := uuid.NewString()

	// B's tasks are created first, so they sort after A's tasks and a cursor
	// positioned inside A's list would still have B rows after it.
	bTasks := []string{
		mustCreate(t, b, `{"title":"Synthetic B task 1"}`).ID,
		mustCreate(t, b, `{"title":"Synthetic B task 2"}`).ID,
	}
	var aTasks []string
	for i := range 3 {
		aTasks = append(aTasks, mustCreate(t, a, fmt.Sprintf(`{"title":"Synthetic A task %d","meeting_id":"%s","source":"ai"}`, i, meeting)).ID)
	}
	target := aTasks[0]
	path := "/v1/tasks/" + target

	expectProblem(t, get(t, path, b), http.StatusNotFound, "not-found", path)
	expectProblem(t, patch(t, target, b, `{"title":"Synthetic hijack"}`, `"1"`), http.StatusNotFound, "not-found", path)
	expectProblem(t, del(t, target, b, `"1"`), http.StatusNotFound, "not-found", path)
	if l := list(t, b, "meeting_id="+meeting); len(l.Items) != 0 {
		t.Fatalf("B lists A's meeting tasks: %+v", l.Items)
	}
	for _, it := range list(t, b, "limit=100").Items {
		if it.WorkspaceID != b || slices.Contains(aTasks, it.ID) {
			t.Fatalf("B's list contains a foreign task: %+v", it)
		}
	}

	// A's task is untouched.
	g := get(t, path, a)
	expectStatus(t, g, http.StatusOK)
	expectHeader(t, g, "ETag", `"1"`)
	if g.task(t).Title != "Synthetic A task 0" {
		t.Fatalf("A's task was modified: %s", g.body)
	}

	// A cursor issued to A, replayed by B, only ever returns B's tasks.
	first := list(t, a, "limit=1")
	if !first.HasMore || first.NextCursor == nil {
		t.Fatalf("A's first page has no cursor: %+v", first)
	}
	foreign := list(t, b, "limit=100&cursor="+url.QueryEscape(*first.NextCursor))
	var got []string
	for _, it := range foreign.Items {
		if it.WorkspaceID != b || slices.Contains(aTasks, it.ID) {
			t.Fatalf("foreign cursor revealed another workspace's task: %+v", it)
		}
		got = append(got, it.ID)
	}
	slices.Sort(got)
	slices.Sort(bTasks)
	if !slices.Equal(got, bTasks) {
		t.Fatalf("B with A's cursor got %v, want its own tasks %v", got, bTasks)
	}
}

func TestPagination(t *testing.T) {
	ws := newWorkspace(t)
	const n = 7
	var tasks []taskJSON
	for i := range n {
		tasks = append(tasks, mustCreate(t, ws, fmt.Sprintf(`{"title":"Synthetic page item %d"}`, i)))
	}
	// Expected order: created_at DESC, id DESC (computed from the responses).
	sort.Slice(tasks, func(i, j int) bool {
		ti, tj := mustTime(t, tasks[i].CreatedAt), mustTime(t, tasks[j].CreatedAt)
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		return tasks[i].ID > tasks[j].ID
	})
	want := make([]string, n)
	for i, tk := range tasks {
		want[i] = tk.ID
	}

	t.Run("offset", func(t *testing.T) {
		var got []string
		for offset := 0; ; offset += 3 {
			l := list(t, ws, fmt.Sprintf("limit=3&offset=%d", offset))
			if l.Limit != 3 || l.Offset != offset {
				t.Fatalf("page echo limit=%d offset=%d, want 3/%d", l.Limit, l.Offset, offset)
			}
			got = append(got, idsOf(l.Items)...)
			last := offset+3 >= n
			if l.HasMore == last || (l.NextCursor == nil) != last {
				t.Fatalf("offset %d: has_more=%v next_cursor=%v, want has_more=%v", offset, l.HasMore, l.NextCursor, !last)
			}
			if last {
				break
			}
		}
		if !slices.Equal(got, want) {
			t.Fatalf("offset walk = %v\nwant %v", got, want)
		}
		if l := list(t, ws, fmt.Sprintf("offset=%d", n)); len(l.Items) != 0 || l.HasMore || l.NextCursor != nil {
			t.Fatalf("page past the end: %+v", l)
		}
	})

	t.Run("cursor", func(t *testing.T) {
		var got []string
		query := "limit=2"
		for pages := 0; ; pages++ {
			if pages > n {
				t.Fatal("cursor walk does not terminate")
			}
			l := list(t, ws, query)
			if l.Offset != 0 {
				t.Fatalf("cursor page offset = %d, want 0", l.Offset)
			}
			got = append(got, idsOf(l.Items)...)
			if !l.HasMore {
				if l.NextCursor != nil {
					t.Fatalf("last page has next_cursor %q", *l.NextCursor)
				}
				break
			}
			if l.NextCursor == nil {
				t.Fatal("has_more without next_cursor")
			}
			// limit may change between pages.
			query = "limit=3&cursor=" + url.QueryEscape(*l.NextCursor)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("cursor walk = %v\nwant %v", got, want)
		}
	})

	t.Run("invalid combinations", func(t *testing.T) {
		l := list(t, ws, "limit=2")
		c := url.QueryEscape(*l.NextCursor)
		expectProblem(t, get(t, "/v1/tasks?offset=0&cursor="+c, ws), http.StatusBadRequest, "bad-request", "/v1/tasks")
		expectProblem(t, get(t, "/v1/tasks?status=pending&cursor="+c, ws), http.StatusBadRequest, "bad-request", "/v1/tasks")
		expectProblem(t, get(t, "/v1/tasks?cursor="+c+"&cursor="+c, ws), http.StatusBadRequest, "bad-request", "/v1/tasks")
	})
}

func idsOf(items []taskJSON) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.ID
	}
	return out
}

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	tm, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		t.Fatal(err)
	}
	return tm
}
