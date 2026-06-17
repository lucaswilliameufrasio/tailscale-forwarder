package config

import (
	"testing"
)

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		source  string
		dbURL   string
		wantErr bool
	}{
		{
			name:    "env source no db",
			source:  "env",
			dbURL:   "",
			wantErr: false,
		},
		{
			name:    "postgres source with db",
			source:  "postgres",
			dbURL:   "postgres://localhost:5432/test",
			wantErr: false,
		},
		{
			name:    "postgres source missing db",
			source:  "postgres",
			dbURL:   "",
			wantErr: true,
		},
		{
			name:    "invalid source",
			source:  "invalid",
			dbURL:   "",
			wantErr: true,
		},
		{
			name:    "empty source defaults to env",
			source:  "",
			dbURL:   "",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			Cfg.ControlSource = tt.source
			Cfg.DatabaseURL = tt.dbURL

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
