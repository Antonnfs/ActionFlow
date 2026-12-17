// Package config loads service configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"os"
	"time"
)

// Retention defaults. The periods were chosen by the developer for this
// prototype; confirm them with the data-protection owner before production.
const (
	DefaultIdempotencyRetention = 30 * 24 * time.Hour // 1 month
	DefaultOutboxRetention      = 90 * 24 * time.Hour // 3 months
	DefaultRetentionInterval    = time.Hour
	// minRetention guards against unit mistakes such as "1m" (one minute,
	// not one month) silently wiping idempotency records.
	minRetention = time.Hour
)

// Config is the process configuration.
type Config struct {
	HTTPAddr    string
	DatabaseURL string
	// MetricsAddr is the listen address of the separate Prometheus /metrics
	// server. Empty (the default) means no metrics server is started.
	MetricsAddr string
	// DevAuth enables the INSECURE X-Workspace-ID header identity adapter.
	// It is the only identity adapter in this prototype.
	DevAuth bool
	// IdempotencyRetention and OutboxRetention are how long idempotency
	// records and outbox events are kept before the retention job deletes them.
	IdempotencyRetention time.Duration
	OutboxRetention      time.Duration
	// RetentionInterval is how often `serve` runs the retention job. Zero
	// disables the in-process job (run `actionflow retention` externally).
	RetentionInterval time.Duration
}

// ErrNoIdentityAdapter is returned when no identity adapter is configured.
var ErrNoIdentityAdapter = errors.New(
	"no identity adapter configured: set DEV_AUTH=true to enable the INSECURE local header adapter")

// Load reads the configuration. requireIdentity is false for commands that
// do not serve requests (e.g. migrate).
func Load(requireIdentity bool) (Config, error) {
	cfg := Config{
		HTTPAddr:    os.Getenv("HTTP_ADDR"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		DevAuth:     os.Getenv("DEV_AUTH") == "true",
		MetricsAddr: os.Getenv("METRICS_ADDR"),
	}
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = ":8080"
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if cfg.MetricsAddr != "" && cfg.MetricsAddr == cfg.HTTPAddr {
		return Config{}, errors.New("METRICS_ADDR must differ from HTTP_ADDR: metrics are served on a separate listener")
	}
	var err error
	if cfg.IdempotencyRetention, err = retentionPeriod("IDEMPOTENCY_RETENTION", DefaultIdempotencyRetention); err != nil {
		return Config{}, err
	}
	if cfg.OutboxRetention, err = retentionPeriod("OUTBOX_RETENTION", DefaultOutboxRetention); err != nil {
		return Config{}, err
	}
	if cfg.RetentionInterval, err = duration("RETENTION_INTERVAL", DefaultRetentionInterval); err != nil {
		return Config{}, err
	}
	if cfg.RetentionInterval < 0 {
		return Config{}, errors.New("RETENTION_INTERVAL must not be negative (0 disables the in-process job)")
	}
	if requireIdentity && !cfg.DevAuth {
		return Config{}, ErrNoIdentityAdapter
	}
	return cfg, nil
}

// duration parses a Go duration (e.g. "720h") from env, or returns def if unset.
func duration(env string, def time.Duration) (time.Duration, error) {
	v := os.Getenv(env)
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %w (use a Go duration such as 720h; there is no day unit)", env, err)
	}
	return d, nil
}

func retentionPeriod(env string, def time.Duration) (time.Duration, error) {
	d, err := duration(env, def)
	if err != nil {
		return 0, err
	}
	if d < minRetention {
		return 0, fmt.Errorf("%s must be at least %s, got %s (\"m\" means minutes; 30 days is 720h)", env, minRetention, d)
	}
	return d, nil
}
