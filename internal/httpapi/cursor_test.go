package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"actionflow/internal/task"
)

func rawCursor(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func TestCursorRoundTrip(t *testing.T) {
	status := task.StatusPending
	meeting := uuid.MustParse(testMeetID)
	f := task.ListFilter{Status: &status, MeetingID: &meeting}
	pos := task.Position{CreatedAt: time.Date(2026, 3, 1, 12, 0, 0, 123456000, time.UTC), ID: uuid.New()}

	c := encodeCursor(pos, f)
	if len(c) > maxCursorBytes || strings.ContainsAny(c, "=+/") {
		t.Fatalf("cursor %q is not compact unpadded base64url", c)
	}
	got, prob := decodeCursor(c, f)
	if prob != nil || !got.CreatedAt.Equal(pos.CreatedAt) || got.ID != pos.ID {
		t.Fatalf("round trip: got %+v, problem %+v", got, prob)
	}
	// limit and offset are not part of the fingerprint.
	if _, prob := decodeCursor(c, task.ListFilter{Status: &status, MeetingID: &meeting, Limit: 7}); prob != nil {
		t.Fatalf("limit must not affect the cursor: %+v", prob)
	}
}

func TestListCursorValidation(t *testing.T) {
	h := newTestHandler(t, nil)
	noFilter := filterFingerprint(task.ListFilter{})
	valid := encodeCursor(task.Position{CreatedAt: time.Now(), ID: uuid.New()}, task.ListFilter{})
	tok := func(mutate func(*cursorToken)) string {
		ct := cursorToken{V: cursorVersion, CreatedAt: "2026-03-01T12:00:00Z", ID: uuid.NewString(), Filter: noFilter}
		mutate(&ct)
		return rawCursor(t, ct)
	}

	tests := map[string]string{
		"cursor with offset":         "cursor=" + valid + "&offset=0",
		"empty cursor":               "cursor=",
		"repeated cursor":            "cursor=" + valid + "&cursor=" + valid,
		"oversized":                  "cursor=" + strings.Repeat("A", maxCursorBytes+1),
		"not base64url":              "cursor=" + url.QueryEscape("@@@"),
		"padded base64":              "cursor=" + url.QueryEscape(base64.URLEncoding.EncodeToString([]byte(`{"v":1}`))),
		"not json":                   "cursor=" + base64.RawURLEncoding.EncodeToString([]byte("hello")),
		"json array":                 "cursor=" + rawCursor(t, []int{1}),
		"trailing json":              "cursor=" + base64.RawURLEncoding.EncodeToString([]byte(`{"v":1} {}`)),
		"unknown field":              "cursor=" + rawCursor(t, map[string]any{"v": 1, "x": 1}),
		"wrong version":              "cursor=" + tok(func(c *cursorToken) { c.V = 2 }),
		"missing version":            "cursor=" + tok(func(c *cursorToken) { c.V = 0 }),
		"bad uuid":                   "cursor=" + tok(func(c *cursorToken) { c.ID = "123" }),
		"nil uuid":                   "cursor=" + tok(func(c *cursorToken) { c.ID = nilUUID }),
		"bad timestamp":              "cursor=" + tok(func(c *cursorToken) { c.CreatedAt = "yesterday" }),
		"filter mismatch":            "status=pending&cursor=" + valid,
		"filter dropped":             "cursor=" + encodeCursor(task.Position{CreatedAt: time.Now(), ID: uuid.New()}, task.ListFilter{Priority: ptrTo(task.PriorityHigh)}),
		"tampered filter":            "cursor=" + tok(func(c *cursorToken) { c.Filter = "x" }),
		"invalid filter with cursor": "status=done&cursor=" + valid,
	}
	for name, query := range tests {
		t.Run(name, func(t *testing.T) {
			rec := do(t, h, req{method: "GET", path: "/v1/tasks?" + query})
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400 (body %s)", rec.Code, rec.Body)
			}
			decodeProblem(t, rec)
		})
	}

	if rec := do(t, h, req{method: "GET", path: "/v1/tasks?cursor=" + valid}); rec.Code != http.StatusOK {
		t.Fatalf("valid cursor: status %d body %s", rec.Code, rec.Body)
	}
}

func ptrTo[T any](v T) *T { return &v }

func TestListFollowsNextCursor(t *testing.T) {
	h := newTestHandler(t, nil)
	for i := 0; i < 5; i++ {
		createTask(t, h, `{"title":"t`+string(rune('a'+i))+`","priority":"high"}`)
	}
	createTask(t, h, `{"title":"low"}`)

	list := func(query string) listResponse {
		t.Helper()
		rec := do(t, h, req{method: "GET", path: "/v1/tasks?" + query})
		if rec.Code != http.StatusOK {
			t.Fatalf("list %q: %d %s", query, rec.Code, rec.Body)
		}
		var l listResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &l); err != nil {
			t.Fatal(err)
		}
		return l
	}
	all := list("priority=high")
	if len(all.Items) != 5 || all.HasMore || all.NextCursor != nil {
		t.Fatalf("full list: %+v", all)
	}

	// Start in offset mode, then follow next_cursor.
	var got []string
	page := list("priority=high&limit=2&offset=0")
	for pages := 1; ; pages++ {
		for _, it := range page.Items {
			got = append(got, it.ID)
		}
		if page.HasMore != (page.NextCursor != nil) {
			t.Fatalf("has_more %v but next_cursor %v", page.HasMore, page.NextCursor)
		}
		if page.NextCursor == nil {
			break
		}
		if pages > 5 {
			t.Fatal("pagination does not terminate")
		}
		page = list("priority=high&limit=2&cursor=" + *page.NextCursor)
		if page.Offset != 0 || page.Limit != 2 {
			t.Fatalf("cursor page limit/offset: %+v", page)
		}
	}
	want := make([]string, len(all.Items))
	for i, it := range all.Items {
		want[i] = it.ID
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("cursor walk:\n got %v\nwant %v", got, want)
	}
}
