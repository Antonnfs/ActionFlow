//go:build e2e

package e2e

import (
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestStartupAndHealth(t *testing.T) {
	for _, path := range []string{"/health/live", "/health/ready"} {
		t.Run(path, func(t *testing.T) {
			r := get(t, path, "")
			expectStatus(t, r, http.StatusOK)
			expectHeader(t, r, "Content-Type", "application/json")
			expectHeader(t, r, "Cache-Control", "no-store")
			if strings.TrimSpace(string(r.body)) != `{"status":"ok"}` {
				t.Fatalf("body = %s", r.body)
			}
		})
	}

	t.Run("request ID", func(t *testing.T) {
		r := call(t, req{Method: "GET", URL: api("/health/live"), Headers: []string{"X-Request-ID", "e2e-trace.01_A"}})
		expectHeader(t, r, "X-Request-ID", "e2e-trace.01_A")
		for _, sent := range []string{"", "has space", strings.Repeat("x", 65)} {
			var h []string
			if sent != "" {
				h = []string{"X-Request-ID", sent}
			}
			r := call(t, req{Method: "GET", URL: api("/health/live"), Headers: h})
			id := r.header.Get("X-Request-ID")
			if _, err := hex.DecodeString(id); err != nil || len(id) != 32 {
				t.Fatalf("sent %q: X-Request-ID = %q, want a generated 32-hex ID", sent, id)
			}
		}
		// Problems carry the same ID in the body.
		r = call(t, req{Method: "GET", URL: api("/v1/tasks"), Headers: []string{"X-Request-ID", "e2e-problem-id"}})
		if p := expectProblem(t, r, http.StatusUnauthorized, "unauthenticated", "/v1/tasks"); p.RequestID != "e2e-problem-id" {
			t.Fatalf("problem request_id = %q", p.RequestID)
		}
	})

	t.Run("no-store on task and list responses", func(t *testing.T) {
		ws := newWorkspace(t)
		c := create(t, ws, `{"title":"Synthetic cache check"}`)
		expectHeader(t, c, "Cache-Control", "no-store")
		for _, p := range []string{"/v1/tasks/" + c.task(t).ID, "/v1/tasks"} {
			expectHeader(t, get(t, p, ws), "Cache-Control", "no-store")
		}
	})

	t.Run("schema migrated", func(t *testing.T) {
		requireDB(t)
		files, err := filepath.Glob("../../migrations/*.sql")
		if err != nil || len(files) == 0 {
			t.Fatalf("list migrations: %v (%d files)", err, len(files))
		}
		var applied int
		if err := db.QueryRow(context.Background(),
			`SELECT count(DISTINCT version_id) FROM goose_db_version WHERE version_id > 0 AND is_applied`).Scan(&applied); err != nil {
			t.Fatalf("read goose_db_version: %v", err)
		}
		if applied != len(files) {
			t.Fatalf("%d migrations applied, repository has %d", applied, len(files))
		}
		for _, table := range []string{"tasks", "idempotency_keys", "outbox_events"} {
			var exists bool
			if err := db.QueryRow(context.Background(), `SELECT to_regclass($1) IS NOT NULL`, "public."+table).Scan(&exists); err != nil || !exists {
				t.Fatalf("table %s missing (err %v)", table, err)
			}
		}
	})

	t.Run("migrate service completed before api started", func(t *testing.T) {
		requireCompose(t)
		migrate := containerID(t, "migrate")
		apiID := containerID(t, "api")
		state := inspect(t, migrate, "{{.State.Status}} {{.State.ExitCode}} {{.State.FinishedAt}}")
		f := strings.Fields(state)
		if len(f) != 3 || f[0] != "exited" || f[1] != "0" {
			t.Fatalf("migrate container state = %q, want exited 0", state)
		}
		finished := mustTime(t, f[2])
		started := mustTime(t, inspect(t, apiID, "{{.State.StartedAt}}"))
		if !started.After(finished) {
			t.Fatalf("api started at %s, before migrate finished at %s", started, finished)
		}
	})
}

// scrape returns the metrics listener's samples keyed by series
// (name{labels} as exposed, labels sorted by the client library).
func scrape(t *testing.T) map[string]float64 {
	t.Helper()
	r := call(t, req{Method: "GET", URL: metricsURL + "/metrics"})
	expectStatus(t, r, http.StatusOK)
	if ct := r.header.Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("metrics Content-Type = %q, want Prometheus text", ct)
	}
	out := map[string]float64{}
	sc := bufio.NewScanner(bytes.NewReader(r.body))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		i := strings.LastIndexByte(line, ' ')
		v, err := strconv.ParseFloat(line[i+1:], 64)
		if i < 0 || err != nil {
			t.Fatalf("unparsable metrics line %q", line)
		}
		out[line[:i]] = v
	}
	return out
}

func TestMetrics(t *testing.T) {
	requireMetrics(t)
	ws := newWorkspace(t)
	key := "e2e-metrics-" + t.Name()

	before := scrape(t)
	for _, name := range []string{
		"actionflow_db_pool_acquired_connections", "actionflow_db_pool_idle_connections",
		"actionflow_db_pool_total_connections", "actionflow_db_pool_max_connections",
		"actionflow_db_pool_acquires_total", "actionflow_idempotent_replays_total",
		`actionflow_conflicts_total{reason="stale_version"}`,
		`actionflow_conflicts_total{reason="invalid_transition"}`,
		`actionflow_conflicts_total{reason="idempotency_conflict"}`,
	} {
		if _, ok := before[name]; !ok {
			t.Errorf("series %s missing", name)
		}
	}
	if before["actionflow_db_pool_max_connections"] < 1 {
		t.Errorf("db pool max connections = %v", before["actionflow_db_pool_max_connections"])
	}

	// Drive a known mix of traffic. Tests run sequentially, so deltas are exact.
	body := `{"title":"Synthetic metrics task"}`
	c := mustCreate(t, ws, body, "Idempotency-Key", key)                                         // POST /v1/tasks 201
	expectStatus(t, create(t, ws, body, "Idempotency-Key", key), http.StatusCreated)             // POST 201 replay
	expectStatus(t, create(t, ws, `{"title":"x"}`, "Idempotency-Key", key), http.StatusConflict) // POST 409
	expectStatus(t, get(t, "/v1/tasks/"+c.ID, ws), http.StatusOK)                                // GET item 200
	expectStatus(t, patch(t, c.ID, ws, `{"status":"completed"}`, `"1"`), http.StatusOK)          // PATCH 200
	expectStatus(t, patch(t, c.ID, ws, `{"title":"y"}`, `"1"`), http.StatusPreconditionFailed)   // PATCH 412
	expectStatus(t, patch(t, c.ID, ws, `{"status":"pending"}`, `"2"`), http.StatusConflict)      // PATCH 409
	expectStatus(t, get(t, "/v1/tasks?limit=5", ws), http.StatusOK)                              // GET list 200
	expectStatus(t, get(t, "/no/such/route/"+c.ID, ws), http.StatusNotFound)                     // unmatched 404
	expectStatus(t, get(t, "/metrics", ""), http.StatusNotFound)                                 // unmatched 404

	after := scrape(t)
	deltas := map[string]float64{
		`actionflow_http_requests_total{method="POST",route="/v1/tasks",status="201"}`:                 2,
		`actionflow_http_requests_total{method="POST",route="/v1/tasks",status="409"}`:                 1,
		`actionflow_http_requests_total{method="GET",route="/v1/tasks/{id}",status="200"}`:             1,
		`actionflow_http_requests_total{method="PATCH",route="/v1/tasks/{id}",status="200"}`:           1,
		`actionflow_http_requests_total{method="PATCH",route="/v1/tasks/{id}",status="412"}`:           1,
		`actionflow_http_requests_total{method="PATCH",route="/v1/tasks/{id}",status="409"}`:           1,
		`actionflow_http_requests_total{method="GET",route="/v1/tasks",status="200"}`:                  1,
		`actionflow_http_requests_total{method="GET",route="unmatched",status="404"}`:                  2,
		`actionflow_http_request_duration_seconds_count{method="POST",route="/v1/tasks",status="201"}`: 2,
		`actionflow_idempotent_replays_total`:                                                          1,
		`actionflow_conflicts_total{reason="stale_version"}`:                                           1,
		`actionflow_conflicts_total{reason="invalid_transition"}`:                                      1,
		`actionflow_conflicts_total{reason="idempotency_conflict"}`:                                    1,
	}
	for series, want := range deltas {
		if got := after[series] - before[series]; got != want {
			t.Errorf("%s increased by %v, want %v", series, got, want)
		}
	}
	if after["actionflow_db_pool_acquires_total"] <= before["actionflow_db_pool_acquires_total"] {
		t.Errorf("db pool acquires did not increase")
	}
	// Labels are bounded: no raw paths or IDs.
	for series := range after {
		if strings.Contains(series, c.ID) || strings.Contains(series, ws) || strings.Contains(series, "/no/such") {
			t.Errorf("series leaks an ID or raw path: %s", series)
		}
	}

	// The retention job runs once at startup with the default policy (30 and
	// 90 days), so the deployed container has already completed a run.
	t.Run("retention job ran at startup", func(t *testing.T) {
		if got := after[`actionflow_retention_runs_total{outcome="success"}`]; got < 1 {
			t.Errorf("retention successful runs = %v, want >= 1", got)
		}
		if got := after[`actionflow_retention_runs_total{outcome="error"}`]; got != 0 {
			t.Errorf("retention failed runs = %v, want 0", got)
		}
		if got := after["actionflow_retention_last_success_timestamp_seconds"]; got <= 0 {
			t.Errorf("retention last success timestamp = %v", got)
		}
	})

	t.Run("metrics port serves only /metrics", func(t *testing.T) {
		for _, p := range []string{"/v1/tasks", "/v1/tasks/" + c.ID, "/health/ready"} {
			r := call(t, req{Method: "GET", URL: metricsURL + p, Workspace: ws})
			if r.status != http.StatusNotFound {
				t.Errorf("metrics port %s = %d, want 404", p, r.status)
			}
		}
	})
}

// TestRestartPersistenceAndGracefulShutdown stops the api container with
// SIGTERM (Compose), checks the drain → shutdown sequence and a clean exit,
// starts it again and verifies the task survived unchanged.
func TestRestartPersistenceAndGracefulShutdown(t *testing.T) {
	requireCompose(t)
	ws := newWorkspace(t)
	c := mustCreate(t, ws, `{"title":"Synthetic persistent task","due_at":"2027-03-01T12:00:00Z"}`)
	r := patch(t, c.ID, ws, `{"status":"in_progress"}`, `"1"`)
	expectStatus(t, r, http.StatusOK)
	before := get(t, "/v1/tasks/"+c.ID, ws)
	expectStatus(t, before, http.StatusOK)

	apiID := containerID(t, "api")
	// Started from now; used to look only at this shutdown's log lines.
	since := time.Now().UTC().Add(-time.Second).Format(time.RFC3339)

	// Stop in the background and watch readiness flip to 503 while liveness
	// stays 200 during the drain.
	type result struct {
		out []byte
		err error
		dur time.Duration
	}
	stopped := make(chan result, 1)
	go func() {
		start := time.Now()
		out, err := compose("stop", "api").CombinedOutput()
		stopped <- result{out, err, time.Since(start)}
	}()
	var sawDrain bool
	var res result
poll:
	for {
		select {
		case res = <-stopped:
			break poll
		case <-time.After(100 * time.Millisecond):
		}
		if !sawDrain {
			rr, err := do(req{Method: "GET", URL: api("/health/ready")})
			if err == nil && rr.status == http.StatusServiceUnavailable {
				p := problemJSON{}
				_ = json.Unmarshal(rr.body, &p)
				lr, lerr := do(req{Method: "GET", URL: api("/health/live")})
				if p.Type != "urn:actionflow:problem:not-ready" || lerr != nil || lr.status != http.StatusOK {
					t.Errorf("draining: ready=%s live=%v/%v", rr.body, lr.status, lerr)
				}
				sawDrain = true
			}
		}
	}
	if res.err != nil {
		t.Fatalf("compose stop api: %v\n%s", res.err, res.out)
	}
	if !sawDrain {
		t.Error("readiness never reported 503 during the drain")
	}
	// Compose stop_grace_period is 25s; drain is 5s.
	if res.dur >= 25*time.Second || res.dur < 5*time.Second {
		t.Errorf("stop took %s, want between the 5s drain and the 25s grace period", res.dur)
	}
	if state := inspect(t, apiID, "{{.State.Status}} {{.State.ExitCode}} {{.State.OOMKilled}}"); state != "exited 0 false" {
		t.Fatalf("api container after stop = %q, want a clean exit (exited 0 false)", state)
	}
	logs, err := compose("logs", "--no-color", "--no-log-prefix", "--since", since, "api").Output()
	if err != nil {
		t.Fatalf("compose logs: %v", err)
	}
	expectLogSequence(t, logs, "draining", "shutting down", "stopped")

	out, err := compose("start", "api").CombinedOutput()
	if err != nil {
		t.Fatalf("compose start api: %v\n%s", err, out)
	}
	if err := waitReady(60 * time.Second); err != nil {
		t.Fatal(err)
	}
	after := get(t, "/v1/tasks/"+c.ID, ws)
	expectStatus(t, after, http.StatusOK)
	expectHeader(t, after, "ETag", before.header.Get("ETag"))
	if !bytes.Equal(after.body, before.body) {
		t.Fatalf("task changed across restart:\n got %s\nwant %s", after.body, before.body)
	}
}

// expectLogSequence checks that the JSON log lines contain the messages in order.
func expectLogSequence(t *testing.T, logs []byte, msgs ...string) {
	t.Helper()
	next := 0
	sc := bufio.NewScanner(bytes.NewReader(logs))
	for sc.Scan() && next < len(msgs) {
		var line struct {
			Msg string `json:"msg"`
		}
		if json.Unmarshal(sc.Bytes(), &line) == nil && line.Msg == msgs[next] {
			next++
		}
	}
	if next != len(msgs) {
		t.Fatalf("api logs lack %q after %v:\n%s", msgs[next], msgs[:next], logs)
	}
}

func compose(args ...string) *exec.Cmd {
	file, _ := filepath.Abs("../../compose.yaml")
	return exec.Command("docker", append([]string{"compose", "-p", composeProject, "-f", file}, args...)...)
}

func containerID(t *testing.T, service string) string {
	t.Helper()
	out, err := compose("ps", "-a", "-q", service).Output()
	id := strings.TrimSpace(string(out))
	if err != nil || id == "" || strings.Contains(id, "\n") {
		t.Fatalf("container of %s in project %s: %q (err %v)", service, composeProject, id, err)
	}
	return id
}

func inspect(t *testing.T, id, format string) string {
	t.Helper()
	out, err := exec.Command("docker", "inspect", "-f", format, id).Output()
	if err != nil {
		t.Fatalf("docker inspect %s: %v", id, err)
	}
	return strings.TrimSpace(string(out))
}
