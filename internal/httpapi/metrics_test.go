package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	"actionflow/internal/metrics"
	"actionflow/internal/task"
)

// sample returns the value of the series name{labels} in reg: the counter
// value, or the sample count for a histogram. Missing series are 0.
func sample(t *testing.T, reg *prometheus.Registry, name string, labels map[string]string) float64 {
	t.Helper()
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, mf := range families {
		if mf.GetName() != name {
			continue
		}
	metricLoop:
		for _, m := range mf.GetMetric() {
			if len(m.GetLabel()) != len(labels) {
				continue
			}
			for _, lp := range m.GetLabel() {
				if labels[lp.GetName()] != lp.GetValue() {
					continue metricLoop
				}
			}
			if h := m.GetHistogram(); h != nil {
				return float64(h.GetSampleCount())
			}
			return m.GetCounter().GetValue()
		}
	}
	return 0
}

func TestRequestMetricsUseRoutePattern(t *testing.T) {
	h, reg := newInstrumentedHandler(t, nil)
	missing := uuid.NewString()
	createTask(t, h, `{"title":"x"}`)
	do(t, h, req{method: "GET", path: "/v1/tasks/" + missing})
	do(t, h, req{method: "GET", path: "/v1/tasks/" + uuid.NewString()})
	do(t, h, req{method: "PUT", path: "/v1/tasks/" + missing})
	do(t, h, req{method: "GET", path: "/no/such/" + missing})
	do(t, h, req{method: "BREW", path: "/v1/tasks"})
	do(t, h, req{method: "GET", path: "/v1/tasks?status=pending"})

	for _, tc := range []struct {
		method, route, status string
		want                  float64
	}{
		{"POST", "/v1/tasks", "201", 1},
		{"GET", "/v1/tasks/{id}", "404", 2},
		{"PUT", "/v1/tasks/{id}", "405", 1},
		{"GET", "unmatched", "404", 1},
		{"other", "/v1/tasks", "405", 1},
		{"GET", "/v1/tasks", "200", 1},
	} {
		labels := map[string]string{"method": tc.method, "route": tc.route, "status": tc.status}
		if got := sample(t, reg, "actionflow_http_requests_total", labels); got != tc.want {
			t.Errorf("requests_total%v = %v, want %v", labels, got, tc.want)
		}
		if got := sample(t, reg, "actionflow_http_request_duration_seconds", labels); got != tc.want {
			t.Errorf("request_duration_seconds%v count = %v, want %v", labels, got, tc.want)
		}
	}

	// No label value may carry an ID, raw path or query string.
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, mf := range families {
		for _, m := range mf.GetMetric() {
			for _, lp := range m.GetLabel() {
				if v := lp.GetValue(); strings.Contains(v, missing) || strings.Contains(v, "?") || strings.Contains(v, "/no/") {
					t.Errorf("unbounded label %s=%q on %s", lp.GetName(), v, mf.GetName())
				}
			}
		}
	}
}

func TestOutcomeMetrics(t *testing.T) {
	h, reg := newInstrumentedHandler(t, nil)
	conflicts := func(reason metrics.ConflictReason) float64 {
		return sample(t, reg, "actionflow_conflicts_total", map[string]string{"reason": string(reason)})
	}
	for _, r := range []metrics.ConflictReason{metrics.ConflictStaleVersion, metrics.ConflictInvalidTransition, metrics.ConflictIdempotencyMismatch} {
		if got := conflicts(r); got != 0 {
			t.Fatalf("%s starts at %v", r, got)
		}
	}

	keyed := req{method: "POST", path: "/v1/tasks", body: `{"title":"x"}`, headers: map[string]string{"Idempotency-Key": "k"}}
	first := do(t, h, keyed)
	do(t, h, keyed)
	do(t, h, keyed)
	keyed.body = `{"title":"different"}`
	if rec := do(t, h, keyed); rec.Code != http.StatusConflict {
		t.Fatalf("idempotency conflict: %d", rec.Code)
	}
	if got := sample(t, reg, "actionflow_idempotent_replays_total", map[string]string{}); got != 2 {
		t.Fatalf("idempotent_replays_total = %v, want 2", got)
	}

	var created taskResponse
	_ = json.Unmarshal(first.Body.Bytes(), &created)
	path := "/v1/tasks/" + created.ID
	if rec := do(t, h, req{method: "PATCH", path: path, body: `{"title":"y"}`, headers: map[string]string{"If-Match": `"9"`}}); rec.Code != 412 {
		t.Fatalf("stale: %d", rec.Code)
	}
	if rec := do(t, h, req{method: "PATCH", path: path, body: `{"status":"completed"}`, headers: map[string]string{"If-Match": `"1"`}}); rec.Code != 200 {
		t.Fatalf("complete: %d", rec.Code)
	}
	if rec := do(t, h, req{method: "PATCH", path: path, body: `{"status":"pending"}`, headers: map[string]string{"If-Match": `"2"`}}); rec.Code != 409 {
		t.Fatalf("invalid transition: %d", rec.Code)
	}
	for reason, want := range map[metrics.ConflictReason]float64{
		metrics.ConflictStaleVersion: 1, metrics.ConflictInvalidTransition: 1, metrics.ConflictIdempotencyMismatch: 1,
	} {
		if got := conflicts(reason); got != want {
			t.Errorf("conflicts_total{reason=%q} = %v, want %v", reason, got, want)
		}
	}
}

func TestAPIDoesNotServeMetrics(t *testing.T) {
	h := newTestHandler(t, nil)
	rec := do(t, h, req{method: "GET", path: "/metrics"})
	if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "actionflow_") {
		t.Fatalf("API port must not expose metrics: %d %s", rec.Code, rec.Body)
	}
}

func TestRequestLogIncludesRouteButNoContent(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	svc := task.NewService(newMemStore(), time.Now, uuid.New)
	db := pingFunc(func(context.Context) error { return nil })
	h := NewHandler(svc, DevHeaderAuthenticator{}, db, log, metrics.NewHTTP(prometheus.NewRegistry()))
	created := createTask(t, h, `{"title":"Synthetic secret title"}`)
	buf.Reset()
	do(t, h, req{method: "GET", path: "/v1/tasks/" + created.ID + "?status=x"})

	var line map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &line); err != nil {
		t.Fatalf("decode log line %q: %v", buf.String(), err)
	}
	if line["route"] != "/v1/tasks/{id}" || line["path"] != "/v1/tasks/"+created.ID || line["status"] != float64(200) {
		t.Fatalf("unexpected request log: %v", line)
	}
	if strings.Contains(buf.String(), "Synthetic secret") || strings.Contains(buf.String(), "status=x") {
		t.Fatalf("log leaks content or query string: %s", buf.String())
	}
}
