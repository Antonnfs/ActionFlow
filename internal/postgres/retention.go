package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"actionflow/internal/retention"
)

// RetentionLockKey is the pg_try_advisory_xact_lock key that serialises purge
// batches across instances. Arbitrary but fixed; no other code uses it.
const RetentionLockKey int64 = 0x4146_5245_5445_4e54 // "AFRETENT"

// Purge statements delete at most $2 rows older than $1 per transaction, so
// no batch holds row locks or bloats WAL for long. SKIP LOCKED leaves rows
// that a concurrent transaction is touching to the next run.
const (
	purgeIdempotencySQL = `DELETE FROM idempotency_keys WHERE ctid = ANY(ARRAY(
		SELECT ctid FROM idempotency_keys WHERE created_at < $1
		ORDER BY created_at LIMIT $2 FOR UPDATE SKIP LOCKED))`
	purgeOutboxSQL = `DELETE FROM outbox_events WHERE ctid = ANY(ARRAY(
		SELECT ctid FROM outbox_events WHERE occurred_at < $1
		ORDER BY occurred_at LIMIT $2 FOR UPDATE SKIP LOCKED))`
)

// RetentionStore implements retention.Store.
type RetentionStore struct {
	pool         *pgxpool.Pool
	batchSize    int
	queryTimeout time.Duration
}

var _ retention.Store = (*RetentionStore)(nil)

// NewRetentionStore returns a store that deletes up to batchSize rows per
// transaction; each batch is bounded by queryTimeout.
func NewRetentionStore(pool *pgxpool.Pool, batchSize int, queryTimeout time.Duration) *RetentionStore {
	return &RetentionStore{pool: pool, batchSize: batchSize, queryTimeout: queryTimeout}
}

// Purge deletes expired idempotency records, then expired outbox events.
// If another instance holds the purge lock, it stops and reports Skipped.
func (s *RetentionStore) Purge(ctx context.Context, c retention.Cutoffs) (retention.Result, error) {
	var res retention.Result
	for _, step := range []struct {
		table  string
		sql    string
		cutoff time.Time
		count  *int64
	}{
		{"idempotency_keys", purgeIdempotencySQL, c.IdempotencyKeys, &res.IdempotencyKeys},
		{"outbox_events", purgeOutboxSQL, c.OutboxEvents, &res.OutboxEvents},
	} {
		for {
			n, locked, err := s.purgeBatch(ctx, step.sql, step.cutoff)
			if err != nil {
				return res, fmt.Errorf("purge %s: %w", step.table, err)
			}
			if !locked {
				res.Skipped = true
				return res, nil
			}
			*step.count += n
			if n < int64(s.batchSize) {
				break
			}
		}
	}
	return res, nil
}

// purgeBatch deletes one batch in its own transaction. locked is false when
// another instance holds the purge lock; the lock is released at commit.
func (s *RetentionStore) purgeBatch(ctx context.Context, sql string, cutoff time.Time) (n int64, locked bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, s.queryTimeout)
	defer cancel()
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock($1)`, RetentionLockKey).Scan(&locked); err != nil {
			return fmt.Errorf("acquire purge lock: %w", err)
		}
		if !locked {
			return nil
		}
		tag, err := tx.Exec(ctx, sql, cutoff, s.batchSize)
		if err != nil {
			return err
		}
		n = tag.RowsAffected()
		return nil
	})
	return n, locked, err
}
