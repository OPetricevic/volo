package migrate

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// pgStore implements store on a single dedicated connection, because the advisory
// lock is session-level and must be taken and released on the same connection.
type pgStore struct {
	conn *pgxpool.Conn
}

func (s *pgStore) lock(ctx context.Context) error {
	_, err := s.conn.Exec(ctx, "SELECT pg_advisory_lock($1)", advisoryLockKey)
	return err
}

func (s *pgStore) unlock(ctx context.Context) error {
	_, err := s.conn.Exec(ctx, "SELECT pg_advisory_unlock($1)", advisoryLockKey)
	return err
}

func (s *pgStore) ensureTable(ctx context.Context) error {
	_, err := s.conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    TEXT PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`)
	return err
}

func (s *pgStore) applied(ctx context.Context) (map[string]bool, error) {
	rows, err := s.conn.Query(ctx, "SELECT version FROM schema_migrations")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	done := map[string]bool{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		done[v] = true
	}
	return done, rows.Err()
}

func (s *pgStore) tableExists(ctx context.Context, name string) (bool, error) {
	var exists bool
	err := s.conn.QueryRow(ctx, "SELECT to_regclass($1::text) IS NOT NULL", name).Scan(&exists)
	return exists, err
}

func (s *pgStore) apply(ctx context.Context, version, sql string) error {
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return err
	}
	// Rollback after a successful Commit is a no-op.
	defer tx.Rollback(context.Background())

	// No arguments => pgx uses the simple protocol, so multi-statement files work.
	if _, err := tx.Exec(ctx, sql); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations (version) VALUES ($1)", version); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *pgStore) record(ctx context.Context, version string) error {
	_, err := s.conn.Exec(ctx,
		"INSERT INTO schema_migrations (version) VALUES ($1) ON CONFLICT DO NOTHING", version)
	return err
}
