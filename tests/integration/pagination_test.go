//go:build integration

package integration

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
)

// walk follows next_cursor from the first page of query and returns every
// item in order. It fails if has_more and next_cursor disagree.
func (a *app) walk(t *testing.T, ws, query string, between func(page int)) []taskJSON {
	t.Helper()
	var items []taskJSON
	page := a.list(t, ws, query)
	for n := 1; ; n++ {
		items = append(items, page.Items...)
		if page.HasMore != (page.NextCursor != nil) {
			t.Fatalf("page %d: has_more=%v but next_cursor=%v", n, page.HasMore, page.NextCursor)
		}
		if page.NextCursor == nil {
			return items
		}
		if n > 100 {
			t.Fatal("cursor pagination does not terminate")
		}
		if between != nil {
			between(n)
		}
		page = a.list(t, ws, query+"&cursor="+url.QueryEscape(*page.NextCursor))
		if page.Offset != 0 {
			t.Fatalf("cursor page reports offset %d, want 0", page.Offset)
		}
	}
}

func TestCursorPaginationWalksEveryTaskOnce(t *testing.T) {
	a := startApp(t)
	ws := newWorkspace(t)
	for i := 0; i < 7; i++ {
		a.create(t, ws, `{"title":"task `+itoa(i)+`"}`)
	}
	want := ids(a.list(t, ws, "limit=100").Items)

	got := ids(a.walk(t, ws, "limit=3", nil))
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("cursor walk:\n got %v\nwant %v", got, want)
	}
	// An exact multiple of the limit still ends with next_cursor = null.
	if last := a.list(t, ws, "limit=7"); last.HasMore || last.NextCursor != nil {
		t.Fatalf("full page must not offer a next cursor: %+v", last)
	}
}

// TestCursorPaginationIsStableUnderInserts shows the offset drift that cursor
// mode fixes: a task created between page requests shifts offset pages
// (an older task is returned twice) but not cursor pages.
func TestCursorPaginationIsStableUnderInserts(t *testing.T) {
	a := startApp(t)
	ws := newWorkspace(t)
	for i := 0; i < 6; i++ {
		a.create(t, ws, `{"title":"old `+itoa(i)+`"}`)
	}
	older := ids(a.list(t, ws, "").Items)

	var inserted []string
	got := ids(a.walk(t, ws, "limit=2", func(int) {
		inserted = append(inserted, a.create(t, ws, `{"title":"new"}`).ID)
	}))
	if strings.Join(got, ",") != strings.Join(older, ",") {
		t.Fatalf("cursor walk under inserts:\n got %v\nwant %v (inserted %v)", got, older, inserted)
	}

	// Offset mode under the same kind of insert repeats an item (documented drift).
	first := a.list(t, ws, "limit=2&offset=0")
	a.create(t, ws, `{"title":"newer"}`)
	second := a.list(t, ws, "limit=2&offset=2")
	if !slices.Contains(ids(second.Items), first.Items[1].ID) {
		t.Fatalf("expected offset drift to repeat %s; pages %v then %v", first.Items[1].ID, ids(first.Items), ids(second.Items))
	}
}

func TestCursorPaginationWithFilters(t *testing.T) {
	a := startApp(t)
	ws := newWorkspace(t)
	for i := 0; i < 5; i++ {
		a.create(t, ws, `{"title":"high `+itoa(i)+`","priority":"high"}`)
		a.create(t, ws, `{"title":"low `+itoa(i)+`","priority":"low"}`)
	}
	want := ids(a.list(t, ws, "priority=high").Items)
	if len(want) != 5 {
		t.Fatalf("setup: %d high tasks", len(want))
	}
	if got := ids(a.walk(t, ws, "priority=high&limit=2", nil)); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("filtered cursor walk:\n got %v\nwant %v", got, want)
	}

	cursor := *a.list(t, ws, "priority=high&limit=2").NextCursor
	for _, query := range []string{
		"priority=low&cursor=" + url.QueryEscape(cursor),
		"cursor=" + url.QueryEscape(cursor),
		"priority=high&offset=2&cursor=" + url.QueryEscape(cursor),
	} {
		expectStatus(t, a.call(t, "GET", "/v1/tasks?"+query, ws, ""), http.StatusBadRequest)
	}
}

// TestCursorIsWorkspaceScoped replays workspace A's cursor as workspace B:
// the cursor only carries a position, so B sees only its own tasks.
func TestCursorIsWorkspaceScoped(t *testing.T) {
	a := startApp(t)
	wsA, wsB := newWorkspace(t), newWorkspace(t)
	for i := 0; i < 4; i++ {
		a.create(t, wsB, `{"title":"b `+itoa(i)+`"}`)
	}
	for i := 0; i < 4; i++ {
		a.create(t, wsA, `{"title":"a `+itoa(i)+`"}`)
	}
	cursorA := a.list(t, wsA, "limit=1").NextCursor
	if cursorA == nil {
		t.Fatal("expected a next cursor for workspace A")
	}
	page := a.list(t, wsB, "limit=100&cursor="+url.QueryEscape(*cursorA))
	if len(page.Items) != 4 {
		t.Fatalf("workspace B with A's cursor: %d items, want its own 4", len(page.Items))
	}
	for _, it := range page.Items {
		if it.WorkspaceID != wsB {
			t.Fatalf("foreign task leaked through a cursor: %+v", it)
		}
	}
}
