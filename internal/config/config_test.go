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
			for _, k := range []string{"DATABASE_URL", "DEV_AUTH", "HTTP_ADDR"} {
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
