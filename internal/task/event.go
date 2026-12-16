package task

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
)

// EventType names a task domain event.
type EventType string

const (
	EventTaskCreated EventType = "TaskCreated"
	EventTaskUpdated EventType = "TaskUpdated"
	EventTaskDeleted EventType = "TaskDeleted"
)

// AggregateTypeTask is the aggregate type recorded with every task event.
const AggregateTypeTask = "task"

// Event is a thin domain event, persisted to the outbox in the same
// transaction as the task mutation that caused it.
//
// Events deliberately carry no task content (title, description, ...): they
// identify what changed, and consumers fetch the current state through the
// API. This keeps personal data out of the outbox (data minimisation).
type Event struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	AggregateID uuid.UUID
	Type        EventType
	// Version is the task version the event describes: 1 for TaskCreated, the
	// new version for TaskUpdated and the deleted version for TaskDeleted.
	Version    int
	OccurredAt time.Time
	// Fields lists the JSON names of the fields submitted in a PATCH, sorted.
	// Only set for TaskUpdated; names only, never values.
	Fields []string
}

// NewTaskCreated describes the creation of t. It occurs at t.CreatedAt.
func NewTaskCreated(eventID uuid.UUID, t Task) Event {
	return Event{
		ID: eventID, WorkspaceID: t.WorkspaceID, AggregateID: t.ID, Type: EventTaskCreated,
		Version: t.Version, OccurredAt: NormalizeTime(t.CreatedAt),
	}
}

// NewTaskUpdated describes the patch p that produced updated, the task at its
// new version. It occurs at updated.UpdatedAt.
func NewTaskUpdated(eventID uuid.UUID, updated Task, p Patch) Event {
	return Event{
		ID: eventID, WorkspaceID: updated.WorkspaceID, AggregateID: updated.ID, Type: EventTaskUpdated,
		Version: updated.Version, OccurredAt: NormalizeTime(updated.UpdatedAt), Fields: p.FieldNames(),
	}
}

// NewTaskDeleted describes the deletion of task id at version deletedVersion.
func NewTaskDeleted(eventID, workspaceID, id uuid.UUID, deletedVersion int, now time.Time) Event {
	return Event{
		ID: eventID, WorkspaceID: workspaceID, AggregateID: id, Type: EventTaskDeleted,
		Version: deletedVersion, OccurredAt: NormalizeTime(now),
	}
}

// eventPayload is the JSON payload stored with an event. Fields is omitted
// for TaskCreated and TaskDeleted, whose payload is the empty object.
type eventPayload struct {
	Fields []string `json:"fields,omitempty"`
}

// Payload returns the event's JSON payload: {"fields":[...]} for TaskUpdated
// and {} otherwise. It never contains task content.
func (e Event) Payload() ([]byte, error) {
	b, err := json.Marshal(eventPayload{Fields: e.Fields})
	if err != nil {
		return nil, fmt.Errorf("encode event payload: %w", err)
	}
	return b, nil
}

// FieldNames returns the sorted JSON names of the fields the patch sets.
func (p Patch) FieldNames() []string {
	var names []string
	add := func(set bool, name string) {
		if set {
			names = append(names, name)
		}
	}
	add(p.Title != nil, "title")
	add(p.Description.Set, "description")
	add(p.AssigneeID.Set, "assignee_id")
	add(p.Priority != nil, "priority")
	add(p.Status != nil, "status")
	add(p.DueAt.Set, "due_at")
	sort.Strings(names)
	return names
}
