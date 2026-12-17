package metrics

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestHandlerServesOnlyMetricsFromInjectedRegistry(t *testing.T) {
	reg := NewRegistry()
	NewHTTP(reg).ObserveRequest("GET", "/v1/tasks", 200, 5*time.Millisecond)
	other := NewRegistry()
	NewHTTP(other).ObserveRequest("DELETE", "/v1/tasks/{id}", 204, time.Millisecond)
	h := Handler(reg, slog.New(slog.NewTextHandler(io.Discard, nil)))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain") {
		t.Fatalf("GET /metrics: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	for _, want := range []string{
		`actionflow_http_requests_total{method="GET",route="/v1/tasks",status="200"} 1`,
		`actionflow_http_request_duration_seconds_count{method="GET",route="/v1/tasks",status="200"} 1`,
		`actionflow_conflicts_total{reason="stale_version"} 0`,
		`go_goroutines `,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics output lacks %q", want)
		}
	}
	if strings.Contains(body, `method="DELETE"`) {
		t.Error("metrics from another registry leaked into this handler")
	}

	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/v1/tasks", http.StatusNotFound},
		{"GET", "/health/ready", http.StatusNotFound},
		{"GET", "/", http.StatusNotFound},
		{"POST", "/metrics", http.StatusMethodNotAllowed},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if rec.Code != tc.status {
			t.Errorf("%s %s on the metrics listener: %d, want %d", tc.method, tc.path, rec.Code, tc.status)
		}
	}
}

func TestPoolCollectorReadsStatsAtScrapeTime(t *testing.T) {
	stats := PoolStats{
		AcquiredConns: 3, IdleConns: 2, TotalConns: 5, MaxConns: 10,
		AcquireCount: 42, AcquireDuration: 1500 * time.Millisecond, EmptyAcquireCount: 7, CanceledAcquireCount: 1,
	}
	c := NewPoolCollector(func() PoolStats { return stats })
	expected := `
# HELP actionflow_db_pool_acquire_duration_seconds_total Total time spent waiting for successful acquires.
# TYPE actionflow_db_pool_acquire_duration_seconds_total counter
actionflow_db_pool_acquire_duration_seconds_total 1.5
# HELP actionflow_db_pool_acquired_connections Connections currently acquired by the application.
# TYPE actionflow_db_pool_acquired_connections gauge
actionflow_db_pool_acquired_connections 3
# HELP actionflow_db_pool_acquires_total Successful connection acquires.
# TYPE actionflow_db_pool_acquires_total counter
actionflow_db_pool_acquires_total 42
# HELP actionflow_db_pool_canceled_acquires_total Acquires canceled by their context, e.g. a query timeout while waiting for a connection.
# TYPE actionflow_db_pool_canceled_acquires_total counter
actionflow_db_pool_canceled_acquires_total 1
# HELP actionflow_db_pool_empty_acquires_total Successful acquires that had to wait because the pool was empty (saturation signal).
# TYPE actionflow_db_pool_empty_acquires_total counter
actionflow_db_pool_empty_acquires_total 7
# HELP actionflow_db_pool_idle_connections Idle connections in the pool.
# TYPE actionflow_db_pool_idle_connections gauge
actionflow_db_pool_idle_connections 2
# HELP actionflow_db_pool_max_connections Maximum pool size.
# TYPE actionflow_db_pool_max_connections gauge
actionflow_db_pool_max_connections 10
# HELP actionflow_db_pool_total_connections Connections in the pool (acquired, idle and being established).
# TYPE actionflow_db_pool_total_connections gauge
actionflow_db_pool_total_connections 5
`
	if err := testutil.CollectAndCompare(c, strings.NewReader(expected)); err != nil {
		t.Fatal(err)
	}

	// Values are read per scrape, not captured at construction.
	stats.AcquiredConns = 9
	reg := prometheus.NewPedanticRegistry()
	reg.MustRegister(c)
	if n, err := testutil.GatherAndCount(reg); err != nil || n != 8 {
		t.Fatalf("pedantic gather: %d series, err %v", n, err)
	}
	if err := testutil.GatherAndCompare(reg, strings.NewReader(`
# HELP actionflow_db_pool_acquired_connections Connections currently acquired by the application.
# TYPE actionflow_db_pool_acquired_connections gauge
actionflow_db_pool_acquired_connections 9
`), "actionflow_db_pool_acquired_connections"); err != nil {
		t.Fatal(err)
	}
}

func TestMethodLabelIsBounded(t *testing.T) {
	for in, want := range map[string]string{
		"GET": "GET", "PATCH": "PATCH", "OPTIONS": "OPTIONS", "get": "other", "BREW": "other", "": "other",
	} {
		if got := methodLabel(in); got != want {
			t.Errorf("methodLabel(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRetentionRecordsOutcomes(t *testing.T) {
	reg := prometheus.NewPedanticRegistry()
	m := NewRetention(reg)
	m.now = func() time.Time { return time.Unix(1_800_000_000, 0) }

	m.ObserveRetentionRun(3, 5, false, nil)
	m.ObserveRetentionRun(0, 0, true, nil)
	m.ObserveRetentionRun(2, 0, false, errors.New("boom")) // partial deletes still count

	expected := `
# HELP actionflow_retention_deleted_rows_total Rows deleted by the retention job, by table.
# TYPE actionflow_retention_deleted_rows_total counter
actionflow_retention_deleted_rows_total{table="idempotency_keys"} 5
actionflow_retention_deleted_rows_total{table="outbox_events"} 5
# HELP actionflow_retention_last_success_timestamp_seconds Unix time of the last successful retention run; alert if it stops advancing.
# TYPE actionflow_retention_last_success_timestamp_seconds gauge
actionflow_retention_last_success_timestamp_seconds 1.8e+09
# HELP actionflow_retention_runs_total Retention job runs by outcome: success, skipped (another instance was purging) or error.
# TYPE actionflow_retention_runs_total counter
actionflow_retention_runs_total{outcome="error"} 1
actionflow_retention_runs_total{outcome="skipped"} 1
actionflow_retention_runs_total{outcome="success"} 1
`
	if err := testutil.GatherAndCompare(reg, strings.NewReader(expected)); err != nil {
		t.Fatal(err)
	}
}
