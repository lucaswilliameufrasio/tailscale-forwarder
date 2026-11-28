package main

import (
	"database/sql"
	"errors"
	"fmt"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func resolveMigrationDir() string {
	dir := os.Getenv("GOOSE_MIGRATION_DIR")
	if dir == "" {
		return "./database/migrations"
	}
	return dir
}

func resolveCommand(args []string) string {
	if len(args) > 0 {
		return args[0]
	}
	return "up"
}

func main() {
	control := os.Getenv("CONTROL_SOURCE")
	if control != "postgres" {
		fmt.Fprintln(os.Stderr, "skipping migrations: CONTROL_SOURCE="+control)
		return
	}

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		exitErr(errors.New("DATABASE_URL is required when CONTROL_SOURCE=postgres"))
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		exitErr(fmt.Errorf("open database: %w", err))
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		exitErr(fmt.Errorf("ping database: %w", err))
	}

	if err := goose.SetDialect("postgres"); err != nil {
		exitErr(fmt.Errorf("set goose dialect: %w", err))
	}

	migrationDir := resolveMigrationDir()
	command := resolveCommand(os.Args[1:])

	switch command {
	case "up":
		err = runUpMigrations(db, migrationDir)
	case "down":
		err = goose.Down(db, migrationDir)
	case "status":
		err = goose.Status(db, migrationDir)
	case "reset":
		err = goose.Reset(db, migrationDir)
	default:
		exitErr(fmt.Errorf("unsupported command %q (use: up, down, status, reset)", command))
	}

	if err != nil {
		exitErr(fmt.Errorf("goose %s failed: %w", command, err))
	}
}

func runUpMigrations(db *sql.DB, directory string) error {
	return goose.Up(db, directory, goose.WithAllowMissing())
}

func exitErr(err error) {
	fmt.Fprintln(os.Stderr, err.Error())
	os.Exit(1)
}
