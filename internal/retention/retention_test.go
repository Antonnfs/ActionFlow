package retention

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"
)

type fakeStore struct {
	mu    sync.Mutex
	calls []Cutoffs
	res   Result
	err   error
	// onPurge, if set, runs inside Purge (e.g. to cancel the context).
	onPurge func()
}

func (f *fakeStore) Purge(_ context.Context, c Cutoffs) (Result, error) {
	f.mu.Lock()
	f.calls = append(f.calls, c)
	onPurge := f.onPurge
	f.mu.Unlock()
	if onPurge != nil {
		onPurge()
	}
	return f.res, f.err
}

func (f *fakeStore) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

type run struct {
	idem, outbox int64
	skipped      bool
	err          error
}

type fakeRecorder struct{ runs []run }

func (r *fakeRecorder) ObserveRetentionRun(idem, outbox int64, skipped bool, err error) {
	r.runs = append(r.runs, run{idem, outbox, skipped, err})
}

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

var policy = Policy{IdempotencyKeys: 30 * 24 * time.Hour, OutboxEvents: 90 * 24 * time.Hour}

func TestNewRunnerRejectsNonPositivePeriods(t *testing.T) {
	for _, p := range []Policy{
		{},
		{IdempotencyKeys: time.Hour},
		{OutboxEvents: time.Hour},
		{IdempotencyKeys: -time.Hour, OutboxEvents: time.Hour},
	} {
		if _, err := NewRunner(&fakeStore{}, p, time.Now, discard, nil); err == nil {
			t.Errorf("policy %+v accepted", p)
		}
	}
}

func TestRunOnceComputesCutoffsPerTable(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	store := &fakeStore{res: Result{IdempotencyKeys: 3, OutboxEvents: 5}}
	rec := &fakeRecorder{}
	r, err := NewRunner(store, policy, func() time.Time { return now }, discard, rec)
	if err != nil {
		t.Fatal(err)
	}

	res, err := r.RunOnce(context.Background())
	if err != nil || res != store.res {
		t.Fatalf("RunOnce = %+v, %v", res, err)
	}
	want := Cutoffs{
		IdempotencyKeys: time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC),
		OutboxEvents:    time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC),
	}
	if len(store.calls) != 1 || store.calls[0] != want {
		t.Fatalf("cutoffs = %+v, want %+v", store.calls, want)
	}
	if len(rec.runs) != 1 || rec.runs[0] != (run{3, 5, false, nil}) {
		t.Fatalf("recorded %+v", rec.runs)
	}
}

func TestRunOnceReportsErrorsAndPartialCounts(t *testing.T) {
	boom := errors.New("boom")
	store := &fakeStore{res: Result{IdempotencyKeys: 2}, err: boom}
	rec := &fakeRecorder{}
	r, _ := NewRunner(store, policy, time.Now, discard, rec)

	res, err := r.RunOnce(context.Background())
	if !errors.Is(err, boom) || res.IdempotencyKeys != 2 {
		t.Fatalf("RunOnce = %+v, %v", res, err)
	}
	if len(rec.runs) != 1 || rec.runs[0] != (run{2, 0, false, boom}) {
		t.Fatalf("recorded %+v", rec.runs)
	}
}

func TestRunOnceSkipped(t *testing.T) {
	rec := &fakeRecorder{}
	r, _ := NewRunner(&fakeStore{res: Result{Skipped: true}}, policy, time.Now, discard, rec)
	if res, err := r.RunOnce(context.Background()); err != nil || !res.Skipped {
		t.Fatalf("RunOnce = %+v, %v", res, err)
	}
	if len(rec.runs) != 1 || !rec.runs[0].skipped {
		t.Fatalf("recorded %+v", rec.runs)
	}
}

func TestRunPurgesImmediatelyRepeatsAndStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store := &fakeStore{err: errors.New("transient")} // errors must not stop the loop
	r, _ := NewRunner(store, policy, time.Now, discard, nil)

	done := make(chan struct{})
	go func() {
		defer close(done)
		r.Run(ctx, 10*time.Millisecond)
	}()
	deadline := time.After(5 * time.Second)
	for store.callCount() < 3 {
		select {
		case <-deadline:
			t.Fatalf("only %d purges before deadline", store.callCount())
		case <-time.After(5 * time.Millisecond):
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after cancel")
	}
}

func TestRunReturnsWhenCancelledMidPurge(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	store := &fakeStore{err: context.Canceled}
	store.onPurge = cancel
	r, _ := NewRunner(store, policy, time.Now, discard, nil)

	done := make(chan struct{})
	go func() {
		defer close(done)
		r.Run(ctx, time.Hour)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after cancel during a purge")
	}
	if n := store.callCount(); n != 1 {
		t.Fatalf("purges = %d, want 1", n)
	}
}
