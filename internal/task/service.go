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

// ListFilter selects tasks within a workspace. Nil fields do not filter.
type ListFilter struct {
	Status     *Status
	Priority   *Priority
	MeetingID  *uuid.UUID
	AssigneeID *uuid.UUID
	Limit      int
	Offset     int
}

func (f ListFilter) validate() error {
	var verr ValidationError
	if f.Limit < 1 || f.Limit > MaxListLimit {
		verr.Add("limit", fmt.Sprintf("must be between 1 and %d", MaxListLimit))
	}
	if f.Offset < 0 || f.Offset > MaxListOffset {
		verr.Add("offset", fmt.Sprintf("must be between 0 and %d", MaxListOffset))
	}
	return verr.OrNil()
}

// Page is one page of a task list.
type Page struct {
	Items   []Task
	Limit   int
	Offset  int
	HasMore bool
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
type Store interface {
	Create(ctx context.Context, t Task) error
	// CreateIdempotent atomically reserves (workspace, operation, key) and inserts t.
	// If the key already exists it returns the stored snapshot with Replayed=true
	// and creates nothing.
	CreateIdempotent(ctx context.Context, t Task, operation, key string, requestHash []byte) (IdempotentCreate, error)
	Get(ctx context.Context, workspaceID, id uuid.UUID) (Task, error)
	// List returns at most f.Limit rows ordered by created_at DESC, id DESC.
	List(ctx context.Context, workspaceID uuid.UUID, f ListFilter) ([]Task, error)
	// UpdateIfVersion persists t only if the stored version equals expectedVersion.
	// Returns ErrNotFound or ErrVersionMismatch when no row matched.
	UpdateIfVersion(ctx context.Context, t Task, expectedVersion int) (Task, error)
	// DeleteIfVersion deletes the task only if the stored version equals expectedVersion.
	DeleteIfVersion(ctx context.Context, workspaceID, id uuid.UUID, expectedVersion int) error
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
	if idempotencyKey == "" {
		if err := s.store.Create(ctx, t); err != nil {
			return Task{}, false, err
		}
		return t, false, nil
	}

	hash, err := RequestHash(normalized)
	if err != nil {
		return Task{}, false, err
	}
	res, err := s.store.CreateIdempotent(ctx, t, OperationCreate, idempotencyKey, hash)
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
// above MaxListLimit or Offset outside [0, MaxListOffset] is a ValidationError.
func (s *Service) List(ctx context.Context, workspaceID uuid.UUID, f ListFilter) (Page, error) {
	if f.Limit == 0 {
		f.Limit = DefaultListLimit
	}
	if err := f.validate(); err != nil {
		return Page{}, err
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
	// early, cheaper answer.
	return s.store.UpdateIfVersion(ctx, next, expectedVersion)
}

// Delete hard-deletes a task if expectedVersion is current.
func (s *Service) Delete(ctx context.Context, workspaceID, id uuid.UUID, expectedVersion int) error {
	return s.store.DeleteIfVersion(ctx, workspaceID, id, expectedVersion)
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
