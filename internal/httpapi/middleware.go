package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"actionflow/internal/metrics"
)

type requestIDKey struct{}

// validRequestID bounds client-supplied request IDs to avoid log injection.
var validRequestID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

func requestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	return s.ResponseWriter.Write(b)
}

// Unwrap exposes the underlying writer to http.ResponseController.
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// unmatchedRoute labels requests that matched no API route (the catch-all 404).
const unmatchedRoute = "unmatched"

// routeLabel turns the ServeMux pattern that served a request into a bounded
// label: the pattern's path ("/v1/tasks/{id}"), never the raw request path.
func routeLabel(pattern string) string {
	if _, path, ok := strings.Cut(pattern, " "); ok {
		pattern = path
	}
	if pattern == "" || pattern == "/" {
		return unmatchedRoute
	}
	return pattern
}

// withObservability assigns a request ID, recovers panics, writes one
// structured log line per request and records request metrics. It never logs
// bodies, task content, query strings or credentials.
func withObservability(log *slog.Logger, m *metrics.HTTP, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := r.Header.Get("X-Request-ID")
		if !validRequestID.MatchString(id) {
			var b [16]byte
			_, _ = rand.Read(b[:])
			id = hex.EncodeToString(b[:])
		}
		w.Header().Set("X-Request-ID", id)
		r = r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id))
		rec := &statusRecorder{ResponseWriter: w}

		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				log.ErrorContext(r.Context(), "panic", "request_id", id, "panic", v)
				if rec.status == 0 {
					writeProblem(rec, r, newProblem(http.StatusInternalServerError, "internal", "an unexpected error occurred"))
				}
			}
			status := rec.status
			if status == 0 {
				status = http.StatusOK
			}
			// ServeMux sets r.Pattern on this request when it routes it.
			route := routeLabel(r.Pattern)
			elapsed := time.Since(start)
			m.ObserveRequest(r.Method, route, status, elapsed)
			log.InfoContext(r.Context(), "request",
				"request_id", id,
				"method", r.Method,
				"path", r.URL.Path,
				"route", route,
				"status", status,
				"duration_ms", elapsed.Milliseconds(),
			)
		}()
		next.ServeHTTP(rec, r)
	})
}
