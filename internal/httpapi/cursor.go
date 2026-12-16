package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"

	"actionflow/internal/task"
)

const (
	cursorVersion = 1
	// maxCursorBytes bounds the encoded cursor accepted from clients. Cursors
	// issued by this service are well below it (about 150 bytes).
	maxCursorBytes = 512
)

// cursorToken is the JSON inside an opaque list cursor. It is not signed:
// tampering can only move the position within the caller's own workspace,
// because every list query is scoped by the authenticated workspace.
type cursorToken struct {
	V         int    `json:"v"`
	CreatedAt string `json:"t"`
	ID        string `json:"id"`
	// Filter fingerprints the filters the cursor was issued for, so a cursor
	// cannot silently be reused with different filters.
	Filter string `json:"f"`
}

// encodeCursor returns the opaque cursor for continuing after p under the
// filters of f: base64url (no padding) of a small versioned JSON object.
func encodeCursor(p task.Position, f task.ListFilter) string {
	b, _ := json.Marshal(cursorToken{ // cannot fail: only string and int fields
		V:         cursorVersion,
		CreatedAt: task.NormalizeTime(p.CreatedAt).Format(time.RFC3339Nano),
		ID:        p.ID.String(),
		Filter:    filterFingerprint(f),
	})
	return base64.RawURLEncoding.EncodeToString(b)
}

// decodeCursor parses and validates a client cursor against the filters of
// the current request. Every failure is a 400 problem.
func decodeCursor(s string, f task.ListFilter) (task.Position, *problem) {
	invalid := func(detail string) (task.Position, *problem) {
		return task.Position{}, badRequest("cursor " + detail + "; restart from the first page")
	}
	switch {
	case s == "":
		return invalid("must not be empty")
	case len(s) > maxCursorBytes:
		return invalid("is too long")
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(s)
	if err != nil {
		return invalid("is malformed")
	}
	var tok cursorToken
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&tok); err != nil {
		return invalid("is malformed")
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return invalid("is malformed")
	}
	if tok.V != cursorVersion {
		return invalid("has an unsupported version")
	}
	createdAt, err := time.Parse(time.RFC3339Nano, tok.CreatedAt)
	if err != nil {
		return invalid("has an invalid position")
	}
	id, ok := parseUUID(tok.ID)
	if !ok {
		return invalid("has an invalid position")
	}
	if tok.Filter != filterFingerprint(f) {
		return invalid("was issued for different filters")
	}
	return task.Position{CreatedAt: createdAt, ID: id}, nil
}

// filterFingerprint is a short, deterministic digest of the active list
// filters (not limit or offset, which may change between pages).
func filterFingerprint(f task.ListFilter) string {
	var b strings.Builder
	field := func(name, value string) {
		b.WriteString(name)
		b.WriteByte('=')
		b.WriteString(value)
		b.WriteByte('\n')
	}
	field("status", deref(f.Status))
	field("priority", deref(f.Priority))
	field("meeting_id", uuidOrEmpty(f.MeetingID))
	field("assignee_id", uuidOrEmpty(f.AssigneeID))
	sum := sha256.Sum256([]byte(b.String()))
	return base64.RawURLEncoding.EncodeToString(sum[:12])
}

func deref[T ~string](v *T) string {
	if v == nil {
		return ""
	}
	return string(*v)
}

func uuidOrEmpty(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return id.String()
}
