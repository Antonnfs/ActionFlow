// Package config loads service configuration from the environment.
package config

import (
	"errors"
	"os"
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
	if requireIdentity && !cfg.DevAuth {
		return Config{}, ErrNoIdentityAdapter
	}
	return cfg, nil
}
