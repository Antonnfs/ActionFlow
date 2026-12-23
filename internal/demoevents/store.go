// Package demoevents serves outbox events read-only to the local presentation
// (`scripts/present.sh`). It is a demo tool, not part of the ActionFlow
// service: nothing in the service imports it and the service image does not
// contain it.
package demoevents

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// maxEvents bounds one response; a demo action has a handful of events.
const maxEvents = 50

// Event is one outbox row. It holds no task content, because the outbox does not.
type Event struct {
	ID         uuid.UUID
	TaskID     uuid.UUID
	Type       string
	Version    int
	OccurredAt time.Time
	// Fields names the changed fields of a TaskUpdated event.
	Fields    []string
	Published bool
}

// Store reads outbox events from PostgreSQL.
type Store struct {
	pool         *pgxpool.Pool
	queryTimeout time.Duration
}

// NewStore returns a store; every call is bounded by queryTimeout.
func NewStore(pool *pgxpool.Pool, queryTimeout time.Duration) *Store {
	return &Store{pool: pool, queryTimeout: queryTimeout}
}

// ListByTask returns the events of one task in the workspace, oldest first.
func (s *Store) ListByTask(ctx context.Context, workspaceID, taskID uuid.UUID) ([]Event, error) {
	ctx, cancel := context.WithTimeout(ctx, s.queryTimeout)
	defer cancel()
	rows, err := s.pool.Query(ctx, `
		SELECT event_id, aggregate_id, event_type, version, occurred_at, payload, published_at IS NOT NULL
		FROM outbox_events
		WHERE workspace_id = $1 AND aggregate_id = $2
		ORDER BY version, occurred_at
		LIMIT $3`, workspaceID, taskID, maxEvents)
	if err != nil {
		return nil, fmt.Errorf("list outbox events: %w", err)
	}
	events, err := pgx.CollectRows(rows, scanEvent)
	if err != nil {
		return nil, fmt.Errorf("list outbox events: %w", err)
	}
	return events, nil
}

func scanEvent(row pgx.CollectableRow) (Event, error) {
	var (
		e       Event
		payload []byte
	)
	if err := row.Scan(&e.ID, &e.TaskID, &e.Type, &e.Version, &e.OccurredAt, &payload, &e.Published); err != nil {
		return Event{}, err
	}
	var p struct {
		Fields []string `json:"fields"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		return Event{}, fmt.Errorf("decode event payload: %w", err)
	}
	e.Fields = p.Fields
	return e, nil
}
