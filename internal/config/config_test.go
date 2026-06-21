package config

import (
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
			dbURL:   "",
			apiKey:  "",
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
			apiKey:  "",
			wantErr: true,
		},
		{
			name:    "postgres source missing db",
			source:  "postgres",
			dbURL:   "",
			apiKey:  "secret",
			wantErr: true,
		},
		{
			name:    "invalid source",
			source:  "invalid",
			dbURL:   "",
			apiKey:  "",
			wantErr: true,
		},
		{
			name:    "empty source defaults to env",
			source:  "",
			dbURL:   "",
			apiKey:  "",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			Cfg.ControlSource = tt.source
			Cfg.DatabaseURL = tt.dbURL
			Cfg.APIKey = tt.apiKey

			errs := Validate()

			if tt.wantErr && len(errs) == 0 {
				t.Fatal("expected validation errors, got none")
			}
			if !tt.wantErr && len(errs) > 0 {
				t.Fatalf("expected no validation errors, got: %v", errs)
			}
		})
	}
}
