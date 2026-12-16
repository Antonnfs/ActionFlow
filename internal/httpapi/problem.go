package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"actionflow/internal/metrics"
	"actionflow/internal/task"
)

const problemTypePrefix = "urn:actionflow:problem:"

// problem is an RFC 9457 problem details object.
type problem struct {
	Type      string         `json:"type"`
	Title     string         `json:"title"`
	Status    int            `json:"status"`
	Detail    string         `json:"detail,omitempty"`
	Instance  string         `json:"instance,omitempty"`
	RequestID string         `json:"request_id,omitempty"`
	Errors    []problemField `json:"errors,omitempty"`
}

// problemField is a field-level error; Pointer is a JSON Pointer into the request body.
type problemField struct {
	Pointer string `json:"pointer"`
	Detail  string `json:"detail"`
}

func newProblem(status int, slug, detail string) *problem {
	return &problem{
		Type:   problemTypePrefix + slug,
		Title:  http.StatusText(status),
		Status: status,
		Detail: detail,
	}
}

func badRequest(detail string) *problem {
	return newProblem(http.StatusBadRequest, "bad-request", detail)
}

func validationProblem(fields ...problemField) *problem {
	p := newProblem(http.StatusUnprocessableEntity, "validation-error", "one or more fields are invalid")
	p.Errors = fields
	return p
}

func writeProblem(w http.ResponseWriter, r *http.Request, p *problem) {
	p.Instance = r.URL.Path
	p.RequestID = requestIDFrom(r.Context())
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(p.Status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(p)
}

// writeError maps domain errors to problems and counts conflicts by reason.
// Unknown errors are logged and returned as a sanitized 500.
func (a *API) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var (
		verr *task.ValidationError
		terr *task.TransitionError
	)
	switch {
	case errors.As(err, &verr):
		fields := make([]problemField, len(verr.Fields))
		for i, f := range verr.Fields {
			fields[i] = problemField{Pointer: "/" + f.Field, Detail: f.Message}
			if f.Field == "" {
				fields[i].Pointer = ""
			}
		}
		writeProblem(w, r, validationProblem(fields...))
	case errors.As(err, &terr):
		a.metrics.Conflict(metrics.ConflictInvalidTransition)
		writeProblem(w, r, newProblem(http.StatusConflict, "invalid-transition", terr.Error()))
	case errors.Is(err, task.ErrIdempotencyConflict):
		a.metrics.Conflict(metrics.ConflictIdempotencyMismatch)
		writeProblem(w, r, newProblem(http.StatusConflict, "idempotency-key-conflict",
			"the Idempotency-Key was already used with a different request payload"))
	case errors.Is(err, task.ErrNotFound):
		writeProblem(w, r, newProblem(http.StatusNotFound, "not-found", "task not found"))
	case errors.Is(err, task.ErrVersionMismatch):
		a.metrics.Conflict(metrics.ConflictStaleVersion)
		writeProblem(w, r, newProblem(http.StatusPreconditionFailed, "stale-version",
			"If-Match does not match the current task version; refetch and retry"))
	default:
		a.log.ErrorContext(r.Context(), "unexpected error", "request_id", requestIDFrom(r.Context()), "error", err)
		writeProblem(w, r, newProblem(http.StatusInternalServerError, "internal", "an unexpected error occurred"))
	}
}
