package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/proxies"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pashagolub/pgxmock/v6"
)

var (
	serviceCols  = []string{"id", "name", "source_port", "target_host", "target_port", "https", "enabled", "protocol", "allow_users", "allow_nodes", "allow_tags", "max_conns", "idle_timeout_seconds", "created_at", "updated_at"}
	serviceQuery = `FROM proxies_services`
	createQuery  = `INSERT INTO proxies_services`
	updateQuery  = `UPDATE proxies_services`
	deleteQuery  = `DELETE FROM proxies_services`
)

func newTestRepo(t *testing.T) (*Repository, pgxmock.PgxPoolIface) {
	t.Helper()
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("create mock pool: %v", err)
	}
	return newRepository(pool), pool
}

func mustAddRow(t *testing.T, rows *pgxmock.Rows, vals ...any) {
	t.Helper()
	rows.AddRow(vals...)
}

func serviceRow(id string) []any {
	now := time.Now().UTC()
	return []any{id, "db", 5432, "db.internal", 5432, false, true, "tcp", "", "", "", 0, 0, now, now}
}

func TestRepositoryList(t *testing.T) {
	repo, pool := newTestRepo(t)

	rows := pgxmock.NewRows(serviceCols)
	mustAddRow(t, rows, serviceRow("a")...)
	mustAddRow(t, rows, serviceRow("b")...)
	pool.ExpectQuery(serviceQuery).WillReturnRows(rows)

	services, err := repo.List(context.Background())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(services) != 2 {
		t.Fatalf("expected 2 services, got %d", len(services))
	}
	if services[0].SourcePort != 5432 || services[0].TargetAddr != "db.internal" {
		t.Fatalf("unexpected service: %+v", services[0])
	}
}

func TestRepositoryListEmpty(t *testing.T) {
	repo, pool := newTestRepo(t)

	pool.ExpectQuery(serviceQuery).WillReturnRows(pgxmock.NewRows(serviceCols))

	services, err := repo.List(context.Background())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if services == nil || len(services) != 0 {
		t.Fatalf("expected empty slice, got %#v", services)
	}
}

func TestRepositoryGet(t *testing.T) {
	repo, pool := newTestRepo(t)

	rows := pgxmock.NewRows(serviceCols)
	mustAddRow(t, rows, serviceRow("svc-1")...)
	pool.ExpectQuery(serviceQuery).WithArgs("svc-1").WillReturnRows(rows)

	svc, err := repo.Get(context.Background(), "svc-1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if svc.ID != "svc-1" {
		t.Fatalf("expected id svc-1, got %q", svc.ID)
	}
}

func TestRepositoryGetNotFound(t *testing.T) {
	repo, pool := newTestRepo(t)

	pool.ExpectQuery(serviceQuery).WithArgs("missing").WillReturnRows(pgxmock.NewRows(serviceCols))

	_, err := repo.Get(context.Background(), "missing")
	if !errors.Is(err, proxies.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestRepositoryCreate(t *testing.T) {
	repo, pool := newTestRepo(t)

	rows := pgxmock.NewRows(serviceCols)
	mustAddRow(t, rows, serviceRow("new-id")...)
	pool.ExpectQuery(createQuery).
		WithArgs("db", 5432, "db.internal", 5432, false, true, "tcp", "", "", "", 0, 0, pgxmock.AnyArg(), pgxmock.AnyArg()).
		WillReturnRows(rows)

	svc := proxies.Service{Name: "db", SourcePort: 5432, TargetAddr: "db.internal", TargetPort: 5432, Enabled: true}
	created, err := repo.Create(context.Background(), svc)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.ID != "new-id" {
		t.Fatalf("expected id new-id, got %q", created.ID)
	}
}

func TestRepositoryCreateUniqueViolation(t *testing.T) {
	repo, pool := newTestRepo(t)

	pool.ExpectQuery(createQuery).
		WithArgs("db", 5432, "db.internal", 5432, false, true, "tcp", "", "", "", 0, 0, pgxmock.AnyArg(), pgxmock.AnyArg()).
		WillReturnError(&pgconn.PgError{Code: "23505", Message: "duplicate key"})

	svc := proxies.Service{Name: "db", SourcePort: 5432, TargetAddr: "db.internal", TargetPort: 5432, Enabled: true}
	_, err := repo.Create(context.Background(), svc)
	if !errors.Is(err, proxies.ErrSourcePortInUse) {
		t.Fatalf("expected ErrSourcePortInUse, got %v", err)
	}
}

func TestRepositoryCreateNameConflict(t *testing.T) {
	repo, pool := newTestRepo(t)

	pool.ExpectQuery(createQuery).
		WithArgs("db", 5432, "db.internal", 5432, false, true, "tcp", "", "", "", 0, 0, pgxmock.AnyArg(), pgxmock.AnyArg()).
		WillReturnError(&pgconn.PgError{Code: "23505", ConstraintName: "proxies_services_name_key", Message: "duplicate key"})

	svc := proxies.Service{Name: "db", SourcePort: 5432, TargetAddr: "db.internal", TargetPort: 5432, Enabled: true}
	_, err := repo.Create(context.Background(), svc)
	if !errors.Is(err, proxies.ErrNameInUse) {
		t.Fatalf("expected ErrNameInUse, got %v", err)
	}
}

func TestRepositoryCreateUnexpectedError(t *testing.T) {
	repo, pool := newTestRepo(t)

	pool.ExpectQuery(createQuery).
		WithArgs("db", 5432, "db.internal", 5432, false, true, "tcp", "", "", "", 0, 0, pgxmock.AnyArg(), pgxmock.AnyArg()).
		WillReturnError(pgx.ErrTxClosed)

	svc := proxies.Service{Name: "db", SourcePort: 5432, TargetAddr: "db.internal", TargetPort: 5432, Enabled: true}
	_, err := repo.Create(context.Background(), svc)
	if errors.Is(err, proxies.ErrSourcePortInUse) {
		t.Fatalf("expected raw error, got ErrSourcePortInUse")
	}
}

func TestRepositoryUpdate(t *testing.T) {
	repo, pool := newTestRepo(t)

	rows := pgxmock.NewRows(serviceCols)
	now := time.Now().UTC()
	mustAddRow(t, rows, "svc-1", "db", 5433, "db.internal", 5432, false, true, "tcp", "", "", "", 0, 0, now, now)
	pool.ExpectQuery(updateQuery).
		WithArgs("db", 5433, "db.internal", 5432, false, true, "tcp", "", "", "", 0, 0, pgxmock.AnyArg(), "svc-1").
		WillReturnRows(rows)

	svc := proxies.Service{ID: "svc-1", Name: "db", SourcePort: 5433, TargetAddr: "db.internal", TargetPort: 5432, Enabled: true}
	updated, err := repo.Update(context.Background(), svc)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.SourcePort != 5433 {
		t.Fatalf("expected source_port 5433, got %d", updated.SourcePort)
	}
}

func TestRepositoryUpdateNotFound(t *testing.T) {
	repo, pool := newTestRepo(t)

	pool.ExpectQuery(updateQuery).
		WithArgs("db", 5432, "db.internal", 5432, false, true, "tcp", "", "", "", 0, 0, pgxmock.AnyArg(), "missing").
		WillReturnRows(pgxmock.NewRows(serviceCols))

	svc := proxies.Service{ID: "missing", Name: "db", SourcePort: 5432, TargetAddr: "db.internal", TargetPort: 5432, Enabled: true}
	_, err := repo.Update(context.Background(), svc)
	if !errors.Is(err, proxies.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestRepositoryUpdateUniqueViolation(t *testing.T) {
	repo, pool := newTestRepo(t)

	pool.ExpectQuery(updateQuery).
		WithArgs("db", 5432, "db.internal", 5432, false, true, "tcp", "", "", "", 0, 0, pgxmock.AnyArg(), "svc-1").
		WillReturnError(&pgconn.PgError{Code: "23505", Message: "duplicate key"})

	svc := proxies.Service{ID: "svc-1", Name: "db", SourcePort: 5432, TargetAddr: "db.internal", TargetPort: 5432, Enabled: true}
	_, err := repo.Update(context.Background(), svc)
	if !errors.Is(err, proxies.ErrSourcePortInUse) {
		t.Fatalf("expected ErrSourcePortInUse, got %v", err)
	}
}

func TestRepositoryDelete(t *testing.T) {
	repo, pool := newTestRepo(t)

	pool.ExpectExec(deleteQuery).WithArgs("svc-1").WillReturnResult(pgconn.NewCommandTag("DELETE 1"))

	if err := repo.Delete(context.Background(), "svc-1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
}

func TestRepositoryDeleteNotFound(t *testing.T) {
	repo, pool := newTestRepo(t)

	pool.ExpectExec(deleteQuery).WithArgs("missing").WillReturnResult(pgconn.NewCommandTag("DELETE 0"))

	err := repo.Delete(context.Background(), "missing")
	if !errors.Is(err, proxies.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
