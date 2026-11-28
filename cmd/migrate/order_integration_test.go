//go:build integration

package main

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pressly/goose/v3"
)

func TestRunUpMigrationsAppliesMissingVersionOnce(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Fatal("DATABASE_URL must point to isolated PostgreSQL")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()
	schema := fmt.Sprintf("goose_order_%d", time.Now().UnixNano())
	if _, err := db.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	defer db.Exec("DROP SCHEMA " + schema + " CASCADE")
	if _, err := db.Exec("SET search_path TO " + schema); err != nil {
		t.Fatal(err)
	}
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "20261027000002_newer.sql"), []byte("-- +goose Up\nCREATE TABLE probe (id integer PRIMARY KEY);\n-- +goose Down\nDROP TABLE probe;\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runUpMigrations(db, dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "20261027000001_older.sql"), []byte("-- +goose Up\nINSERT INTO probe VALUES (1);\n-- +goose Down\nDELETE FROM probe;\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := runUpMigrations(db, dir); err != nil {
			t.Fatalf("apply pending older migration and replay: %v", err)
		}
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM probe").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("applied rows = %d, want 1", count)
	}
}
