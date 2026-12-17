package task

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// OperationCreate scopes idempotency keys to the create operation.
const OperationCreate = "create_task"

// List pagination bounds.
const (
	DefaultListLimit = 20
	MaxListLimit     = 100
	MaxListOffset    = 10000
)

// Position is a keyset position in the list order (created_at DESC, id DESC):
// the sort key of the last task of a page.
type Position struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

// ListFilter selects tasks within a workspace. Nil fields do not filter.
type ListFilter struct {
	Status     *Status
	Priority   *Priority
	MeetingID  *uuid.UUID
	AssigneeID *uuid.UUID
	Limit      int
	Offset     int
	// After, when set, selects only tasks strictly after this position in the
	// list order (keyset pagination). It cannot be combined with Offset.
	After *Position
}

func (f ListFilter) validate() error {
	var verr ValidationError
	if f.Limit < 1 || f.Limit > MaxListLimit {
		verr.Add("limit", fmt.Sprintf("must be between 1 and %d", MaxListLimit))
	}
	if f.Offset < 0 || f.Offset > MaxListOffset {
		verr.Add("offset", fmt.Sprintf("must be between 0 and %d", MaxListOffset))
	}
	if f.After != nil {
		if f.Offset != 0 {
			verr.Add("offset", "must not be combined with a cursor")
		}
		if f.After.ID == uuid.Nil || f.After.CreatedAt.IsZero() {
			verr.Add("cursor", "is not a valid list position")
		}
	}
	return verr.OrNil()
}

// Page is one page of a task list.
type Page struct {
	Items   []Task
	Limit   int
	Offset  int
	HasMore bool
	// Next is the position of the last item when HasMore is true, else nil.
	// Passing it as ListFilter.After (with the same filters) yields the next page.
	Next *Position
}

// IdempotentCreate is the outcome of a keyed create.
type IdempotentCreate struct {
	// Task is the newly created task, or the original snapshot on replay.
	Task Task
	// RequestHash is the hash stored with the key (the original one on replay).
	RequestHash []byte
	Replayed    bool
}

// Store is the persistence port required by Service. Every method is scoped
// by workspace; implementations must guarantee the atomicity described below.
//
// Mutating methods receive the domain event describing the change and must
// persist it in the same transaction as the change (transactional outbox):
// the event is stored if and only if the mutation commits. No event may be
// stored when the mutation is rejected (no row matched, conflict, constraint
// violation) or when a keyed create is replayed.
type Store interface {
	// Create inserts t and records e atomically.
	Create(ctx context.Context, t Task, e Event) error
	// CreateIdempotent atomically reserves (workspace, operation, key), inserts t
	// and records e. If the key already exists it returns the stored snapshot
	// with Replayed=true and creates nothing: no task and no event.
	CreateIdempotent(ctx context.Context, t Task, e Event, operation, key string, requestHash []byte) (IdempotentCreate, error)
	Get(ctx context.Context, workspaceID, id uuid.UUID) (Task, error)
	// List returns at most f.Limit rows ordered by created_at DESC, id DESC,
	// starting strictly after f.After when it is set.
	List(ctx context.Context, workspaceID uuid.UUID, f ListFilter) ([]Task, error)
	// UpdateIfVersion persists t and records e only if the stored version
	// equals expectedVersion. Returns ErrNotFound or ErrVersionMismatch when no
	// row matched; then nothing is written.
	UpdateIfVersion(ctx context.Context, t Task, expectedVersion int, e Event) (Task, error)
	// DeleteIfVersion deletes the task and records e only if the stored
	// version equals expectedVersion; otherwise it behaves like UpdateIfVersion.
	DeleteIfVersion(ctx context.Context, workspaceID, id uuid.UUID, expectedVersion int, e Event) error
}

// Service implements the task use cases.
type Service struct {
	store Store
	now   func() time.Time
	newID func() uuid.UUID
}

// NewService wires the use cases. now and newID are injectable for tests.
func NewService(store Store, now func() time.Time, newID func() uuid.UUID) *Service {
	return &Service{store: store, now: now, newID: newID}
}

// Create creates a task. With a non-empty idempotencyKey, a retry with the same
// normalized input replays the original task snapshot (replayed=true); a retry
// with different input fails with ErrIdempotencyConflict.
func (s *Service) Create(ctx context.Context, workspaceID uuid.UUID, params CreateParams, idempotencyKey string) (t Task, replayed bool, err error) {
	normalized, err := params.Normalize()
	if err != nil {
		return Task{}, false, err
	}
	t = newFromNormalized(s.newID(), workspaceID, normalized, s.now())
	event := NewTaskCreated(s.newID(), t)
	if idempotencyKey == "" {
		if err := s.store.Create(ctx, t, event); err != nil {
			return Task{}, false, err
		}
		return t, false, nil
	}

	hash, err := RequestHash(normalized)
	if err != nil {
		return Task{}, false, err
	}
	// On replay the store discards t and event: a replay records no event.
	res, err := s.store.CreateIdempotent(ctx, t, event, OperationCreate, idempotencyKey, hash)
	if err != nil {
		return Task{}, false, err
	}
	if res.Replayed && !bytes.Equal(res.RequestHash, hash) {
		return Task{}, false, ErrIdempotencyConflict
	}
	return res.Task, res.Replayed, nil
}

// Get returns a task from the caller's workspace.
func (s *Service) Get(ctx context.Context, workspaceID, id uuid.UUID) (Task, error) {
	return s.store.Get(ctx, workspaceID, id)
}

// List returns a page of tasks. A zero Limit means DefaultListLimit; Limit
// above MaxListLimit, Offset outside [0, MaxListOffset] or an After position
// combined with a non-zero Offset is a ValidationError. Results are always
// scoped to workspaceID, whatever position is given.
func (s *Service) List(ctx context.Context, workspaceID uuid.UUID, f ListFilter) (Page, error) {
	if f.Limit == 0 {
		f.Limit = DefaultListLimit
	}
	if err := f.validate(); err != nil {
		return Page{}, err
	}
	if f.After != nil {
		after := Position{CreatedAt: NormalizeTime(f.After.CreatedAt), ID: f.After.ID}
		f.After = &after
	}
	limit := f.Limit
	f.Limit = limit + 1 // fetch one extra row to derive HasMore
	items, err := s.store.List(ctx, workspaceID, f)
	if err != nil {
		return Page{}, err
	}
	page := Page{Items: items, Limit: limit, Offset: f.Offset}
	if len(items) > limit {
		page.Items = items[:limit]
		page.HasMore = true
		last := page.Items[limit-1]
		page.Next = &Position{CreatedAt: last.CreatedAt, ID: last.ID}
	}
	return page, nil
}

// Update applies a patch if expectedVersion is current. Error precedence:
// validation, not found, stale version, invalid transition.
func (s *Service) Update(ctx context.Context, workspaceID, id uuid.UUID, expectedVersion int, p Patch) (Task, error) {
	if err := p.Validate(); err != nil {
		return Task{}, err
	}
	current, err := s.store.Get(ctx, workspaceID, id)
	if err != nil {
		return Task{}, err
	}
	if current.Version != expectedVersion {
		return Task{}, ErrVersionMismatch
	}
	next, err := current.apply(p, s.now()) // p was validated above
	if err != nil {
		return Task{}, err
	}
	// The conditional write is the real guard; the check above only gives an
	// early, cheaper answer. The event is only stored if that write succeeds.
	return s.store.UpdateIfVersion(ctx, next, expectedVersion, NewTaskUpdated(s.newID(), next, p))
}

// Delete hard-deletes a task if expectedVersion is current, recording a
// TaskDeleted event for the deleted version.
func (s *Service) Delete(ctx context.Context, workspaceID, id uuid.UUID, expectedVersion int) error {
	event := NewTaskDeleted(s.newID(), workspaceID, id, expectedVersion, s.now())
	return s.store.DeleteIfVersion(ctx, workspaceID, id, expectedVersion, event)
}

// hashInput is the deterministic, typed representation of a normalized create
// request. encoding/json emits struct fields in declaration order.
type hashInput struct {
	Operation   string  `json:"operation"`
	MeetingID   *string `json:"meeting_id"`
	Title       string  `json:"title"`
	Description *string `json:"description"`
	AssigneeID  *string `json:"assignee_id"`
	Priority    string  `json:"priority"`
	Source      string  `json:"source"`
	DueAt       *string `json:"due_at"`
}

// RequestHash returns SHA-256 over the normalized create parameters.
// p must already be normalized.
func RequestHash(p CreateParams) ([]byte, error) {
	in := hashInput{
		Operation:   OperationCreate,
		MeetingID:   uuidString(p.MeetingID),
		Title:       p.Title,
		Description: p.Description,
		AssigneeID:  uuidString(p.AssigneeID),
		Priority:    string(p.Priority),
		Source:      string(p.Source),
	}
	if p.DueAt != nil {
		s := p.DueAt.UTC().Format(time.RFC3339Nano)
		in.DueAt = &s
	}
	b, err := json.Marshal(in)
	if err != nil {
		return nil, fmt.Errorf("encode request hash input: %w", err)
	}
	sum := sha256.Sum256(b)
	return sum[:], nil
}

func uuidString(id *uuid.UUID) *string {
	if id == nil {
		return nil
	}
	s := id.String()
	return &s
}
