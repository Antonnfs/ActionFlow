//go:build e2e

// Package e2e runs black-box tests against a deployed ActionFlow stack: the
// Docker image, migrations applied by the Compose `migrate` service and the
// `serve` binary configured only through environment variables, over real
// network ports. It imports nothing from actionflow/internal.
//
// Run with `make e2e`, which builds and starts an isolated Compose project and
// sets:
//
//	E2E_BASE_URL         API base URL (required; the suite fails without it)
//	E2E_METRICS_URL      metrics listener base URL (metrics tests skip without it)
//	E2E_DATABASE_URL     PostgreSQL URL for outbox/schema checks, ageing the
//	                     retention test's own record and cleanup of the tests' own
//	                     workspaces (skips without it)
//	E2E_COMPOSE_PROJECT  Compose project name for the restart/shutdown test
//	                     (skips without it)
//
// Tests run sequentially (no t.Parallel) so metric deltas are exact and the
// restart test does not disturb other tests. Each test uses random workspaces.
package e2e

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	baseURL        string
	metricsURL     string
	databaseURL    string
	composeProject string
	db             *pgxpool.Pool // nil when E2E_DATABASE_URL is unset
)

func TestMain(m *testing.M) {
	baseURL = strings.TrimRight(os.Getenv("E2E_BASE_URL"), "/")
	metricsURL = strings.TrimRight(os.Getenv("E2E_METRICS_URL"), "/")
	databaseURL = os.Getenv("E2E_DATABASE_URL")
	composeProject = os.Getenv("E2E_COMPOSE_PROJECT")
	if baseURL == "" {
		fmt.Fprintln(os.Stderr, "FAIL: e2e tests require E2E_BASE_URL (run `make e2e`)")
		os.Exit(1)
	}
	if err := waitReady(60 * time.Second); err != nil {
		fmt.Fprintf(os.Stderr, "FAIL: %v\n", err)
		os.Exit(1)
	}
	if databaseURL != "" {
		pool, err := pgxpool.New(context.Background(), databaseURL)
		if err != nil {
			fmt.Fprintf(os.Stderr, "FAIL: connect to E2E_DATABASE_URL: %v\n", err)
			os.Exit(1)
		}
		db = pool
	}
	code := m.Run()
	if db != nil {
		db.Close()
	}
	os.Exit(code)
}

// waitReady polls /health/ready until it returns 200 or the timeout expires.
func waitReady(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var last string
	for time.Now().Before(deadline) {
		resp, err := httpClient.Get(baseURL + "/health/ready")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
			last = resp.Status
		} else {
			last = err.Error()
		}
		time.Sleep(250 * time.Millisecond)
	}
	return fmt.Errorf("%s/health/ready not ready after %s (last: %s)", baseURL, timeout, last)
}

// newWorkspace returns a fresh random workspace ID and, when the database is
// configured, deletes that workspace's rows after the test.
func newWorkspace(t *testing.T) string {
	t.Helper()
	ws := uuid.NewString()
	if db != nil {
		t.Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			for _, table := range []string{"tasks", "idempotency_keys", "outbox_events"} {
				if _, err := db.Exec(ctx, "DELETE FROM "+table+" WHERE workspace_id = $1", ws); err != nil {
					t.Errorf("cleanup %s: %v", table, err)
				}
			}
		})
	}
	return ws
}

func requireDB(t *testing.T) {
	t.Helper()
	if db == nil {
		t.Skip("E2E_DATABASE_URL is not set; skipping database assertions")
	}
}

func requireMetrics(t *testing.T) {
	t.Helper()
	if metricsURL == "" {
		t.Skip("E2E_METRICS_URL is not set; skipping metrics assertions")
	}
}

func requireCompose(t *testing.T) {
	t.Helper()
	if composeProject == "" {
		t.Skip("E2E_COMPOSE_PROJECT is not set; skipping tests that control the Compose stack")
	}
}
