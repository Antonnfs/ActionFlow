package task

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

var (
	testNow = time.Date(2026, 3, 1, 10, 0, 0, 123456789, time.UTC)
	wsID    = uuid.MustParse("00000000-0000-4000-8000-000000000001")
	taskID  = uuid.MustParse("00000000-0000-4000-8000-000000000002")
	meetID  = uuid.MustParse("00000000-0000-4000-8000-000000000003")
)

func ptr[T any](v T) *T { return &v }

func TestStatusTransitions(t *testing.T) {
	all := []Status{StatusPending, StatusInProgress, StatusCompleted, StatusCancelled}
	allowed := map[[2]Status]bool{
		{StatusPending, StatusPending}:       true,
		{StatusPending, StatusInProgress}:    true,
		{StatusPending, StatusCompleted}:     true,
		{StatusPending, StatusCancelled}:     true,
		{StatusInProgress, StatusInProgress}: true,
		{StatusInProgress, StatusCompleted}:  true,
		{StatusInProgress, StatusCancelled}:  true,
		{StatusCompleted, StatusCompleted}:   true,
		{StatusCancelled, StatusCancelled}:   true,
	}
	for _, from := range all {
		for _, to := range all {
			want := allowed[[2]Status{from, to}]
			t.Run(string(from)+"->"+string(to), func(t *testing.T) {
				if got := from.CanTransitionTo(to); got != want {
					t.Fatalf("CanTransitionTo = %v, want %v", got, want)
				}
				task := Task{Status: from, Version: 1}
				_, err := task.Apply(Patch{Status: ptr(to)}, testNow)
				var terr *TransitionError
				if want && err != nil {
					t.Fatalf("Apply: unexpected error %v", err)
				}
				if !want && !errors.As(err, &terr) {
					t.Fatalf("Apply: want TransitionError, got %v", err)
				}
			})
		}
	}
}

func TestNewDefaultsAndNormalization(t *testing.T) {
	local := time.FixedZone("UTC+2", 2*3600)
	due := time.Date(2026, 1, 1, 2, 0, 0, 999, local)
	got, err := New(taskID, wsID, CreateParams{Title: "  Send recap  ", DueAt: &due}, testNow)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if got.Title != "Send recap" || got.Status != StatusPending || got.Priority != PriorityNormal ||
		got.Source != SourceManual || got.Version != 1 {
		t.Fatalf("unexpected defaults: %+v", got)
	}
	if got.CreatedAt != testNow.Truncate(time.Microsecond) || got.CreatedAt != got.UpdatedAt {
		t.Fatalf("timestamps not normalized: %v %v", got.CreatedAt, got.UpdatedAt)
	}
	wantDue := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if !got.DueAt.Equal(wantDue) || got.DueAt.Location() != time.UTC {
		t.Fatalf("due_at = %v, want %v in UTC", got.DueAt, wantDue)
	}
}

func TestNewValidation(t *testing.T) {
	tests := []struct {
		name   string
		params CreateParams
		field  string
	}{
		{"empty title", CreateParams{Title: ""}, "title"},
		{"blank title", CreateParams{Title: " \t\n "}, "title"},
		{"title too long", CreateParams{Title: strings.Repeat("é", 201)}, "title"},
		{"title NUL", CreateParams{Title: "a\x00b"}, "title"},
		{"description too long", CreateParams{Title: "x", Description: ptr(strings.Repeat("я", 5001))}, "description"},
		{"description NUL", CreateParams{Title: "x", Description: ptr("\x00")}, "description"},
		{"bad priority", CreateParams{Title: "x", Priority: "urgent"}, "priority"},
		{"bad source", CreateParams{Title: "x", Source: "robot"}, "source"},
		{"ai without meeting", CreateParams{Title: "x", Source: SourceAI}, "meeting_id"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := New(taskID, wsID, tc.params, testNow)
			var verr *ValidationError
			if !errors.As(err, &verr) {
				t.Fatalf("want ValidationError, got %v", err)
			}
			if verr.Fields[0].Field != tc.field {
				t.Fatalf("field = %q, want %q", verr.Fields[0].Field, tc.field)
			}
		})
	}

	valid := []CreateParams{
		{Title: strings.Repeat("é", 200)},
		{Title: "x", Description: ptr(strings.Repeat("я", 5000))},
		{Title: "x", Description: ptr("")},
		{Title: "x", Source: SourceAI, MeetingID: &meetID},
		{Title: "overdue", DueAt: ptr(time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC))},
	}
	for i, p := range valid {
		if _, err := New(taskID, wsID, p, testNow); err != nil {
			t.Errorf("valid[%d]: unexpected error %v", i, err)
		}
	}
}

func TestApplyClearsAndPreserves(t *testing.T) {
	assignee := uuid.MustParse("00000000-0000-4000-8000-000000000004")
	due := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	orig := Task{
		Title: "t", Description: ptr("d"), AssigneeID: &assignee, Priority: PriorityHigh,
		Status: StatusPending, DueAt: &due, Version: 3, MeetingID: &meetID, Source: SourceAI,
	}

	cleared, err := orig.Apply(Patch{
		Description: Nullable[string]{Set: true},
		AssigneeID:  Nullable[uuid.UUID]{Set: true},
		DueAt:       Nullable[time.Time]{Set: true},
	}, testNow)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if cleared.Description != nil || cleared.AssigneeID != nil || cleared.DueAt != nil {
		t.Fatalf("nullable fields not cleared: %+v", cleared)
	}
	if cleared.Title != "t" || cleared.Priority != PriorityHigh || cleared.MeetingID != &meetID || cleared.Source != SourceAI {
		t.Fatalf("omitted fields not preserved: %+v", cleared)
	}
	if cleared.Version != 4 || cleared.UpdatedAt != NormalizeTime(testNow) {
		t.Fatalf("version/updated_at not bumped: %+v", cleared)
	}

	same, err := orig.Apply(Patch{Priority: ptr(PriorityHigh)}, testNow)
	if err != nil || same.Version != 4 {
		t.Fatalf("unchanged value must still bump version: v=%d err=%v", same.Version, err)
	}

	terminal := Task{Title: "t", Status: StatusCompleted, Version: 1}
	if _, err := terminal.Apply(Patch{Title: ptr("renamed")}, testNow); err != nil {
		t.Fatalf("metadata edit on terminal task must be allowed: %v", err)
	}
}

func TestPatchValidate(t *testing.T) {
	tests := []struct {
		name  string
		patch Patch
		field string
	}{
		{"empty", Patch{}, ""},
		{"blank title", Patch{Title: ptr("  ")}, "title"},
		{"bad status", Patch{Status: ptr(Status("done"))}, "status"},
		{"bad priority", Patch{Priority: ptr(Priority("p0"))}, "priority"},
		{"long description", Patch{Description: Nullable[string]{Set: true, Value: ptr(strings.Repeat("a", 5001))}}, "description"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var verr *ValidationError
			if err := tc.patch.Validate(); !errors.As(err, &verr) || verr.Fields[0].Field != tc.field {
				t.Fatalf("want ValidationError on %q, got %v", tc.field, err)
			}
		})
	}
}

func TestRequestHash(t *testing.T) {
	hash := func(p CreateParams) []byte {
		t.Helper()
		n, err := p.Normalize()
		if err != nil {
			t.Fatalf("Normalize: %v", err)
		}
		h, err := RequestHash(n)
		if err != nil {
			t.Fatalf("RequestHash: %v", err)
		}
		return h
	}
	utc := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	plus2 := utc.In(time.FixedZone("", 2*3600))

	base := hash(CreateParams{Title: "x", DueAt: &utc})
	equivalent := hash(CreateParams{Title: "  x ", Priority: PriorityNormal, Source: SourceManual, DueAt: &plus2})
	if !bytes.Equal(base, equivalent) {
		t.Fatal("equivalent normalized inputs must hash equally")
	}
	if bytes.Equal(base, hash(CreateParams{Title: "x", DueAt: &utc, Description: ptr("")})) {
		t.Fatal("empty description must differ from absent description")
	}
	if bytes.Equal(base, hash(CreateParams{Title: "y", DueAt: &utc})) {
		t.Fatal("different titles must hash differently")
	}
}
