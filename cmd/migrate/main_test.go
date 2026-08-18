package main

import "testing"

func TestResolveMigrationDir(t *testing.T) {
	t.Setenv("GOOSE_MIGRATION_DIR", "")
	if got := resolveMigrationDir(); got != "./database/migrations" {
		t.Fatalf("expected default migrations dir, got %q", got)
	}

	t.Setenv("GOOSE_MIGRATION_DIR", "/custom/migrations")
	if got := resolveMigrationDir(); got != "/custom/migrations" {
		t.Fatalf("expected /custom/migrations, got %q", got)
	}
}

func TestResolveCommand(t *testing.T) {
	if got := resolveCommand(nil); got != "up" {
		t.Fatalf("expected default command up, got %q", got)
	}
	if got := resolveCommand([]string{"down"}); got != "down" {
		t.Fatalf("expected down, got %q", got)
	}
}
