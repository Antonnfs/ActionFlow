// Package postgres implements task persistence on PostgreSQL via pgx.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"actionflow/internal/task"
)

// TaskStore implements task.Store.
type TaskStore struct {
	pool         *pgxpool.Pool
	queryTimeout time.Duration
}

var _ task.Store = (*TaskStore)(nil)

// NewTaskStore returns a store; every call is bounded by queryTimeout.
func NewTaskStore(pool *pgxpool.Pool, queryTimeout time.Duration) *TaskStore {
	return &TaskStore{pool: pool, queryTimeout: queryTimeout}
}

const taskColumns = `id, workspace_id, meeting_id, title, description, assignee_id,
	status, priority, source, due_at, version, created_at, updated_at`

const insertTaskSQL = `INSERT INTO tasks (` + taskColumns + `)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`

func insertArgs(t task.Task) []any {
	return []any{
		t.ID, t.WorkspaceID, t.MeetingID, t.Title, t.Description, t.AssigneeID,
		string(t.Status), string(t.Priority), string(t.Source), t.DueAt, t.Version, t.CreatedAt, t.UpdatedAt,
	}
}

const insertEventSQL = `INSERT INTO outbox_events
	(event_id, workspace_id, aggregate_type, aggregate_id, event_type, version, occurred_at, payload)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`

// insertEvent writes e to the outbox inside the caller's transaction.
func insertEvent(ctx context.Context, tx pgx.Tx, e task.Event) error {
	payload, err := e.Payload()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, insertEventSQL, e.ID, e.WorkspaceID, task.AggregateTypeTask, e.AggregateID,
		string(e.Type), e.Version, e.OccurredAt, payload); err != nil {
		return fmt.Errorf("insert outbox event: %w", err)
	}
	return nil
}

// errNoRowMatched aborts a conditional-write transaction that matched no row,
// so its event is rolled back with it.
var errNoRowMatched = errors.New("no row matched")

// Create inserts a new task and its event in one transaction.
func (s *TaskStore) Create(ctx context.Context, t task.Task, e task.Event) error {
	ctx, cancel := context.WithTimeout(ctx, s.queryTimeout)
	defer cancel()
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, insertTaskSQL, insertArgs(t)...); err != nil {
			return fmt.Errorf("insert task: %w", err)
		}
		return insertEvent(ctx, tx, e)
	})
}

// CreateIdempotent reserves the key and inserts the task and its event in one
// transaction. A replay inserts neither task nor event.
//
// The reservation row is inserted complete (it already contains the task
// snapshot), so no incomplete reservation can ever be committed. A concurrent
// request with the same key blocks on the primary key until the winner commits
// or rolls back. If the winner commits, ON CONFLICT DO NOTHING inserts nothing
// and the follow-up SELECT (a new statement under READ COMMITTED) sees the
// committed row. If the winner rolls back, the waiter's insert succeeds and it
// becomes the winner.
func (s *TaskStore) CreateIdempotent(ctx context.Context, t task.Task, e task.Event, operation, key string, requestHash []byte) (task.IdempotentCreate, error) {
	ctx, cancel := context.WithTimeout(ctx, s.queryTimeout)
	defer cancel()

	snapshot, err := json.Marshal(toSnapshot(t))
	if err != nil {
		return task.IdempotentCreate{}, fmt.Errorf("encode task snapshot: %w", err)
	}

	var result task.IdempotentCreate
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			INSERT INTO idempotency_keys (workspace_id, operation, idempotency_key, request_hash, task_snapshot)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (workspace_id, operation, idempotency_key) DO NOTHING`,
			t.WorkspaceID, operation, key, requestHash, snapshot)
		if err != nil {
			return fmt.Errorf("reserve idempotency key: %w", err)
		}
		if tag.RowsAffected() == 1 {
			if _, err := tx.Exec(ctx, insertTaskSQL, insertArgs(t)...); err != nil {
				return fmt.Errorf("insert task: %w", err)
			}
			if err := insertEvent(ctx, tx, e); err != nil {
				return err
			}
			result = task.IdempotentCreate{Task: t, RequestHash: requestHash}
			return nil
		}

		var storedHash, storedSnapshot []byte
		err = tx.QueryRow(ctx, `
			SELECT request_hash, task_snapshot FROM idempotency_keys
			WHERE workspace_id = $1 AND operation = $2 AND idempotency_key = $3`,
			t.WorkspaceID, operation, key).Scan(&storedHash, &storedSnapshot)
		if err != nil {
			return fmt.Errorf("read idempotency record: %w", err)
		}
		var snap taskSnapshot
		if err := json.Unmarshal(storedSnapshot, &snap); err != nil {
			return fmt.Errorf("decode task snapshot: %w", err)
		}
		result = task.IdempotentCreate{Task: snap.toTask(), RequestHash: storedHash, Replayed: true}
		return nil
	})
	if err != nil {
		return task.IdempotentCreate{}, err
	}
	return result, nil
}

// Get returns one task scoped to the workspace.
func (s *TaskStore) Get(ctx context.Context, workspaceID, id uuid.UUID) (task.Task, error) {
	ctx, cancel := context.WithTimeout(ctx, s.queryTimeout)
	defer cancel()
	row := s.pool.QueryRow(ctx,
		`SELECT `+taskColumns+` FROM tasks WHERE id = $1 AND workspace_id = $2`, id, workspaceID)
	t, err := scanTask(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return task.Task{}, task.ErrNotFound
	}
	if err != nil {
		return task.Task{}, fmt.Errorf("select task: %w", err)
	}
	return t, nil
}

// List returns tasks in the workspace matching the filter.
func (s *TaskStore) List(ctx context.Context, workspaceID uuid.UUID, f task.ListFilter) ([]task.Task, error) {
	ctx, cancel := context.WithTimeout(ctx, s.queryTimeout)
	defer cancel()

	// Only fixed column names are concatenated; all values are bind parameters.
	where := []string{"workspace_id = $1"}
	args := []any{workspaceID}
	add := func(column string, value any) {
		args = append(args, value)
		where = append(where, column+" = $"+strconv.Itoa(len(args)))
	}
	if f.Status != nil {
		add("status", string(*f.Status))
	}
	if f.Priority != nil {
		add("priority", string(*f.Priority))
	}
	if f.MeetingID != nil {
		add("meeting_id", *f.MeetingID)
	}
	if f.AssigneeID != nil {
		add("assignee_id", *f.AssigneeID)
	}
	if f.After != nil {
		// Keyset predicate matching ORDER BY created_at DESC, id DESC. The row
		// comparison is usable as an index condition on the
		// (workspace_id[, filter], created_at DESC, id DESC) indexes.
		args = append(args, f.After.CreatedAt, f.After.ID)
		where = append(where, "(created_at, id) < ($"+strconv.Itoa(len(args)-1)+", $"+strconv.Itoa(len(args))+")")
	}
	args = append(args, f.Limit, f.Offset)
	query := `SELECT ` + taskColumns + ` FROM tasks WHERE ` + strings.Join(where, " AND ") +
		` ORDER BY created_at DESC, id DESC LIMIT $` + strconv.Itoa(len(args)-1) + ` OFFSET $` + strconv.Itoa(len(args))

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}
	tasks, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (task.Task, error) { return scanTask(r) })
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}
	return tasks, nil
}

// UpdateIfVersion writes the mutable fields of t and records e in one
// transaction if the stored version matches. When no row matches, the
// transaction is rolled back (no event) and missOrStale classifies the miss.
func (s *TaskStore) UpdateIfVersion(ctx context.Context, t task.Task, expectedVersion int, e task.Event) (task.Task, error) {
	ctx, cancel := context.WithTimeout(ctx, s.queryTimeout)
	defer cancel()
	var updated task.Task
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `
			UPDATE tasks SET
				title = $4, description = $5, assignee_id = $6, status = $7,
				priority = $8, due_at = $9, version = version + 1, updated_at = $10
			WHERE id = $1 AND workspace_id = $2 AND version = $3
			RETURNING `+taskColumns,
			t.ID, t.WorkspaceID, expectedVersion,
			t.Title, t.Description, t.AssigneeID, string(t.Status), string(t.Priority), t.DueAt, t.UpdatedAt)
		var err error
		updated, err = scanTask(row)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoRowMatched
		}
		if err != nil {
			return fmt.Errorf("update task: %w", err)
		}
		return insertEvent(ctx, tx, e)
	})
	if errors.Is(err, errNoRowMatched) {
		return task.Task{}, s.missOrStale(ctx, t.WorkspaceID, t.ID)
	}
	if err != nil {
		return task.Task{}, err
	}
	return updated, nil
}

// DeleteIfVersion hard-deletes the task and records e in one transaction if
// the stored version matches; otherwise it writes nothing.
func (s *TaskStore) DeleteIfVersion(ctx context.Context, workspaceID, id uuid.UUID, expectedVersion int, e task.Event) error {
	ctx, cancel := context.WithTimeout(ctx, s.queryTimeout)
	defer cancel()
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			`DELETE FROM tasks WHERE id = $1 AND workspace_id = $2 AND version = $3`, id, workspaceID, expectedVersion)
		if err != nil {
			return fmt.Errorf("delete task: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return errNoRowMatched
		}
		return insertEvent(ctx, tx, e)
	})
	if errors.Is(err, errNoRowMatched) {
		return s.missOrStale(ctx, workspaceID, id)
	}
	return err
}

// missOrStale distinguishes an absent task from a stale version after a
// conditional write matched no row.
func (s *TaskStore) missOrStale(ctx context.Context, workspaceID, id uuid.UUID) error {
	var exists bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM tasks WHERE id = $1 AND workspace_id = $2)`, id, workspaceID).Scan(&exists)
	if err != nil {
		return fmt.Errorf("check task existence: %w", err)
	}
	if exists {
		return task.ErrVersionMismatch
	}
	return task.ErrNotFound
}

func scanTask(row pgx.Row) (task.Task, error) {
	var (
		t                        task.Task
		status, priority, source string
	)
	err := row.Scan(&t.ID, &t.WorkspaceID, &t.MeetingID, &t.Title, &t.Description, &t.AssigneeID,
		&status, &priority, &source, &t.DueAt, &t.Version, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return task.Task{}, err
	}
	t.Status, t.Priority, t.Source = task.Status(status), task.Priority(priority), task.Source(source)
	t.CreatedAt, t.UpdatedAt = t.CreatedAt.UTC(), t.UpdatedAt.UTC()
	if t.DueAt != nil {
		d := t.DueAt.UTC()
		t.DueAt = &d
	}
	return t, nil
}

// taskSnapshot is the persisted form of a task inside an idempotency record.
type taskSnapshot struct {
	ID          uuid.UUID  `json:"id"`
	WorkspaceID uuid.UUID  `json:"workspace_id"`
	MeetingID   *uuid.UUID `json:"meeting_id"`
	Title       string     `json:"title"`
	Description *string    `json:"description"`
	AssigneeID  *uuid.UUID `json:"assignee_id"`
	Status      string     `json:"status"`
	Priority    string     `json:"priority"`
	Source      string     `json:"source"`
	DueAt       *time.Time `json:"due_at"`
	Version     int        `json:"version"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func toSnapshot(t task.Task) taskSnapshot {
	return taskSnapshot{
		ID: t.ID, WorkspaceID: t.WorkspaceID, MeetingID: t.MeetingID, Title: t.Title,
		Description: t.Description, AssigneeID: t.AssigneeID, Status: string(t.Status),
		Priority: string(t.Priority), Source: string(t.Source), DueAt: t.DueAt,
		Version: t.Version, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
	}
}

func (s taskSnapshot) toTask() task.Task {
	return task.Task{
		ID: s.ID, WorkspaceID: s.WorkspaceID, MeetingID: s.MeetingID, Title: s.Title,
		Description: s.Description, AssigneeID: s.AssigneeID, Status: task.Status(s.Status),
		Priority: task.Priority(s.Priority), Source: task.Source(s.Source), DueAt: s.DueAt,
		Version: s.Version, CreatedAt: s.CreatedAt.UTC(), UpdatedAt: s.UpdatedAt.UTC(),
	}
}

// NewPool creates a connection pool. Pool size can be tuned with the
// pool_max_conns parameter in DATABASE_URL.
func NewPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	cfg.ConnConfig.ConnectTimeout = 5 * time.Second
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}
	return pool, nil
}
