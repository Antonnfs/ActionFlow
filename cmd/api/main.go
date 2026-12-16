// Command api runs the ActionFlow service.
//
//	actionflow serve    start the HTTP API
//	actionflow migrate  apply database migrations and exit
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

	"actionflow/internal/config"
	"actionflow/internal/httpapi"
	"actionflow/internal/postgres"
	"actionflow/internal/task"
)

const (
	dbQueryTimeout  = 5 * time.Second
	shutdownTimeout = 15 * time.Second
	// drainDelay is how long readiness reports 503 before the listener stops,
	// giving load balancers time to stop routing new requests here.
	drainDelay = 5 * time.Second
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: actionflow serve|migrate")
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
	default:
		fmt.Fprintln(os.Stderr, "usage: actionflow serve|migrate")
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
	handler := httpapi.NewHandler(svc, httpapi.DevHeaderAuthenticator{}, pool, log)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.HTTPAddr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("http server: %w", err)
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
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	log.Info("stopped")
	return nil
}
