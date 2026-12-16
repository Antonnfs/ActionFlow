package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"
)

// Authenticator resolves the caller's workspace from a request. It is the
// seam where a production adapter (gateway-propagated, verified identity)
// replaces the development header adapter.
type Authenticator interface {
	// Authenticate returns the workspace, or an error. Errors wrapping
	// ErrMissingIdentity map to 401 and ErrInvalidIdentity to 400; any other
	// error is treated as an internal failure (500, logged).
	Authenticate(r *http.Request) (workspaceID uuid.UUID, err error)
}

var (
	// ErrMissingIdentity means the request carries no workspace identity (401).
	ErrMissingIdentity = errors.New("missing workspace identity")
	// ErrInvalidIdentity means the identity is present but malformed (400).
	ErrInvalidIdentity = errors.New("invalid workspace identity")
)

// DevHeaderAuthenticator trusts the X-Workspace-ID header.
//
// The value must be a single canonical, non-nil UUID.
//
// INSECURE: any client can claim any workspace. For local development and
// demos only; never expose it to public clients.
type DevHeaderAuthenticator struct{}

const workspaceHeader = "X-Workspace-ID"

func (DevHeaderAuthenticator) Authenticate(r *http.Request) (uuid.UUID, error) {
	values := r.Header.Values(workspaceHeader)
	if len(values) == 0 || values[0] == "" {
		return uuid.UUID{}, ErrMissingIdentity
	}
	if len(values) > 1 {
		return uuid.UUID{}, ErrInvalidIdentity
	}
	id, ok := parseUUID(values[0])
	if !ok {
		return uuid.UUID{}, ErrInvalidIdentity
	}
	return id, nil
}

type workspaceKey struct{}

// requireWorkspace authenticates the request and stores the workspace in its context.
func (a *API) requireWorkspace(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ws, err := a.auth.Authenticate(r)
		switch {
		case errors.Is(err, ErrMissingIdentity):
			writeProblem(w, r, newProblem(http.StatusUnauthorized, "unauthenticated", "workspace identity is required"))
			return
		case errors.Is(err, ErrInvalidIdentity):
			writeProblem(w, r, badRequest(workspaceHeader+" must be a single non-nil UUID"))
			return
		case err != nil:
			writeError(w, r, a.log, err)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), workspaceKey{}, ws)))
	}
}

func workspaceFrom(ctx context.Context) uuid.UUID {
	ws, _ := ctx.Value(workspaceKey{}).(uuid.UUID)
	return ws
}
