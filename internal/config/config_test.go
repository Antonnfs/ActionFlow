package config

import (
	"errors"
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name            string
		env             map[string]string
		requireIdentity bool
		wantErr         error
		wantAddr        string
	}{
		{"no identity adapter", map[string]string{"DATABASE_URL": "postgres://x"}, true, ErrNoIdentityAdapter, ""},
		{"DEV_AUTH must be exactly true", map[string]string{"DATABASE_URL": "postgres://x", "DEV_AUTH": "1"}, true, ErrNoIdentityAdapter, ""},
		{"dev auth enabled", map[string]string{"DATABASE_URL": "postgres://x", "DEV_AUTH": "true"}, true, nil, ":8080"},
		{"migrate needs no identity", map[string]string{"DATABASE_URL": "postgres://x", "HTTP_ADDR": ":9"}, false, nil, ":9"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for _, k := range []string{"DATABASE_URL", "DEV_AUTH", "HTTP_ADDR", "METRICS_ADDR"} {
				t.Setenv(k, tc.env[k])
			}
			cfg, err := Load(tc.requireIdentity)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if err == nil && cfg.HTTPAddr != tc.wantAddr {
				t.Fatalf("HTTPAddr = %q, want %q", cfg.HTTPAddr, tc.wantAddr)
			}
		})
	}

	t.Setenv("DATABASE_URL", "")
	if _, err := Load(false); err == nil {
		t.Fatal("missing DATABASE_URL must fail")
	}
}

func TestLoadMetricsAddr(t *testing.T) {
	tests := []struct {
		name, httpAddr, metricsAddr string
		want                        string
		wantErr                     bool
	}{
		{"unset disables the metrics server", "", "", "", false},
		{"set", "", ":9090", ":9090", false},
		{"loopback only", ":8080", "127.0.0.1:9090", "127.0.0.1:9090", false},
		{"same as default HTTP_ADDR", "", ":8080", "", true},
		{"same as explicit HTTP_ADDR", ":9", ":9", "", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://x")
			t.Setenv("DEV_AUTH", "true")
			t.Setenv("HTTP_ADDR", tc.httpAddr)
			t.Setenv("METRICS_ADDR", tc.metricsAddr)
			cfg, err := Load(true)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if err == nil && cfg.MetricsAddr != tc.want {
				t.Fatalf("MetricsAddr = %q, want %q", cfg.MetricsAddr, tc.want)
			}
		})
	}
}

func TestLoadRetention(t *testing.T) {
	tests := []struct {
		name                               string
		idem, outbox, interval             string
		wantIdem, wantOutbox, wantInterval time.Duration
		wantErr                            bool
	}{
		{"defaults", "", "", "", 720 * time.Hour, 2160 * time.Hour, time.Hour, false},
		{"explicit", "48h", "168h", "15m", 48 * time.Hour, 168 * time.Hour, 15 * time.Minute, false},
		{"interval 0 disables the job", "", "", "0", 720 * time.Hour, 2160 * time.Hour, 0, false},
		{"minimum is one hour", "1h", "1h", "", time.Hour, time.Hour, time.Hour, false},
		{"1m is a minute, not a month", "1m", "", "", 0, 0, 0, true},
		{"outbox below minimum", "", "59m", "", 0, 0, 0, true},
		{"no day unit", "30d", "", "", 0, 0, 0, true},
		{"unparseable outbox", "", "soon", "", 0, 0, 0, true},
		{"negative interval", "", "", "-1h", 0, 0, 0, true},
		{"unparseable interval", "", "", "hourly", 0, 0, 0, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://x")
			t.Setenv("IDEMPOTENCY_RETENTION", tc.idem)
			t.Setenv("OUTBOX_RETENTION", tc.outbox)
			t.Setenv("RETENTION_INTERVAL", tc.interval)
			cfg, err := Load(false)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if err != nil {
				return
			}
			if cfg.IdempotencyRetention != tc.wantIdem || cfg.OutboxRetention != tc.wantOutbox || cfg.RetentionInterval != tc.wantInterval {
				t.Fatalf("got %s/%s/%s, want %s/%s/%s", cfg.IdempotencyRetention, cfg.OutboxRetention, cfg.RetentionInterval,
					tc.wantIdem, tc.wantOutbox, tc.wantInterval)
			}
		})
	}
}
