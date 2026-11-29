package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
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
		SELECT id, name, source_port, target_host, target_port, https, enabled,
			protocol, allow_users, allow_nodes, allow_tags, max_conns, idle_timeout_seconds,
			created_at, updated_at
		FROM proxies_services
		ORDER BY source_port
	`)
	if err != nil {
		return nil, fmt.Errorf("query: %w", err)
	}
	defer rows.Close()

	var services []proxies.Service
	for rows.Next() {
		service, err := scanService(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("scan: %w", err)
		}
		services = append(services, service)
	}

	if services == nil {
		services = []proxies.Service{}
	}

	return services, rows.Err()
}

func (r *Repository) Get(ctx context.Context, id string) (proxies.Service, error) {
	var scanned proxies.Service
	err := scanRow(r.pool.QueryRow(ctx, `
		SELECT id, name, source_port, target_host, target_port, https, enabled,
			protocol, allow_users, allow_nodes, allow_tags, max_conns, idle_timeout_seconds,
			created_at, updated_at
		FROM proxies_services
		WHERE id = $1
	`, id), &scanned)

	if err == pgx.ErrNoRows {
		return proxies.Service{}, fmt.Errorf("service %q: %w", id, proxies.ErrNotFound)
	}

	if err != nil {
		return proxies.Service{}, fmt.Errorf("get: %w", err)
	}

	return scanned, nil
}

func (r *Repository) Create(ctx context.Context, s proxies.Service) (proxies.Service, error) {
	now := time.Now().UTC()
	var created proxies.Service
	protocol, users, nodes, tags, maxConns, idle := storedPolicy(s)
	err := scanRow(r.pool.QueryRow(ctx, `
		INSERT INTO proxies_services (
			name, source_port, target_host, target_port, https, enabled,
			protocol, allow_users, allow_nodes, allow_tags, max_conns, idle_timeout_seconds,
			created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		RETURNING id, name, source_port, target_host, target_port, https, enabled,
			protocol, allow_users, allow_nodes, allow_tags, max_conns, idle_timeout_seconds,
			created_at, updated_at
	`, s.Name, s.SourcePort, s.TargetAddr, s.TargetPort, s.HTTPS, s.Enabled,
		protocol, users, nodes, tags, maxConns, idle, now, now), &created)
	if err != nil {
		if name, port := uniqueConflict(err); name {
			return proxies.Service{}, fmt.Errorf("%w: %s", proxies.ErrNameInUse, s.Name)
		} else if port {
			return proxies.Service{}, fmt.Errorf("%w: %d", proxies.ErrSourcePortInUse, s.SourcePort)
		}
		return proxies.Service{}, fmt.Errorf("insert: %w", err)
	}

	return created, nil
}

func (r *Repository) Update(ctx context.Context, s proxies.Service) (proxies.Service, error) {
	now := time.Now().UTC()
	var updated proxies.Service
	protocol, users, nodes, tags, maxConns, idle := storedPolicy(s)
	err := scanRow(r.pool.QueryRow(ctx, `
		UPDATE proxies_services
		SET name = $1, source_port = $2, target_host = $3, target_port = $4, https = $5, enabled = $6,
			protocol = $7, allow_users = $8, allow_nodes = $9, allow_tags = $10, max_conns = $11,
			idle_timeout_seconds = $12, updated_at = $13
		WHERE id = $14
		RETURNING id, name, source_port, target_host, target_port, https, enabled,
			protocol, allow_users, allow_nodes, allow_tags, max_conns, idle_timeout_seconds,
			created_at, updated_at
	`, s.Name, s.SourcePort, s.TargetAddr, s.TargetPort, s.HTTPS, s.Enabled,
		protocol, users, nodes, tags, maxConns, idle, now, s.ID), &updated)

	if err == pgx.ErrNoRows {
		return proxies.Service{}, fmt.Errorf("service %q: %w", s.ID, proxies.ErrNotFound)
	}

	if err != nil {
		if name, port := uniqueConflict(err); name {
			return proxies.Service{}, fmt.Errorf("%w: %s", proxies.ErrNameInUse, s.Name)
		} else if port {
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

func storedPolicy(s proxies.Service) (protocol, users, nodes, tags string, maxConns, idle int) {
	s.Normalize()
	return s.Protocol, strings.Join(s.AllowUsers, ","), strings.Join(s.AllowNodes, ","), strings.Join(s.AllowTags, ","), s.MaxConns, s.IdleSeconds
}

type scanner func(dest ...any) error

func scanService(scan scanner) (proxies.Service, error) {
	var (
		s     proxies.Service
		users string
		nodes string
		tags  string
		idle  int
	)
	err := scan(&s.ID, &s.Name, &s.SourcePort, &s.TargetAddr, &s.TargetPort, &s.HTTPS, &s.Enabled,
		&s.Protocol, &users, &nodes, &tags, &s.MaxConns, &idle, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return proxies.Service{}, err
	}
	s.AllowUsers = splitList(users)
	s.AllowNodes = splitList(nodes)
	s.AllowTags = splitList(tags)
	s.IdleSeconds = idle
	s.Normalize()
	return s, nil
}

func scanRow(row pgx.Row, dest *proxies.Service) error {
	service, err := scanService(row.Scan)
	if err != nil {
		return err
	}
	*dest = service
	return nil
}

func splitList(value string) []string {
	if value == "" {
		return nil
	}
	return strings.Split(value, ",")
}

func uniqueConflict(err error) (name bool, port bool) {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return false, false
	}
	if pgErr.ConstraintName == "proxies_services_name_key" {
		return true, false
	}
	return false, true
}
