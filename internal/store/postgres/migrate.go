package postgres

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"path"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Migration is one file of migrations/: its name without ".sql", its SQL,
// and whether it must run outside a transaction.
type Migration struct {
	Name          string
	SQL           string
	NoTransaction bool
}

// NoTransactionMarker, starting a line of a migration (a reason may
// follow), runs it outside a transaction: some statements refuse to run
// inside one (create index concurrently). Such a file holds one statement.
const NoTransactionMarker = "-- migrate: no transaction"

// migrationsLock is the advisory lock replicas take while migrating, so
// only one applies a migration and the others wait for it.
const migrationsLock = "flashsale-tickets/migrations"

// Migrations reads every .sql file of fsys's root, in name order.
func Migrations(fsys fs.FS) ([]Migration, error) {
	names, err := fs.Glob(fsys, "*.sql")
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	out := make([]Migration, 0, len(names))
	for _, n := range names {
		b, err := fs.ReadFile(fsys, n)
		if err != nil {
			return nil, err
		}
		sql := string(b)
		out = append(out, Migration{Name: strings.TrimSuffix(path.Base(n), ".sql"), SQL: sql, NoTransaction: hasMarker(sql)})
	}
	return out, nil
}

func hasMarker(sql string) bool {
	for _, line := range strings.Split(sql, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), NoTransactionMarker) {
			return true
		}
	}
	return false
}

// Pending is ms without the ones already applied, in order.
func Pending(ms []Migration, applied map[string]bool) []Migration {
	var out []Migration
	for _, m := range ms {
		if !applied[m.Name] {
			out = append(out, m)
		}
	}
	return out
}

// Migrate applies the migrations db hasn't had yet, in name order, and
// records each in schema_migrations. Each runs in a transaction of its own
// (unless it's marked NoTransactionMarker), so a failed one changes
// nothing and stops the service: it's tried again on the next start.
// Replicas starting together take turns.
func Migrate(ctx context.Context, db *pgxpool.Pool, fsys fs.FS, log *slog.Logger) error {
	ms, err := Migrations(fsys)
	if err != nil {
		return fmt.Errorf("migrations: %w", err)
	}
	conn, err := db.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("migrations: %w", err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "select pg_advisory_lock(hashtext($1))", migrationsLock); err != nil {
		return fmt.Errorf("migrations: lock: %w", err)
	}
	defer func() {
		_, _ = conn.Exec(context.WithoutCancel(ctx), "select pg_advisory_unlock(hashtext($1))", migrationsLock)
	}()
	if _, err := conn.Exec(ctx, `create table if not exists schema_migrations (
		name text primary key,
		applied_at timestamptz not null default now()
	)`); err != nil {
		return fmt.Errorf("migrations: %w", err)
	}
	applied, err := appliedNames(ctx, conn.Conn())
	if err != nil {
		return err
	}
	for _, m := range Pending(ms, applied) {
		if err := apply(ctx, conn.Conn(), m); err != nil {
			return fmt.Errorf("migration %s: %w", m.Name, err)
		}
		log.Info("migrated", "migration", m.Name)
	}
	return nil
}

func appliedNames(ctx context.Context, conn *pgx.Conn) (map[string]bool, error) {
	rows, err := conn.Query(ctx, "select name from schema_migrations")
	if err != nil {
		return nil, fmt.Errorf("migrations: %w", err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("migrations: %w", err)
	}
	out := make(map[string]bool, len(names))
	for _, n := range names {
		out[n] = true
	}
	return out, nil
}

const recordMigration = "insert into schema_migrations (name) values ($1)"

// apply runs one migration and records it: together in one transaction,
// or one after the other for a NoTransactionMarker one (whose statement
// should be safe to run again, e.g. "if not exists", in case the record
// doesn't make it).
func apply(ctx context.Context, conn *pgx.Conn, m Migration) error {
	if m.NoTransaction {
		if _, err := conn.Exec(ctx, m.SQL); err != nil {
			return err
		}
		_, err := conn.Exec(ctx, recordMigration, m.Name)
		return err
	}
	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, m.SQL); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, recordMigration, m.Name)
		return err
	})
}
