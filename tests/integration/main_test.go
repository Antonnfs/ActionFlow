//go:build integration

// Package integration runs black-box API tests against a real PostgreSQL.
// Run with: make test-integration (or set TEST_DATABASE_URL and use -tags=integration).
// Each test uses its own random workspace, so tests are isolated by tenant
// scoping and clean up their rows afterwards.
package integration

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"

	"actionflow/internal/httpapi"
	"actionflow/internal/metrics"
	"actionflow/internal/postgres"
	"actionflow/internal/task"
)

var databaseURL string

func TestMain(m *testing.M) {
	databaseURL = os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		fmt.Fprintln(os.Stderr, "FAIL: integration tests require TEST_DATABASE_URL (run `make test-integration`)")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	err := postgres.Migrate(ctx, databaseURL, slog.New(slog.NewTextHandler(io.Discard, nil)))
	cancel()
	if err != nil {
		fmt.Fprintf(os.Stderr, "FAIL: migrate test database: %v\n", err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

// app is one running service instance backed by its own pool.
type app struct {
	pool   *pgxpool.Pool
	store  *postgres.TaskStore
	server *httptest.Server
}

func startApp(t *testing.T) *app {
	t.Helper()
	pool, err := postgres.NewPool(context.Background(), databaseURL)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	store := postgres.NewTaskStore(pool, 10*time.Second)
	svc := task.NewService(store, time.Now, uuid.New)
	h := httpapi.NewHandler(svc, httpapi.DevHeaderAuthenticator{}, pool, slog.New(slog.NewTextHandler(io.Discard, nil)),
		metrics.NewHTTP(prometheus.NewRegistry()))
	a := &app{pool: pool, store: store, server: httptest.NewServer(h)}
	t.Cleanup(a.stop)
	return a
}

func (a *app) stop() {
	a.server.Close()
	a.pool.Close()
}

// newWorkspace returns a fresh workspace ID and removes its rows after the test.
func newWorkspace(t *testing.T) string {
	t.Helper()
	ws := uuid.New()
	t.Cleanup(func() {
		pool, err := pgxpool.New(context.Background(), databaseURL)
		if err != nil {
			t.Errorf("cleanup pool: %v", err)
			return
		}
		defer pool.Close()
		for _, table := range []string{"tasks", "idempotency_keys", "outbox_events"} {
			if _, err := pool.Exec(context.Background(), "DELETE FROM "+table+" WHERE workspace_id = $1", ws); err != nil {
				t.Errorf("cleanup %s: %v", table, err)
			}
		}
	})
	return ws.String()
}

func countRows(t *testing.T, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}
