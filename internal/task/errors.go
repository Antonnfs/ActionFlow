package task

import (
	"errors"
	"fmt"
	"strings"
)

var (
	// ErrNotFound means the task does not exist in the caller's workspace.
	ErrNotFound = errors.New("task not found")
	// ErrVersionMismatch means the expected version is stale.
	ErrVersionMismatch = errors.New("task version does not match")
	// ErrIdempotencyConflict means an idempotency key was reused with a different request.
	ErrIdempotencyConflict = errors.New("idempotency key reused with a different request")
)

// FieldError describes one invalid input field. Field uses the JSON field name.
type FieldError struct {
	Field   string
	Message string
}

// ValidationError aggregates field-level validation failures.
type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		parts[i] = f.Field + ": " + f.Message
	}
	return "validation failed: " + strings.Join(parts, "; ")
}

// Add records a field error.
func (e *ValidationError) Add(field, message string) {
	e.Fields = append(e.Fields, FieldError{Field: field, Message: message})
}

// OrNil returns e if it holds field errors, otherwise nil.
func (e *ValidationError) OrNil() error {
	if len(e.Fields) == 0 {
		return nil
	}
	return e
}

// TransitionError reports a forbidden status transition.
type TransitionError struct {
	From, To Status
}

func (e *TransitionError) Error() string {
	return fmt.Sprintf("status transition %s -> %s is not allowed", e.From, e.To)
}
