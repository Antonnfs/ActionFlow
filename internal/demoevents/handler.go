package demoevents

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
)

const workspaceHeader = "X-Workspace-ID"

// Reader is the read port of the handler.
type Reader interface {
	ListByTask(ctx context.Context, workspaceID, taskID uuid.UUID) ([]Event, error)
}

type handler struct {
	reader Reader
	log    *slog.Logger
}

// NewHandler serves GET /demo/events?task_id=... and GET /health/live.
//
// INSECURE: like the service's DEV_AUTH adapter it trusts X-Workspace-ID.
// Local demos only.
func NewHandler(reader Reader, log *slog.Logger) http.Handler {
	h := &handler{reader: reader, log: log}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /demo/events", h.list)
	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, "application/json", map[string]string{"status": "ok"})
	})
	return mux
}

type eventResponse struct {
	EventID    string   `json:"event_id"`
	TaskID     string   `json:"task_id"`
	EventType  string   `json:"event_type"`
	Version    int      `json:"version"`
	OccurredAt string   `json:"occurred_at"`
	Fields     []string `json:"fields"`
	Published  bool     `json:"published"`
}

func (h *handler) list(w http.ResponseWriter, r *http.Request) {
	requestID := newRequestID()
	w.Header().Set("X-Request-ID", requestID)

	workspaces := r.Header.Values(workspaceHeader)
	if len(workspaces) == 0 {
		writeProblem(w, r, requestID, http.StatusUnauthorized, "unauthenticated", "workspace identity is required")
		return
	}
	workspaceID, ok := parseUUID(workspaces)
	if !ok {
		writeProblem(w, r, requestID, http.StatusBadRequest, "bad-request", workspaceHeader+" must be a single non-nil UUID")
		return
	}
	taskID, ok := parseUUID(r.URL.Query()["task_id"])
	if !ok {
		writeProblem(w, r, requestID, http.StatusBadRequest, "bad-request", "task_id must be a single non-nil UUID")
		return
	}

	events, err := h.reader.ListByTask(r.Context(), workspaceID, taskID)
	if err != nil {
		h.log.ErrorContext(r.Context(), "list events failed", "request_id", requestID, "error", err)
		writeProblem(w, r, requestID, http.StatusInternalServerError, "internal", "an unexpected error occurred")
		return
	}
	items := make([]eventResponse, len(events))
	for i, e := range events {
		items[i] = eventResponse{
			EventID: e.ID.String(), TaskID: e.TaskID.String(), EventType: e.Type, Version: e.Version,
			OccurredAt: e.OccurredAt.UTC().Format(time.RFC3339Nano), Fields: append([]string{}, e.Fields...),
			Published: e.Published,
		}
	}
	writeJSON(w, http.StatusOK, "application/json", map[string]any{"items": items})
}

// parseUUID accepts exactly one canonical, non-nil UUID.
func parseUUID(values []string) (uuid.UUID, bool) {
	if len(values) != 1 || len(values[0]) != 36 {
		return uuid.UUID{}, false
	}
	id, err := uuid.Parse(values[0])
	return id, err == nil && id != uuid.Nil
}

func newRequestID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// writeProblem uses the error shape of the ActionFlow API (RFC 9457).
func writeProblem(w http.ResponseWriter, r *http.Request, requestID string, status int, slug, detail string) {
	writeJSON(w, status, "application/problem+json", map[string]any{
		"type": "urn:actionflow:problem:" + slug, "title": http.StatusText(status), "status": status,
		"detail": detail, "instance": r.URL.Path, "request_id": requestID,
	})
}

func writeJSON(w http.ResponseWriter, status int, contentType string, v any) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
