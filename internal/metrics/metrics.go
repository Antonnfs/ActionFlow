// Package metrics defines the service's Prometheus metrics and the handler
// that exposes them. It is the only package that imports the Prometheus
// client: the transport records through the types here, PostgreSQL pool
// statistics arrive as plain values, and the composition root owns the
// registry (no global default registry, so tests stay isolated).
//
// Label values are always bounded: no IDs, workspaces, query strings or raw
// paths are ever used as labels.
package metrics

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const namespace = "actionflow"

// NewRegistry returns a registry with the Go runtime and process collectors.
func NewRegistry() *prometheus.Registry {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	return reg
}

// Handler serves GET /metrics for reg and nothing else (404), so the metrics
// listener never exposes the task API.
func Handler(reg *prometheus.Registry, log *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{
		ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelError),
	}))
	return mux
}

// ConflictReason is the bounded label value of the conflicts counter.
type ConflictReason string

const (
	ConflictStaleVersion        ConflictReason = "stale_version"
	ConflictInvalidTransition   ConflictReason = "invalid_transition"
	ConflictIdempotencyMismatch ConflictReason = "idempotency_conflict"
)

// HTTP holds the request and domain-outcome instruments recorded by the
// transport layer.
type HTTP struct {
	requests  *prometheus.CounterVec
	duration  *prometheus.HistogramVec
	replays   prometheus.Counter
	conflicts *prometheus.CounterVec
}

// NewHTTP creates the transport instruments and registers them on reg.
func NewHTTP(reg prometheus.Registerer) *HTTP {
	labels := []string{"method", "route", "status"}
	m := &HTTP{
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: namespace, Subsystem: "http", Name: "requests_total",
			Help: "HTTP requests by method, matched route pattern and status code.",
		}, labels),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: namespace, Subsystem: "http", Name: "request_duration_seconds",
			Help:    "HTTP request latency by method, matched route pattern and status code.",
			Buckets: prometheus.DefBuckets,
		}, labels),
		replays: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: namespace, Name: "idempotent_replays_total",
			Help: "Keyed creates answered by replaying the original response.",
		}),
		conflicts: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: namespace, Name: "conflicts_total",
			Help: "Rejected mutations by reason: stale_version (412), invalid_transition and idempotency_conflict (409).",
		}, []string{"reason"}),
	}
	reg.MustRegister(m.requests, m.duration, m.replays, m.conflicts)
	// Export every reason from the start so rate() works before the first conflict.
	for _, r := range []ConflictReason{ConflictStaleVersion, ConflictInvalidTransition, ConflictIdempotencyMismatch} {
		m.conflicts.WithLabelValues(string(r))
	}
	return m
}

// ObserveRequest records one finished request. route must be a bounded value
// such as a ServeMux pattern; the method is folded to a fixed set.
func (m *HTTP) ObserveRequest(method, route string, status int, d time.Duration) {
	labels := []string{methodLabel(method), route, strconv.Itoa(status)}
	m.requests.WithLabelValues(labels...).Inc()
	m.duration.WithLabelValues(labels...).Observe(d.Seconds())
}

// IdempotentReplay records a replayed keyed create.
func (m *HTTP) IdempotentReplay() { m.replays.Inc() }

// Conflict records a rejected mutation.
func (m *HTTP) Conflict(r ConflictReason) { m.conflicts.WithLabelValues(string(r)).Inc() }

// methodLabel bounds the method label: clients can send arbitrary methods.
func methodLabel(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return method
	}
	return "other"
}
