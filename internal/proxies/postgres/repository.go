package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/proxies"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool poolQuerier
}

type poolQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func NewRepository(ctx context.Context, databaseURL string) (*Repository, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("ping: %w", err)
	}

	return newRepository(pool), nil
}

func newRepository(pool poolQuerier) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Close() {
	if c, ok := r.pool.(interface{ Close() }); ok {
		c.Close()
	}
}

func (r *Repository) List(ctx context.Context) ([]proxies.Service, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, name, source_port, target_host, target_port, https, enabled, created_at, updated_at
		FROM proxies_services
		ORDER BY source_port
	`)
	if err != nil {
		return nil, fmt.Errorf("query: %w", err)
	}
	defer rows.Close()

	var services []proxies.Service
	for rows.Next() {
		var s proxies.Service
		if err := rows.Scan(&s.ID, &s.Name, &s.SourcePort, &s.TargetAddr, &s.TargetPort, &s.HTTPS, &s.Enabled, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan: %w", err)
		}
		services = append(services, s)
	}

	if services == nil {
		services = []proxies.Service{}
	}

	return services, rows.Err()
}

func (r *Repository) Get(ctx context.Context, id string) (proxies.Service, error) {
	var s proxies.Service
	err := r.pool.QueryRow(ctx, `
		SELECT id, name, source_port, target_host, target_port, https, enabled, created_at, updated_at
		FROM proxies_services
		WHERE id = $1
	`, id).Scan(&s.ID, &s.Name, &s.SourcePort, &s.TargetAddr, &s.TargetPort, &s.HTTPS, &s.Enabled, &s.CreatedAt, &s.UpdatedAt)

	if err == pgx.ErrNoRows {
		return proxies.Service{}, fmt.Errorf("service %q: %w", id, proxies.ErrNotFound)
	}

	if err != nil {
		return proxies.Service{}, fmt.Errorf("get: %w", err)
	}

	return s, nil
}

func (r *Repository) Create(ctx context.Context, s proxies.Service) (proxies.Service, error) {
	now := time.Now().UTC()
	var created proxies.Service
	err := r.pool.QueryRow(ctx, `
		INSERT INTO proxies_services (name, source_port, target_host, target_port, https, enabled, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, name, source_port, target_host, target_port, https, enabled, created_at, updated_at
	`, s.Name, s.SourcePort, s.TargetAddr, s.TargetPort, s.HTTPS, s.Enabled, now, now).Scan(
		&created.ID, &created.Name, &created.SourcePort, &created.TargetAddr, &created.TargetPort,
		&created.HTTPS, &created.Enabled, &created.CreatedAt, &created.UpdatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return proxies.Service{}, fmt.Errorf("%w: %d", proxies.ErrSourcePortInUse, s.SourcePort)
		}
		return proxies.Service{}, fmt.Errorf("insert: %w", err)
	}

	return created, nil
}

func (r *Repository) Update(ctx context.Context, s proxies.Service) (proxies.Service, error) {
	now := time.Now().UTC()
	var updated proxies.Service
	err := r.pool.QueryRow(ctx, `
		UPDATE proxies_services
		SET name = $1, source_port = $2, target_host = $3, target_port = $4, https = $5, enabled = $6, updated_at = $7
		WHERE id = $8
		RETURNING id, name, source_port, target_host, target_port, https, enabled, created_at, updated_at
	`, s.Name, s.SourcePort, s.TargetAddr, s.TargetPort, s.HTTPS, s.Enabled, now, s.ID).Scan(
		&updated.ID, &updated.Name, &updated.SourcePort, &updated.TargetAddr, &updated.TargetPort,
		&updated.HTTPS, &updated.Enabled, &updated.CreatedAt, &updated.UpdatedAt,
	)

	if err == pgx.ErrNoRows {
		return proxies.Service{}, fmt.Errorf("service %q: %w", s.ID, proxies.ErrNotFound)
	}

	if err != nil {
		if isUniqueViolation(err) {
			return proxies.Service{}, fmt.Errorf("%w: %d", proxies.ErrSourcePortInUse, s.SourcePort)
		}
		return proxies.Service{}, fmt.Errorf("update: %w", err)
	}

	return updated, nil
}

func (r *Repository) Delete(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM proxies_services WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return fmt.Errorf("service %q: %w", id, proxies.ErrNotFound)
	}

	return nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
