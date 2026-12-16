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
	// Authenticate returns errMissingIdentity, errInvalidIdentity or another error.
	Authenticate(r *http.Request) (workspaceID uuid.UUID, err error)
}

var (
	errMissingIdentity = errors.New("missing workspace identity")
	errInvalidIdentity = errors.New("invalid workspace identity")
)

// DevHeaderAuthenticator trusts the X-Workspace-ID header.
//
// INSECURE: any client can claim any workspace. For local development and
// demos only; never expose it to public clients.
type DevHeaderAuthenticator struct{}

const workspaceHeader = "X-Workspace-ID"

func (DevHeaderAuthenticator) Authenticate(r *http.Request) (uuid.UUID, error) {
	values := r.Header.Values(workspaceHeader)
	if len(values) == 0 || values[0] == "" {
		return uuid.UUID{}, errMissingIdentity
	}
	if len(values) > 1 {
		return uuid.UUID{}, errInvalidIdentity
	}
	id, ok := parseUUID(values[0])
	if !ok {
		return uuid.UUID{}, errInvalidIdentity
	}
	return id, nil
}

type workspaceKey struct{}

// requireWorkspace authenticates the request and stores the workspace in its context.
func (a *API) requireWorkspace(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ws, err := a.auth.Authenticate(r)
		switch {
		case errors.Is(err, errMissingIdentity):
			writeProblem(w, r, newProblem(http.StatusUnauthorized, "unauthenticated", "workspace identity is required"))
			return
		case errors.Is(err, errInvalidIdentity):
			writeProblem(w, r, badRequest(workspaceHeader+" must be a single UUID"))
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
