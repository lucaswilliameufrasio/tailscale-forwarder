package config

import (
	"os"
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		source  string
		dbURL   string
		apiKey  string
		wantErr bool
	}{
		{
			name:    "env source no db",
			source:  "env",
			wantErr: false,
		},
		{
			name:    "postgres source with db and api key",
			source:  "postgres",
			dbURL:   "postgres://localhost:5432/test",
			apiKey:  "secret",
			wantErr: false,
		},
		{
			name:    "postgres source missing api key",
			source:  "postgres",
			dbURL:   "postgres://localhost:5432/test",
			wantErr: true,
		},
		{
			name:    "postgres source missing db",
			source:  "postgres",
			apiKey:  "secret",
			wantErr: true,
		},
		{
			name:    "invalid source",
			source:  "invalid",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := Config{
				ControlSource:       tt.source,
				DatabaseURL:         tt.dbURL,
				APIKey:              tt.apiKey,
				MaxConnsPerListener: 512,
			}

			errs := c.Validate()

			if tt.wantErr && len(errs) == 0 {
				t.Fatal("expected validation errors, got none")
			}
			if !tt.wantErr && len(errs) > 0 {
				t.Fatalf("expected no validation errors, got: %v", errs)
			}
		})
	}
}

func TestLoad(t *testing.T) {
	setRequiredEnv := func(t *testing.T, hostname string) {
		t.Helper()
		t.Setenv("TS_HOSTNAME", hostname)
		t.Setenv("TS_AUTHKEY", "tskey-test")
	}

	t.Run("valid configuration", func(t *testing.T) {
		setRequiredEnv(t, "My Forwarder")
		t.Setenv("CONTROL_SOURCE", "env")

		cfg, err := Load()
		if err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		if cfg.TSHostname != "my-forwarder" {
			t.Fatalf("expected sanitized hostname my-forwarder, got %q", cfg.TSHostname)
		}
	})

	t.Run("missing auth key", func(t *testing.T) {
		t.Setenv("TS_HOSTNAME", "my-forwarder")

		prev, had := os.LookupEnv("TS_AUTHKEY")
		os.Unsetenv("TS_AUTHKEY")
		defer func() {
			if had {
				os.Setenv("TS_AUTHKEY", prev)
			}
		}()

		_, err := Load()
		if err == nil {
			t.Fatal("expected error for missing TS_AUTHKEY")
		}
	})

	t.Run("invalid hostname", func(t *testing.T) {
		setRequiredEnv(t, "!!!")
		_, err := Load()
		if err == nil {
			t.Fatal("expected error for invalid hostname")
		}
	})

	t.Run("postgres requires database url", func(t *testing.T) {
		setRequiredEnv(t, "my-forwarder")
		t.Setenv("CONTROL_SOURCE", "postgres")
		t.Setenv("DATABASE_URL", "")
		t.Setenv("API_KEY", "secret")

		_, err := Load()
		if err == nil {
			t.Fatal("expected error for missing DATABASE_URL")
		}
	})

	t.Run("postgres requires api key", func(t *testing.T) {
		setRequiredEnv(t, "my-forwarder")
		t.Setenv("CONTROL_SOURCE", "postgres")
		t.Setenv("DATABASE_URL", "postgres://localhost:5432/test")
		t.Setenv("API_KEY", "")

		_, err := Load()
		if err == nil {
			t.Fatal("expected error for missing API_KEY")
		}
	})

	t.Run("postgres valid", func(t *testing.T) {
		setRequiredEnv(t, "my-forwarder")
		t.Setenv("CONTROL_SOURCE", "postgres")
		t.Setenv("DATABASE_URL", "postgres://localhost:5432/test")
		t.Setenv("API_KEY", "secret")

		cfg, err := Load()
		if err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		if !strings.HasPrefix(cfg.DatabaseURL, "postgres://") {
			t.Fatalf("unexpected DATABASE_URL %q", cfg.DatabaseURL)
		}
	})
}

func TestEffectiveAPIKeys(t *testing.T) {
	tests := []struct {
		name   string
		apiKey string
		keys   []string
		want   []string
	}{
		{name: "API_KEYS wins", apiKey: "single", keys: []string{"a", "b"}, want: []string{"a", "b"}},
		{name: "falls back to API_KEY", apiKey: "single", want: []string{"single"}},
		{name: "none", want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := Config{APIKey: tt.apiKey, APIKeys: tt.keys}
			got := c.EffectiveAPIKeys()
			if len(got) != len(tt.want) {
				t.Fatalf("expected %d keys, got %d (%v)", len(tt.want), len(got), got)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("expected key %q, got %q", tt.want[i], got[i])
				}
			}
		})
	}
}
