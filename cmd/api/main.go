// Command api runs the ActionFlow service.
//
//	actionflow serve      start the HTTP API
//	actionflow migrate    apply database migrations and exit
//	actionflow retention  delete expired idempotency records and outbox events once and exit
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"actionflow/internal/config"
	"actionflow/internal/httpapi"
	"actionflow/internal/metrics"
	"actionflow/internal/postgres"
	"actionflow/internal/retention"
	"actionflow/internal/task"
)

const (
	dbQueryTimeout  = 5 * time.Second
	shutdownTimeout = 15 * time.Second
	// drainDelay is how long readiness reports 503 before the listener stops,
	// giving load balancers time to stop routing new requests here.
	drainDelay = 5 * time.Second
	// Retention deletes at most this many rows per transaction; each batch
	// gets its own timeout.
	retentionBatchSize    = 1000
	retentionBatchTimeout = 30 * time.Second
)

const usage = "usage: actionflow serve|migrate|retention"

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var err error
	switch os.Args[1] {
	case "serve":
		err = serve(ctx, stop, log)
	case "migrate":
		err = migrate(ctx, log)
	case "retention":
		err = purgeOnce(ctx, log)
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		log.Error("exiting", "command", os.Args[1], "error", err)
		os.Exit(1)
	}
}

func migrate(ctx context.Context, log *slog.Logger) error {
	cfg, err := config.Load(false)
	if err != nil {
		return err
	}
	return postgres.Migrate(ctx, cfg.DatabaseURL, log)
}

// purgeOnce runs the retention job once, for an external scheduler (cron,
// Kubernetes CronJob) when the in-process job is disabled.
func purgeOnce(ctx context.Context, log *slog.Logger) error {
	cfg, err := config.Load(false)
	if err != nil {
		return err
	}
	pool, err := postgres.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	runner, err := newRetentionRunner(pool, cfg, log, nil)
	if err != nil {
		return err
	}
	_, err = runner.RunOnce(ctx)
	return err
}

func newRetentionRunner(pool *pgxpool.Pool, cfg config.Config, log *slog.Logger, rec retention.Recorder) (*retention.Runner, error) {
	policy := retention.Policy{IdempotencyKeys: cfg.IdempotencyRetention, OutboxEvents: cfg.OutboxRetention}
	store := postgres.NewRetentionStore(pool, retentionBatchSize, retentionBatchTimeout)
	return retention.NewRunner(store, policy, time.Now, log.With("component", "retention"), rec)
}

func serve(ctx context.Context, stop context.CancelFunc, log *slog.Logger) error {
	cfg, err := config.Load(true)
	if err != nil {
		return err
	}
	log.Warn("DEV_AUTH enabled: X-Workspace-ID header is trusted without verification. " +
		"INSECURE - local development only, not production authentication.")

	pool, err := postgres.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	store := postgres.NewTaskStore(pool, dbQueryTimeout)
	svc := task.NewService(store, time.Now, uuid.New)

	// One explicit registry for the process; never the global default.
	reg := metrics.NewRegistry()
	reg.MustRegister(metrics.NewPoolCollector(poolStats(pool)))
	handler := httpapi.NewHandler(svc, httpapi.DevHeaderAuthenticator{}, pool, log, metrics.NewHTTP(reg))

	// The retention job stops when serve returns (on any path) or on a
	// signal; serve waits for it before the deferred pool.Close.
	retentionCtx, stopRetention := context.WithCancel(ctx)
	retentionDone := make(chan struct{})
	if cfg.RetentionInterval > 0 {
		runner, err := newRetentionRunner(pool, cfg, log, metrics.NewRetention(reg))
		if err != nil {
			stopRetention()
			return err
		}
		log.Info("retention job enabled", "interval", cfg.RetentionInterval.String(),
			"idempotency_retention", cfg.IdempotencyRetention.String(), "outbox_retention", cfg.OutboxRetention.String())
		go func() {
			defer close(retentionDone)
			runner.Run(retentionCtx, cfg.RetentionInterval)
		}()
	} else {
		close(retentionDone)
		log.Info("retention job disabled: RETENTION_INTERVAL=0; run `actionflow retention` externally")
	}
	defer func() {
		stopRetention()
		<-retentionDone
	}()

	servers := []namedServer{{"api", newServer(cfg.HTTPAddr, handler)}}
	if cfg.MetricsAddr != "" {
		// Separate listener: the API port never serves /metrics and the
		// metrics port never serves the task API.
		servers = append(servers, namedServer{"metrics", newServer(cfg.MetricsAddr, metrics.Handler(reg, log))})
	} else {
		log.Info("metrics server disabled: METRICS_ADDR is empty")
	}

	errCh := make(chan error, len(servers))
	for _, s := range servers {
		go func() {
			log.Info("listening", "server", s.name, "addr", s.srv.Addr)
			if err := s.srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- fmt.Errorf("%s server: %w", s.name, err)
			}
		}()
	}

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	// Restore default signal handling: a second SIGINT/SIGTERM exits immediately.
	stop()
	log.Info("draining", "delay", drainDelay.String())
	handler.StartDraining()
	time.Sleep(drainDelay)

	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	// The API server stops first, so the metrics server can still be scraped
	// while in-flight API requests finish.
	var errs []error
	for _, s := range servers {
		if err := s.srv.Shutdown(shutdownCtx); err != nil {
			errs = append(errs, fmt.Errorf("graceful shutdown of %s server: %w", s.name, err))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	log.Info("stopped")
	return nil
}

type namedServer struct {
	name string
	srv  *http.Server
}

// newServer returns an HTTP server with bounded timeouts and header size.
func newServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
}

// poolStats adapts pgxpool statistics to the metrics package, so neither
// internal/postgres nor internal/metrics depends on the other.
func poolStats(pool *pgxpool.Pool) func() metrics.PoolStats {
	return func() metrics.PoolStats {
		s := pool.Stat()
		return metrics.PoolStats{
			AcquiredConns:        s.AcquiredConns(),
			IdleConns:            s.IdleConns(),
			TotalConns:           s.TotalConns(),
			MaxConns:             s.MaxConns(),
			AcquireCount:         s.AcquireCount(),
			AcquireDuration:      s.AcquireDuration(),
			EmptyAcquireCount:    s.EmptyAcquireCount(),
			CanceledAcquireCount: s.CanceledAcquireCount(),
		}
	}
}
