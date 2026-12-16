// Package task holds the action item domain model, its invariants and use cases.
// It must not depend on HTTP or PostgreSQL packages.
package task

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Status is the task lifecycle state.
type Status string

const (
	StatusPending    Status = "pending"
	StatusInProgress Status = "in_progress"
	StatusCompleted  Status = "completed"
	StatusCancelled  Status = "cancelled"
)

// Valid reports whether s is a known status.
func (s Status) Valid() bool {
	switch s {
	case StatusPending, StatusInProgress, StatusCompleted, StatusCancelled:
		return true
	}
	return false
}

// CanTransitionTo reports whether s may change to next. Repeating the same
// status is always allowed; completed and cancelled are otherwise terminal.
func (s Status) CanTransitionTo(next Status) bool {
	if s == next {
		return true
	}
	switch s {
	case StatusPending:
		return next == StatusInProgress || next == StatusCompleted || next == StatusCancelled
	case StatusInProgress:
		return next == StatusCompleted || next == StatusCancelled
	}
	return false
}

// Priority is the task priority.
type Priority string

const (
	PriorityLow    Priority = "low"
	PriorityNormal Priority = "normal"
	PriorityHigh   Priority = "high"
)

// Valid reports whether p is a known priority.
func (p Priority) Valid() bool {
	return p == PriorityLow || p == PriorityNormal || p == PriorityHigh
}

// Source records how the task was created.
type Source string

const (
	SourceManual Source = "manual"
	SourceAI     Source = "ai"
)

// Valid reports whether s is a known source.
func (s Source) Valid() bool {
	return s == SourceManual || s == SourceAI
}

const (
	MaxTitleLength       = 200
	MaxDescriptionLength = 5000
)

// Task is an action item arising from a meeting.
type Task struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	MeetingID   *uuid.UUID
	Title       string
	Description *string
	AssigneeID  *uuid.UUID
	Status      Status
	Priority    Priority
	Source      Source
	DueAt       *time.Time
	Version     int
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// CreateParams is the client-controllable input for a new task.
// Zero values for Priority and Source mean "use the default".
type CreateParams struct {
	MeetingID   *uuid.UUID
	Title       string
	Description *string
	AssigneeID  *uuid.UUID
	Priority    Priority
	Source      Source
	DueAt       *time.Time
}

// Normalize applies defaults, trims the title and normalises timestamps to
// UTC microseconds (PostgreSQL precision), then validates the result.
func (p CreateParams) Normalize() (CreateParams, error) {
	p.Title = strings.TrimSpace(p.Title)
	if p.Priority == "" {
		p.Priority = PriorityNormal
	}
	if p.Source == "" {
		p.Source = SourceManual
	}
	p.DueAt = normalizeTimePtr(p.DueAt)

	var verr ValidationError
	validateTitle(&verr, p.Title)
	validateDescription(&verr, p.Description)
	if !p.Priority.Valid() {
		verr.Add("priority", "must be one of: low, normal, high")
	}
	if !p.Source.Valid() {
		verr.Add("source", "must be one of: manual, ai")
	} else if p.Source == SourceAI && p.MeetingID == nil {
		verr.Add("meeting_id", "is required when source is ai")
	}
	return p, verr.OrNil()
}

// New builds a valid task in the pending state at version 1.
func New(id, workspaceID uuid.UUID, params CreateParams, now time.Time) (Task, error) {
	p, err := params.Normalize()
	if err != nil {
		return Task{}, err
	}
	return newFromNormalized(id, workspaceID, p, now), nil
}

// newFromNormalized builds a task from params that Normalize already accepted.
func newFromNormalized(id, workspaceID uuid.UUID, p CreateParams, now time.Time) Task {
	now = NormalizeTime(now)
	return Task{
		ID:          id,
		WorkspaceID: workspaceID,
		MeetingID:   p.MeetingID,
		Title:       p.Title,
		Description: p.Description,
		AssigneeID:  p.AssigneeID,
		Status:      StatusPending,
		Priority:    p.Priority,
		Source:      p.Source,
		DueAt:       p.DueAt,
		Version:     1,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

// Nullable is an optional patch value that can also be explicitly cleared.
// Set=false: leave unchanged. Set=true, Value=nil: clear. Otherwise assign *Value.
type Nullable[T any] struct {
	Set   bool
	Value *T
}

// Patch is a partial update. Nil pointers for required fields mean "unchanged".
type Patch struct {
	Title       *string
	Description Nullable[string]
	AssigneeID  Nullable[uuid.UUID]
	Priority    *Priority
	Status      *Status
	DueAt       Nullable[time.Time]
}

// IsEmpty reports whether the patch changes no field.
func (p Patch) IsEmpty() bool {
	return p.Title == nil && !p.Description.Set && !p.AssigneeID.Set &&
		p.Priority == nil && p.Status == nil && !p.DueAt.Set
}

// Validate checks patch values that do not depend on the current task state.
func (p Patch) Validate() error {
	var verr ValidationError
	if p.IsEmpty() {
		verr.Add("", "patch must contain at least one field")
		return &verr
	}
	if p.Title != nil {
		validateTitle(&verr, strings.TrimSpace(*p.Title))
	}
	if p.Description.Set {
		validateDescription(&verr, p.Description.Value)
	}
	if p.Priority != nil && !p.Priority.Valid() {
		verr.Add("priority", "must be one of: low, normal, high")
	}
	if p.Status != nil && !p.Status.Valid() {
		verr.Add("status", "must be one of: pending, in_progress, completed, cancelled")
	}
	return verr.OrNil()
}

// Apply returns the task with the patch applied. Every successful apply
// increments the version, even when submitted values equal current ones.
func (t Task) Apply(p Patch, now time.Time) (Task, error) {
	if err := p.Validate(); err != nil {
		return Task{}, err
	}
	return t.apply(p, now)
}

// apply is Apply for a patch that already passed Validate.
func (t Task) apply(p Patch, now time.Time) (Task, error) {
	if p.Status != nil && !t.Status.CanTransitionTo(*p.Status) {
		return Task{}, &TransitionError{From: t.Status, To: *p.Status}
	}
	if p.Title != nil {
		t.Title = strings.TrimSpace(*p.Title)
	}
	if p.Description.Set {
		t.Description = p.Description.Value
	}
	if p.AssigneeID.Set {
		t.AssigneeID = p.AssigneeID.Value
	}
	if p.Priority != nil {
		t.Priority = *p.Priority
	}
	if p.Status != nil {
		t.Status = *p.Status
	}
	if p.DueAt.Set {
		t.DueAt = normalizeTimePtr(p.DueAt.Value)
	}
	t.Version++
	t.UpdatedAt = NormalizeTime(now)
	return t, nil
}

// NormalizeTime converts t to UTC truncated to microseconds, matching
// PostgreSQL timestamptz precision so stored and returned values agree.
func NormalizeTime(t time.Time) time.Time {
	return t.UTC().Truncate(time.Microsecond)
}

func normalizeTimePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	n := NormalizeTime(*t)
	return &n
}

func validateTitle(verr *ValidationError, title string) {
	n := utf8.RuneCountInString(title)
	switch {
	case n == 0:
		verr.Add("title", "must not be empty")
	case n > MaxTitleLength:
		verr.Add("title", "must be at most 200 characters")
	case strings.ContainsRune(title, 0):
		verr.Add("title", "must not contain NUL characters")
	}
}

func validateDescription(verr *ValidationError, d *string) {
	if d == nil {
		return
	}
	switch {
	case utf8.RuneCountInString(*d) > MaxDescriptionLength:
		verr.Add("description", "must be at most 5000 characters")
	case strings.ContainsRune(*d, 0):
		verr.Add("description", "must not contain NUL characters")
	}
}
