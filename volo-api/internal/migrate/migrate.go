// Package migrate applies the SQL files in volo-api/migrations to Postgres.
//
// Design:
//   - Files are named NNN_description.sql and applied in lexical order.
//   - Applied versions are tracked in the schema_migrations table.
//   - Each migration runs in its own transaction together with its tracking row,
//     so a failure leaves the database at the previous version.
//   - A session-level advisory lock serialises concurrent runners (e.g. a rolling
//     deploy starting two API instances at once).
//   - Databases created by hand before this runner existed (001/002 applied via psql)
//     are detected and adopted without re-running those files.
//
// Limitation: because each file runs in a transaction, statements that cannot run
// inside one (CREATE INDEX CONCURRENTLY, ALTER TYPE ... ADD VALUE on old Postgres)
// must not be used in migrations.
package migrate

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"regexp"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// advisoryLockKey is an arbitrary constant ("volo" in ASCII) shared by all runners.
const advisoryLockKey int64 = 0x766f6c6f

// baselineSentinels maps migrations that predate this runner to a table each one
// creates. If nothing is tracked yet but the table exists, the migration was applied
// by hand and is recorded rather than re-run. New migrations never need an entry.
var baselineSentinels = map[string]string{
	"001_initial.sql": "users",
	"002_macros.sql":  "macros",
}

var fileNamePattern = regexp.MustCompile(`^\d{3,}_[a-z0-9_]+\.sql$`)

// store is the database surface the runner needs (faked in unit tests).
type store interface {
	lock(ctx context.Context) error
	unlock(ctx context.Context) error
	ensureTable(ctx context.Context) error
	applied(ctx context.Context) (map[string]bool, error)
	tableExists(ctx context.Context, name string) (bool, error)
	// apply runs sql and records version in one transaction.
	apply(ctx context.Context, version, sql string) error
	// record marks version as applied without running it (baseline adoption).
	record(ctx context.Context, version string) error
}

// Run applies all pending migrations from fsys and returns the versions it applied
// (baseline-adopted versions are not included).
func Run(ctx context.Context, pool *pgxpool.Pool, fsys fs.FS) ([]string, error) {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("migrate: acquire connection: %w", err)
	}
	defer conn.Release()
	return run(ctx, &pgStore{conn: conn}, fsys)
}

func run(ctx context.Context, st store, fsys fs.FS) (applied []string, err error) {
	files, err := listMigrations(fsys)
	if err != nil {
		return nil, err
	}

	if err := st.lock(ctx); err != nil {
		return nil, fmt.Errorf("migrate: acquire lock: %w", err)
	}
	defer func() {
		// Use a fresh context: ctx may already be cancelled when we get here.
		uctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if uerr := st.unlock(uctx); uerr != nil && err == nil {
			err = fmt.Errorf("migrate: release lock: %w", uerr)
		}
	}()

	if err := st.ensureTable(ctx); err != nil {
		return nil, fmt.Errorf("migrate: create schema_migrations: %w", err)
	}

	done, err := st.applied(ctx)
	if err != nil {
		return nil, fmt.Errorf("migrate: read applied versions: %w", err)
	}

	// First run on a database that was set up by hand: adopt what is already there.
	if len(done) == 0 {
		for _, name := range files {
			table, ok := baselineSentinels[name]
			if !ok {
				break
			}
			exists, err := st.tableExists(ctx, table)
			if err != nil {
				return nil, fmt.Errorf("migrate: baseline check for %s: %w", name, err)
			}
			if !exists {
				break
			}
			if err := st.record(ctx, name); err != nil {
				return nil, fmt.Errorf("migrate: baseline record %s: %w", name, err)
			}
			done[name] = true
			slog.Info("migration adopted (already present in database)", "version", name)
		}
	}

	for _, name := range files {
		if done[name] {
			continue
		}
		body, err := fs.ReadFile(fsys, name)
		if err != nil {
			return applied, fmt.Errorf("migrate: read %s: %w", name, err)
		}
		start := time.Now()
		if err := st.apply(ctx, name, string(body)); err != nil {
			return applied, fmt.Errorf("migrate: apply %s: %w", name, err)
		}
		applied = append(applied, name)
		slog.Info("migration applied", "version", name, "duration", time.Since(start).Round(time.Millisecond))
	}

	if len(applied) == 0 {
		slog.Info("database schema up to date", "migrations", len(files))
	}
	return applied, nil
}

// listMigrations returns the sorted *.sql names in the root of fsys and rejects
// misnamed files up front (before anything is applied).
func listMigrations(fsys fs.FS) ([]string, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("migrate: read migrations: %w", err)
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if len(name) < 4 || name[len(name)-4:] != ".sql" {
			continue
		}
		if !fileNamePattern.MatchString(name) {
			return nil, fmt.Errorf("migrate: bad migration file name %q (want NNN_description.sql, lowercase)", name)
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}
