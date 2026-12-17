// Package retention deletes stored data once its retention period has passed:
// idempotency records (which hold a task snapshot, including its text) and
// outbox events. The periods are a data-protection decision; they come from
// configuration and this package only enforces them.
package retention

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

// Policy is how long each kind of record is kept after it was written.
type Policy struct {
	IdempotencyKeys time.Duration
	OutboxEvents    time.Duration
}

// Validate rejects periods that are not positive.
func (p Policy) Validate() error {
	if p.IdempotencyKeys <= 0 || p.OutboxEvents <= 0 {
		return errors.New("retention periods must be positive")
	}
	return nil
}

// Cutoffs are the instants before which records are deleted.
type Cutoffs struct {
	IdempotencyKeys time.Time
	OutboxEvents    time.Time
}

// Result reports one purge.
type Result struct {
	IdempotencyKeys int64
	OutboxEvents    int64
	// Skipped is true when another instance was purging at the same time, so
	// this run deleted nothing on purpose.
	Skipped bool
}

// Store deletes records older than the cutoffs. Implementations must be safe
// to call from several instances at once.
type Store interface {
	Purge(ctx context.Context, c Cutoffs) (Result, error)
}

// Recorder receives the outcome of each run (e.g. metrics). Values are plain
// so implementations need not import this package.
type Recorder interface {
	ObserveRetentionRun(idempotencyKeys, outboxEvents int64, skipped bool, err error)
}

// Runner applies a Policy through a Store.
type Runner struct {
	store  Store
	policy Policy
	now    func() time.Time
	log    *slog.Logger
	rec    Recorder
}

// NewRunner returns a Runner. rec may be nil.
func NewRunner(store Store, policy Policy, now func() time.Time, log *slog.Logger, rec Recorder) (*Runner, error) {
	if err := policy.Validate(); err != nil {
		return nil, err
	}
	return &Runner{store: store, policy: policy, now: now, log: log, rec: rec}, nil
}

// RunOnce performs one purge with cutoffs computed from the current time.
func (r *Runner) RunOnce(ctx context.Context) (Result, error) {
	now := r.now()
	res, err := r.store.Purge(ctx, Cutoffs{
		IdempotencyKeys: now.Add(-r.policy.IdempotencyKeys),
		OutboxEvents:    now.Add(-r.policy.OutboxEvents),
	})
	if r.rec != nil {
		r.rec.ObserveRetentionRun(res.IdempotencyKeys, res.OutboxEvents, res.Skipped, err)
	}
	if err != nil {
		// Partial counts are still reported: earlier batches were committed.
		r.log.Error("retention purge failed",
			"idempotency_keys_deleted", res.IdempotencyKeys, "outbox_events_deleted", res.OutboxEvents, "error", err)
		return res, fmt.Errorf("retention purge: %w", err)
	}
	if res.Skipped {
		r.log.Info("retention purge skipped: another instance is purging")
		return res, nil
	}
	r.log.Info("retention purge done",
		"idempotency_keys_deleted", res.IdempotencyKeys, "outbox_events_deleted", res.OutboxEvents)
	return res, nil
}

// Run purges once immediately and then every interval until ctx is done.
// Failures are logged and retried on the next tick; they never stop the loop.
func (r *Runner) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if _, err := r.RunOnce(ctx); err != nil && ctx.Err() != nil {
			return // cancelled mid-purge during shutdown
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
