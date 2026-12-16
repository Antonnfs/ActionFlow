package config

import (
	"errors"
	"testing"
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
