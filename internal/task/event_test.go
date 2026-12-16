package task

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPatchFieldNames(t *testing.T) {
	tests := []struct {
		name  string
		patch Patch
		want  []string
	}{
		{"empty", Patch{}, nil},
		{"title", Patch{Title: ptr("x")}, []string{"title"}},
		{"cleared nullable fields count as submitted", Patch{
			Description: Nullable[string]{Set: true}, AssigneeID: Nullable[uuid.UUID]{Set: true},
		}, []string{"assignee_id", "description"}},
		{"all, sorted", Patch{
			Title: ptr("x"), Description: Nullable[string]{Set: true, Value: ptr("d")},
			AssigneeID: Nullable[uuid.UUID]{Set: true, Value: &meetID}, Priority: ptr(PriorityHigh),
			Status: ptr(StatusCompleted), DueAt: Nullable[time.Time]{Set: true, Value: &testNow},
		}, []string{"assignee_id", "description", "due_at", "priority", "status", "title"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.patch.FieldNames(); !slices.Equal(got, tc.want) {
				t.Fatalf("FieldNames = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestEventConstructorsAndPayload(t *testing.T) {
	eventID := uuid.MustParse("00000000-0000-4000-8000-0000000000e1")
	created := Task{ID: taskID, WorkspaceID: wsID, Title: "secret title", Description: ptr("secret description"),
		Version: 1, CreatedAt: testNow, UpdatedAt: testNow}
	updated := created
	updated.Version, updated.UpdatedAt = 4, testNow.Add(time.Hour)
	normalized := NormalizeTime(testNow)

	tests := []struct {
		name        string
		event       Event
		wantType    EventType
		wantVersion int
		wantAt      time.Time
		wantPayload string
	}{
		{"created", NewTaskCreated(eventID, created), EventTaskCreated, 1, normalized, `{}`},
		{"updated", NewTaskUpdated(eventID, updated, Patch{Title: ptr("new"), Status: ptr(StatusInProgress)}),
			EventTaskUpdated, 4, NormalizeTime(testNow.Add(time.Hour)), `{"fields":["status","title"]}`},
		{"deleted", NewTaskDeleted(eventID, wsID, taskID, 3, testNow), EventTaskDeleted, 3, normalized, `{}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := tc.event
			if e.ID != eventID || e.WorkspaceID != wsID || e.AggregateID != taskID || e.Type != tc.wantType ||
				e.Version != tc.wantVersion || !e.OccurredAt.Equal(tc.wantAt) || e.OccurredAt.Location() != time.UTC {
				t.Fatalf("unexpected event: %+v", e)
			}
			payload, err := e.Payload()
			if err != nil {
				t.Fatal(err)
			}
			if string(payload) != tc.wantPayload {
				t.Fatalf("payload = %s, want %s", payload, tc.wantPayload)
			}
			if strings.Contains(string(payload), "secret") {
				t.Fatalf("payload leaks task content: %s", payload)
			}
		})
	}
}

// seqIDs returns a newID func yielding distinct, predictable UUIDs.
func seqIDs() (func() uuid.UUID, func(n int) uuid.UUID) {
	id := func(n int) uuid.UUID {
		var u uuid.UUID
		u[15] = byte(n)
		return u
	}
	n := 0
	return func() uuid.UUID { n++; return id(n) }, id
}

func TestServiceRecordsEvents(t *testing.T) {
	ctx := context.Background()
	current := Task{ID: taskID, WorkspaceID: wsID, Title: "t", Status: StatusPending, Version: 2}

	t.Run("create without key", func(t *testing.T) {
		newID, id := seqIDs()
		store := &fakeStore{}
		got, _, err := NewService(store, func() time.Time { return testNow }, newID).Create(ctx, wsID, CreateParams{Title: "x"}, "")
		if err != nil || len(store.events) != 1 {
			t.Fatalf("err=%v events=%+v", err, store.events)
		}
		e := store.events[0]
		if e.Type != EventTaskCreated || e.ID != id(2) || e.AggregateID != got.ID || got.ID != id(1) ||
			e.Version != 1 || !e.OccurredAt.Equal(got.CreatedAt) || !e.OccurredAt.Equal(NormalizeTime(testNow)) {
			t.Fatalf("unexpected event %+v for task %+v", e, got)
		}
	})
	t.Run("first keyed create", func(t *testing.T) {
		store := &fakeStore{}
		got, _, err := newTestService(store).Create(ctx, wsID, CreateParams{Title: "x"}, "k")
		if err != nil || len(store.events) != 1 || store.events[0].Type != EventTaskCreated || store.events[0].AggregateID != got.ID {
			t.Fatalf("err=%v events=%+v", err, store.events)
		}
	})
	t.Run("update", func(t *testing.T) {
		newID, id := seqIDs()
		store := &fakeStore{getTask: current}
		later := testNow.Add(time.Minute)
		_, err := NewService(store, func() time.Time { return later }, newID).
			Update(ctx, wsID, taskID, 2, Patch{Title: ptr("n"), Status: ptr(StatusInProgress)})
		if err != nil || len(store.events) != 1 {
			t.Fatalf("err=%v events=%+v", err, store.events)
		}
		e := store.events[0]
		if e.Type != EventTaskUpdated || e.ID != id(1) || e.AggregateID != taskID || e.WorkspaceID != wsID ||
			e.Version != 3 || !e.OccurredAt.Equal(NormalizeTime(later)) || !slices.Equal(e.Fields, []string{"status", "title"}) {
			t.Fatalf("unexpected event %+v", e)
		}
	})
	t.Run("delete", func(t *testing.T) {
		newID, id := seqIDs()
		store := &fakeStore{}
		if err := NewService(store, func() time.Time { return testNow }, newID).Delete(ctx, wsID, taskID, 5); err != nil {
			t.Fatal(err)
		}
		if len(store.events) != 1 {
			t.Fatalf("events=%+v", store.events)
		}
		e := store.events[0]
		if e.Type != EventTaskDeleted || e.ID != id(1) || e.AggregateID != taskID || e.WorkspaceID != wsID ||
			e.Version != 5 || !e.OccurredAt.Equal(NormalizeTime(testNow)) || e.Fields != nil {
			t.Fatalf("unexpected event %+v", e)
		}
	})

	noEvent := []struct {
		name    string
		wantErr bool
		run     func(*fakeStore) error
	}{
		{"create validation error", true, func(s *fakeStore) error {
			_, _, err := newTestService(s).Create(ctx, wsID, CreateParams{Title: " "}, "")
			return err
		}},
		{"idempotent replay", false, func(s *fakeStore) error {
			params := CreateParams{Title: "x"}
			n, _ := params.Normalize()
			h, _ := RequestHash(n)
			s.idemResult = IdempotentCreate{Task: current, RequestHash: h, Replayed: true}
			_, replayed, err := newTestService(s).Create(ctx, wsID, params, "k")
			if err == nil && !replayed {
				return errors.New("expected a replay")
			}
			return err
		}},
		{"idempotency conflict", true, func(s *fakeStore) error {
			s.idemResult = IdempotentCreate{Task: current, RequestHash: []byte("other"), Replayed: true}
			_, _, err := newTestService(s).Create(ctx, wsID, CreateParams{Title: "x"}, "k")
			return err
		}},
		{"update validation error", true, func(s *fakeStore) error {
			_, err := newTestService(s).Update(ctx, wsID, taskID, 2, Patch{})
			return err
		}},
		{"update not found", true, func(s *fakeStore) error {
			s.getErr = ErrNotFound
			_, err := newTestService(s).Update(ctx, wsID, taskID, 2, Patch{Title: ptr("x")})
			return err
		}},
		{"update stale version", true, func(s *fakeStore) error {
			s.getTask = current
			_, err := newTestService(s).Update(ctx, wsID, taskID, 1, Patch{Title: ptr("x")})
			return err
		}},
		{"update invalid transition", true, func(s *fakeStore) error {
			s.getTask = current
			s.getTask.Status = StatusCompleted
			_, err := newTestService(s).Update(ctx, wsID, taskID, 2, Patch{Status: ptr(StatusPending)})
			return err
		}},
		{"conditional update lost the race", true, func(s *fakeStore) error {
			s.getTask, s.writeErr = current, ErrVersionMismatch
			_, err := newTestService(s).Update(ctx, wsID, taskID, 2, Patch{Title: ptr("x")})
			return err
		}},
		{"conditional delete missed", true, func(s *fakeStore) error {
			s.writeErr = ErrNotFound
			return newTestService(s).Delete(ctx, wsID, taskID, 1)
		}},
	}
	for _, tc := range noEvent {
		t.Run("no event: "+tc.name, func(t *testing.T) {
			store := &fakeStore{}
			if err := tc.run(store); (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if len(store.events) != 0 {
				t.Fatalf("events recorded: %+v", store.events)
			}
		})
	}
}
