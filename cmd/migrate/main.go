package main

import (
	"context"
	"fmt"
	"os"
	"sort"

	"main/internal/config"
	"main/pkg/logger"

	"github.com/jackc/pgx/v5/pgxpool"
)

type migration struct {
	name string
	up   string
	down string
}

var migrations = []migration{
	{
		name: "001_create_services",
		up: `
			CREATE TABLE IF NOT EXISTS proxies_services (
				id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
				name        TEXT NOT NULL,
				source_port INTEGER NOT NULL UNIQUE,
				target_host TEXT NOT NULL,
				target_port INTEGER NOT NULL,
				https       BOOLEAN NOT NULL DEFAULT false,
				enabled     BOOLEAN NOT NULL DEFAULT true,
				created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
				updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
			);
		`,
		down: `DROP TABLE IF EXISTS proxies_services;`,
	},
}

func main() {
	config.Load()

	if config.Cfg.ControlSource != "postgres" {
		logger.Stderr.Error("migrate requires CONTROL_SOURCE=postgres")
		os.Exit(1)
	}

	ctx := context.Background()

	pool, err := pgxpool.New(ctx, config.Cfg.DatabaseURL)
	if err != nil {
		logger.Stderr.Error("connect to database", logger.ErrAttr(err))
		os.Exit(1)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		logger.Stderr.Error("ping database", logger.ErrAttr(err))
		os.Exit(1)
	}

	if _, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			name       TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)
	`); err != nil {
		logger.Stderr.Error("create migrations tracking table", logger.ErrAttr(err))
		os.Exit(1)
	}

	applied := map[string]bool{}
	rows, err := pool.Query(ctx, `SELECT name FROM schema_migrations ORDER BY name`)
	if err != nil {
		logger.Stderr.Error("query applied migrations", logger.ErrAttr(err))
		os.Exit(1)
	}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			logger.Stderr.Error("scan migration name", logger.ErrAttr(err))
			os.Exit(1)
		}
		applied[name] = true
	}
	rows.Close()

	sort.Slice(migrations, func(i, j int) bool {
		return migrations[i].name < migrations[j].name
	})

	for _, m := range migrations {
		if applied[m.name] {
			logger.Stdout.Info(fmt.Sprintf("migration %s already applied, skipping", m.name))
			continue
		}

		logger.Stdout.Info(fmt.Sprintf("applying migration: %s", m.name))

		tx, err := pool.Begin(ctx)
		if err != nil {
			logger.Stderr.Error("begin transaction", logger.ErrAttr(err))
			os.Exit(1)
		}

		if _, err := tx.Exec(ctx, m.up); err != nil {
			tx.Rollback(ctx)
			logger.Stderr.Error(fmt.Sprintf("apply migration %s", m.name), logger.ErrAttr(err))
			os.Exit(1)
		}

		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (name) VALUES ($1)`, m.name); err != nil {
			tx.Rollback(ctx)
			logger.Stderr.Error("record migration", logger.ErrAttr(err))
			os.Exit(1)
		}

		if err := tx.Commit(ctx); err != nil {
			logger.Stderr.Error("commit migration", logger.ErrAttr(err))
			os.Exit(1)
		}

		logger.Stdout.Info(fmt.Sprintf("applied migration: %s", m.name))
	}

	logger.Stdout.Info("all migrations applied")
}
