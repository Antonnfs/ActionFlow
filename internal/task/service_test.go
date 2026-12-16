package task

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

// fakeStore is a scripted Store for Service unit tests. It records calls so
// tests can assert which persistence operations a use case reached.
type fakeStore struct {
	getTask Task
	getErr  error

	idemResult IdempotentCreate
	idemErr    error

	listItems []Task
	listArg   ListFilter

	writeErr error // returned by UpdateIfVersion and DeleteIfVersion

	calls  []string
	events []Event // events the store would have committed
}

func (f *fakeStore) Create(_ context.Context, _ Task, e Event) error {
	f.calls = append(f.calls, "Create")
	f.events = append(f.events, e)
	return nil
}

func (f *fakeStore) CreateIdempotent(_ context.Context, t Task, e Event, _, _ string, h []byte) (IdempotentCreate, error) {
	f.calls = append(f.calls, "CreateIdempotent")
	if f.idemErr != nil {
		return IdempotentCreate{}, f.idemErr
	}
	if f.idemResult.Replayed {
		return f.idemResult, nil
	}
	f.events = append(f.events, e)
	return IdempotentCreate{Task: t, RequestHash: h}, nil
}

func (f *fakeStore) Get(context.Context, uuid.UUID, uuid.UUID) (Task, error) {
	f.calls = append(f.calls, "Get")
	return f.getTask, f.getErr
}

func (f *fakeStore) List(_ context.Context, _ uuid.UUID, lf ListFilter) ([]Task, error) {
	f.calls = append(f.calls, "List")
	f.listArg = lf
	return f.listItems, nil
}

func (f *fakeStore) UpdateIfVersion(_ context.Context, t Task, _ int, e Event) (Task, error) {
	f.calls = append(f.calls, "UpdateIfVersion")
	if f.writeErr != nil {
		return Task{}, f.writeErr
	}
	f.events = append(f.events, e)
	return t, nil
}

func (f *fakeStore) DeleteIfVersion(_ context.Context, _, _ uuid.UUID, _ int, e Event) error {
	f.calls = append(f.calls, "DeleteIfVersion")
	if f.writeErr != nil {
		return f.writeErr
	}
	f.events = append(f.events, e)
	return nil
}

func (f *fakeStore) called(name string) bool {
	for _, c := range f.calls {
		if c == name {
			return true
		}
	}
	return false
}

func newTestService(store Store) *Service {
	return NewService(store, func() time.Time { return testNow }, func() uuid.UUID { return taskID })
}

func TestServiceUpdateErrorPrecedence(t *testing.T) {
	completedV2 := Task{ID: taskID, WorkspaceID: wsID, Title: "t", Status: StatusCompleted, Version: 2}
	reopen := Patch{Status: ptr(StatusPending)}

	tests := []struct {
		name      string
		store     *fakeStore
		patch     Patch
		expected  int
		check     func(error) bool
		wantWrite bool
	}{
		{
			// Every later check would also fail; validation must win.
			name:  "validation before not found",
			store: &fakeStore{getErr: ErrNotFound},
			patch: Patch{},
			check: func(err error) bool { var v *ValidationError; return errors.As(err, &v) },
		},
		{
			name:     "not found before stale version",
			store:    &fakeStore{getErr: ErrNotFound},
			patch:    reopen,
			expected: 1,
			check:    func(err error) bool { return errors.Is(err, ErrNotFound) },
		},
		{
			name:     "stale version before invalid transition",
			store:    &fakeStore{getTask: completedV2},
			patch:    reopen,
			expected: 1,
			check:    func(err error) bool { return errors.Is(err, ErrVersionMismatch) },
		},
		{
			name:     "invalid transition",
			store:    &fakeStore{getTask: completedV2},
			patch:    reopen,
			expected: 2,
			check:    func(err error) bool { var te *TransitionError; return errors.As(err, &te) },
		},
		{
			name:      "success writes conditionally",
			store:     &fakeStore{getTask: completedV2},
			patch:     Patch{Title: ptr(" renamed ")},
			expected:  2,
			check:     func(err error) bool { return err == nil },
			wantWrite: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := newTestService(tc.store).Update(context.Background(), wsID, taskID, tc.expected, tc.patch)
			if !tc.check(err) {
				t.Fatalf("unexpected error: %v", err)
			}
			if got := tc.store.called("UpdateIfVersion"); got != tc.wantWrite {
				t.Fatalf("UpdateIfVersion called = %v, want %v (calls %v)", got, tc.wantWrite, tc.store.calls)
			}
		})
	}
}

func TestServiceCreate(t *testing.T) {
	ctx := context.Background()
	params := CreateParams{Title: " Recap "}
	normalized, err := params.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	hash, err := RequestHash(normalized)
	if err != nil {
		t.Fatal(err)
	}
	original := Task{ID: uuid.MustParse("00000000-0000-4000-8000-0000000000ff"), WorkspaceID: wsID, Title: "Recap", Version: 1}

	t.Run("without key", func(t *testing.T) {
		store := &fakeStore{}
		got, replayed, err := newTestService(store).Create(ctx, wsID, params, "")
		if err != nil || replayed || got.Title != "Recap" || got.ID != taskID || !store.called("Create") || store.called("CreateIdempotent") {
			t.Fatalf("got %+v replayed=%v err=%v calls=%v", got, replayed, err, store.calls)
		}
	})
	t.Run("first keyed create", func(t *testing.T) {
		store := &fakeStore{}
		got, replayed, err := newTestService(store).Create(ctx, wsID, params, "k")
		if err != nil || replayed || got.ID != taskID || store.called("Create") {
			t.Fatalf("got %+v replayed=%v err=%v calls=%v", got, replayed, err, store.calls)
		}
	})
	t.Run("replay with same hash returns stored snapshot", func(t *testing.T) {
		store := &fakeStore{idemResult: IdempotentCreate{Task: original, RequestHash: hash, Replayed: true}}
		got, replayed, err := newTestService(store).Create(ctx, wsID, params, "k")
		if err != nil || !replayed || got.ID != original.ID {
			t.Fatalf("got %+v replayed=%v err=%v", got, replayed, err)
		}
	})
	t.Run("replay with different hash conflicts", func(t *testing.T) {
		other := bytes.Repeat([]byte{1}, len(hash))
		store := &fakeStore{idemResult: IdempotentCreate{Task: original, RequestHash: other, Replayed: true}}
		if _, _, err := newTestService(store).Create(ctx, wsID, params, "k"); !errors.Is(err, ErrIdempotencyConflict) {
			t.Fatalf("want ErrIdempotencyConflict, got %v", err)
		}
	})
	t.Run("invalid input touches no store", func(t *testing.T) {
		store := &fakeStore{}
		_, _, err := newTestService(store).Create(ctx, wsID, CreateParams{Title: " "}, "k")
		var verr *ValidationError
		if !errors.As(err, &verr) || len(store.calls) != 0 {
			t.Fatalf("err=%v calls=%v", err, store.calls)
		}
	})
}

func TestServiceList(t *testing.T) {
	ctx := context.Background()
	pos := &Position{CreatedAt: testNow, ID: taskID}
	for _, f := range []ListFilter{
		{Limit: -1}, {Limit: MaxListLimit + 1}, {Limit: 1, Offset: -1}, {Limit: 1, Offset: MaxListOffset + 1},
		{Limit: 1, Offset: 1, After: pos},
		{Limit: 1, After: &Position{CreatedAt: testNow}},
		{Limit: 1, After: &Position{ID: taskID}},
	} {
		store := &fakeStore{}
		var verr *ValidationError
		if _, err := newTestService(store).List(ctx, wsID, f); !errors.As(err, &verr) || len(store.calls) != 0 {
			t.Errorf("filter %+v: want ValidationError without store call, got %v (calls %v)", f, err, store.calls)
		}
	}

	store := &fakeStore{listItems: make([]Task, DefaultListLimit+1)}
	page, err := newTestService(store).List(ctx, wsID, ListFilter{Offset: MaxListOffset})
	if err != nil {
		t.Fatal(err)
	}
	if store.listArg.Limit != DefaultListLimit+1 || page.Limit != DefaultListLimit || len(page.Items) != DefaultListLimit || !page.HasMore {
		t.Fatalf("zero limit must default and fetch one extra row: arg=%+v page limit=%d items=%d more=%v",
			store.listArg, page.Limit, len(page.Items), page.HasMore)
	}

	// Next is the position of the last returned item, only when there is more.
	items := []Task{
		{ID: uuid.New(), CreatedAt: testNow.Add(2 * time.Second)},
		{ID: uuid.New(), CreatedAt: testNow.Add(time.Second)},
		{ID: uuid.New(), CreatedAt: testNow},
	}
	store = &fakeStore{listItems: items}
	page, err = newTestService(store).List(ctx, wsID, ListFilter{Limit: 2, After: &Position{CreatedAt: testNow.Add(time.Hour), ID: taskID}})
	if err != nil {
		t.Fatal(err)
	}
	if page.Next == nil || page.Next.ID != items[1].ID || !page.Next.CreatedAt.Equal(items[1].CreatedAt) {
		t.Fatalf("Next = %+v, want position of item 1", page.Next)
	}
	if a := store.listArg.After; a == nil || a.ID != taskID || !a.CreatedAt.Equal(NormalizeTime(testNow.Add(time.Hour))) {
		t.Fatalf("After not passed (normalized) to the store: %+v", a)
	}
	store = &fakeStore{listItems: items[:2]}
	if page, err = newTestService(store).List(ctx, wsID, ListFilter{Limit: 2}); err != nil || page.HasMore || page.Next != nil {
		t.Fatalf("last page must have no Next: %+v err=%v", page, err)
	}
}
