// Package httpapi is the HTTP transport adapter: routing, DTOs, transport
// validation and problem+json error mapping.
package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"actionflow/internal/task"
)

const (
	defaultLimit         = 20
	maxLimit             = 100
	maxOffset            = 10000
	maxIdempotencyKey    = 128
	readinessTimeout     = 2 * time.Second
	idempotencyKeyHeader = "Idempotency-Key"
)

// Pinger checks database connectivity for readiness.
type Pinger interface {
	Ping(ctx context.Context) error
}

// API holds the HTTP handlers and their dependencies.
type API struct {
	svc  *task.Service
	auth Authenticator
	db   Pinger
	log  *slog.Logger
}

// NewHandler builds the complete HTTP handler including middleware.
func NewHandler(svc *task.Service, auth Authenticator, db Pinger, log *slog.Logger) http.Handler {
	a := &API{svc: svc, auth: auth, db: db, log: log}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", a.live)
	mux.HandleFunc("GET /health/ready", a.ready)
	mux.HandleFunc("POST /v1/tasks", a.requireWorkspace(a.createTask))
	mux.HandleFunc("GET /v1/tasks", a.requireWorkspace(a.listTasks))
	mux.HandleFunc("GET /v1/tasks/{id}", a.requireWorkspace(a.getTask))
	mux.HandleFunc("PATCH /v1/tasks/{id}", a.requireWorkspace(a.patchTask))
	mux.HandleFunc("DELETE /v1/tasks/{id}", a.requireWorkspace(a.deleteTask))
	// Method-less patterns are less specific than the ones above, so they only
	// catch unsupported methods on known paths.
	mux.HandleFunc("/v1/tasks", methodNotAllowed("GET, HEAD, POST"))
	mux.HandleFunc("/v1/tasks/{id}", methodNotAllowed("GET, HEAD, PATCH, DELETE"))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeProblem(w, r, newProblem(http.StatusNotFound, "not-found", "resource not found"))
	})
	return withObservability(log, mux)
}

func methodNotAllowed(allow string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", allow)
		writeProblem(w, r, newProblem(http.StatusMethodNotAllowed, "method-not-allowed", "method not allowed"))
	}
}

func (a *API) live(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *API) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), readinessTimeout)
	defer cancel()
	if err := a.db.Ping(ctx); err != nil {
		a.log.WarnContext(r.Context(), "readiness check failed", "request_id", requestIDFrom(r.Context()), "error", err)
		writeProblem(w, r, newProblem(http.StatusServiceUnavailable, "not-ready", "database is unavailable"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// taskResponse is the public task representation.
type taskResponse struct {
	ID          string  `json:"id"`
	WorkspaceID string  `json:"workspace_id"`
	MeetingID   *string `json:"meeting_id"`
	Title       string  `json:"title"`
	Description *string `json:"description"`
	AssigneeID  *string `json:"assignee_id"`
	Status      string  `json:"status"`
	Priority    string  `json:"priority"`
	Source      string  `json:"source"`
	DueAt       *string `json:"due_at"`
	Version     int     `json:"version"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

func toResponse(t task.Task) taskResponse {
	resp := taskResponse{
		ID:          t.ID.String(),
		WorkspaceID: t.WorkspaceID.String(),
		Title:       t.Title,
		Description: t.Description,
		Status:      string(t.Status),
		Priority:    string(t.Priority),
		Source:      string(t.Source),
		Version:     t.Version,
		CreatedAt:   formatTime(t.CreatedAt),
		UpdatedAt:   formatTime(t.UpdatedAt),
	}
	if t.MeetingID != nil {
		s := t.MeetingID.String()
		resp.MeetingID = &s
	}
	if t.AssigneeID != nil {
		s := t.AssigneeID.String()
		resp.AssigneeID = &s
	}
	if t.DueAt != nil {
		s := formatTime(*t.DueAt)
		resp.DueAt = &s
	}
	return resp
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func etag(version int) string { return `"` + strconv.Itoa(version) + `"` }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeTask(w http.ResponseWriter, status int, t task.Task) {
	w.Header().Set("ETag", etag(t.Version))
	writeJSON(w, status, toResponse(t))
}

type createRequest struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
	MeetingID   *string `json:"meeting_id"`
	AssigneeID  *string `json:"assignee_id"`
	Priority    *string `json:"priority"`
	Source      *string `json:"source"`
	DueAt       *string `json:"due_at"`
}

func (a *API) createTask(w http.ResponseWriter, r *http.Request) {
	key, prob := idempotencyKey(r)
	if prob != nil {
		writeProblem(w, r, prob)
		return
	}
	var req createRequest
	if prob := decodeJSONBody(w, r, &req); prob != nil {
		writeProblem(w, r, prob)
		return
	}

	var fe fieldErrors
	params := task.CreateParams{
		Description: req.Description,
		MeetingID:   fe.uuidField("meeting_id", req.MeetingID),
		AssigneeID:  fe.uuidField("assignee_id", req.AssigneeID),
		DueAt:       fe.timeField("due_at", req.DueAt),
	}
	if req.Title == nil {
		fe.add("title", "is required")
	} else {
		params.Title = *req.Title
	}
	if req.Priority != nil {
		params.Priority = task.Priority(*req.Priority)
		if !params.Priority.Valid() {
			fe.add("priority", "must be one of: low, normal, high")
		}
	}
	if req.Source != nil {
		params.Source = task.Source(*req.Source)
		if !params.Source.Valid() {
			fe.add("source", "must be one of: manual, ai")
		}
	}
	if len(fe) > 0 {
		writeProblem(w, r, validationProblem(fe...))
		return
	}

	t, _, err := a.svc.Create(r.Context(), workspaceFrom(r.Context()), params, key)
	if err != nil {
		writeError(w, r, a.log, err)
		return
	}
	// A replay re-renders the original snapshot, so status, Location, ETag
	// and body equal the original response.
	w.Header().Set("Location", "/v1/tasks/"+t.ID.String())
	writeTask(w, http.StatusCreated, t)
}

func idempotencyKey(r *http.Request) (string, *problem) {
	values := r.Header.Values(idempotencyKeyHeader)
	switch {
	case len(values) == 0:
		return "", nil
	case len(values) > 1:
		return "", badRequest("Idempotency-Key must be sent once")
	case values[0] == "":
		return "", badRequest("Idempotency-Key must not be empty")
	case len(values[0]) > maxIdempotencyKey:
		return "", badRequest("Idempotency-Key must be at most 128 bytes")
	}
	return values[0], nil
}

func (a *API) getTask(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUID(r.PathValue("id"))
	if !ok {
		writeProblem(w, r, badRequest("task id must be a UUID"))
		return
	}
	t, err := a.svc.Get(r.Context(), workspaceFrom(r.Context()), id)
	if err != nil {
		writeError(w, r, a.log, err)
		return
	}
	writeTask(w, http.StatusOK, t)
}

type listResponse struct {
	Items   []taskResponse `json:"items"`
	Limit   int            `json:"limit"`
	Offset  int            `json:"offset"`
	HasMore bool           `json:"has_more"`
}

var listParams = map[string]bool{
	"status": true, "priority": true, "meeting_id": true, "assignee_id": true, "limit": true, "offset": true,
}

func (a *API) listTasks(w http.ResponseWriter, r *http.Request) {
	f, prob := parseListQuery(r.URL.Query())
	if prob != nil {
		writeProblem(w, r, prob)
		return
	}
	page, err := a.svc.List(r.Context(), workspaceFrom(r.Context()), f)
	if err != nil {
		writeError(w, r, a.log, err)
		return
	}
	resp := listResponse{Items: make([]taskResponse, len(page.Items)), Limit: page.Limit, Offset: page.Offset, HasMore: page.HasMore}
	for i, t := range page.Items {
		resp.Items[i] = toResponse(t)
	}
	writeJSON(w, http.StatusOK, resp)
}

func parseListQuery(q url.Values) (task.ListFilter, *problem) {
	f := task.ListFilter{Limit: defaultLimit}
	for name, values := range q {
		if !listParams[name] {
			return f, badRequest("unknown query parameter " + strconv.Quote(name))
		}
		if len(values) != 1 {
			return f, badRequest("query parameter " + strconv.Quote(name) + " must be given once")
		}
	}
	if v, ok := q["status"]; ok {
		s := task.Status(v[0])
		if !s.Valid() {
			return f, badRequest("status must be one of: pending, in_progress, completed, cancelled")
		}
		f.Status = &s
	}
	if v, ok := q["priority"]; ok {
		p := task.Priority(v[0])
		if !p.Valid() {
			return f, badRequest("priority must be one of: low, normal, high")
		}
		f.Priority = &p
	}
	for _, name := range []string{"meeting_id", "assignee_id"} {
		v, ok := q[name]
		if !ok {
			continue
		}
		id, valid := parseUUID(v[0])
		if !valid {
			return f, badRequest(name + " must be a UUID")
		}
		if name == "meeting_id" {
			f.MeetingID = &id
		} else {
			f.AssigneeID = &id
		}
	}
	if v, ok := q["limit"]; ok {
		n, err := strconv.Atoi(v[0])
		if err != nil || n < 1 || n > maxLimit {
			return f, badRequest("limit must be an integer between 1 and 100")
		}
		f.Limit = n
	}
	if v, ok := q["offset"]; ok {
		n, err := strconv.Atoi(v[0])
		if err != nil || n < 0 || n > maxOffset {
			return f, badRequest("offset must be an integer between 0 and 10000")
		}
		f.Offset = n
	}
	return f, nil
}

type patchRequest struct {
	Title       optionalString `json:"title"`
	Description optionalString `json:"description"`
	AssigneeID  optionalString `json:"assignee_id"`
	Priority    optionalString `json:"priority"`
	Status      optionalString `json:"status"`
	DueAt       optionalString `json:"due_at"`
}

func (a *API) patchTask(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUID(r.PathValue("id"))
	if !ok {
		writeProblem(w, r, badRequest("task id must be a UUID"))
		return
	}
	var req patchRequest
	if prob := decodeJSONBody(w, r, &req); prob != nil {
		writeProblem(w, r, prob)
		return
	}
	version, prob := ifMatchVersion(r)
	if prob != nil {
		writeProblem(w, r, prob)
		return
	}

	var (
		fe    fieldErrors
		patch task.Patch
	)
	required := func(field string, o optionalString) *string {
		if o.Null {
			fe.add(field, "must not be null")
			return nil
		}
		if o.Set {
			return &o.Value
		}
		return nil
	}
	patch.Title = required("title", req.Title)
	if p := required("priority", req.Priority); p != nil {
		v := task.Priority(*p)
		patch.Priority = &v
	}
	if s := required("status", req.Status); s != nil {
		v := task.Status(*s)
		patch.Status = &v
	}
	if req.Description.Set {
		patch.Description = task.Nullable[string]{Set: true, Value: req.Description.ptr()}
	}
	if req.AssigneeID.Set {
		patch.AssigneeID.Set = true
		patch.AssigneeID.Value = fe.uuidField("assignee_id", req.AssigneeID.ptr())
	}
	if req.DueAt.Set {
		patch.DueAt.Set = true
		patch.DueAt.Value = fe.timeField("due_at", req.DueAt.ptr())
	}
	if len(fe) > 0 {
		writeProblem(w, r, validationProblem(fe...))
		return
	}

	t, err := a.svc.Update(r.Context(), workspaceFrom(r.Context()), id, version, patch)
	if err != nil {
		writeError(w, r, a.log, err)
		return
	}
	writeTask(w, http.StatusOK, t)
}

func (a *API) deleteTask(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUID(r.PathValue("id"))
	if !ok {
		writeProblem(w, r, badRequest("task id must be a UUID"))
		return
	}
	version, prob := ifMatchVersion(r)
	if prob != nil {
		writeProblem(w, r, prob)
		return
	}
	if err := a.svc.Delete(r.Context(), workspaceFrom(r.Context()), id, version); err != nil {
		writeError(w, r, a.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ifMatchVersion parses If-Match. Only a single strong ETag holding a positive
// integer is supported; wildcard, weak and multiple tags are rejected with 400.
func ifMatchVersion(r *http.Request) (int, *problem) {
	values := r.Header.Values("If-Match")
	if len(values) == 0 {
		return 0, newProblem(http.StatusPreconditionRequired, "precondition-required",
			"If-Match header with the task ETag is required")
	}
	v := strings.TrimSpace(values[0])
	switch {
	case len(values) > 1 || strings.Contains(v, ","):
		return 0, badRequest("If-Match must contain exactly one entity tag")
	case v == "*":
		return 0, badRequest("If-Match wildcard is not supported")
	case strings.HasPrefix(v, "W/"):
		return 0, badRequest("weak entity tags are not supported in If-Match")
	}
	if len(v) < 3 || v[0] != '"' || v[len(v)-1] != '"' {
		return 0, badRequest(`If-Match must be a quoted entity tag such as "1"`)
	}
	n, err := strconv.ParseInt(v[1:len(v)-1], 10, 32)
	if err != nil || n < 1 || strings.HasPrefix(v[1:], "+") {
		return 0, badRequest("If-Match entity tag must be a positive integer version")
	}
	return int(n), nil
}
