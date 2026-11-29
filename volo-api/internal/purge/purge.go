// Package purge permanently erases accounts that were deactivated (soft-deleted) long enough ago.
//
// DELETE /auth/account only sets users.deleted_at, which gives a short grace period. This job is
// what actually removes the data, so a deletion request is honoured without anyone running SQL.
package purge

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// advisoryLockKey serialises purge runs across API instances ("volo" + "purge" folded into an int).
const advisoryLockKey int64 = 0x766f6c6f_70757267

// Once erases every user deactivated before cutoff and returns how many were removed.
//
// Rows that reference the user with ON DELETE CASCADE (credentials, devices, sessions, commands,
// patterns, tokens, macros) go with it. audit_logs has no cascade and is kept for security
// forensics, but is de-identified first: user id, IP address, user agent and metadata are cleared.
//
// It is a no-op (0, nil) when another instance is already purging.
func Once(ctx context.Context, pool *pgxpool.Pool, cutoff time.Time) (int64, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("purge: begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	var locked bool
	if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock($1)`, advisoryLockKey).Scan(&locked); err != nil {
		return 0, fmt.Errorf("purge: lock: %w", err)
	}
	if !locked {
		return 0, nil
	}

	const doomed = `SELECT id FROM users WHERE deleted_at IS NOT NULL AND deleted_at < $1`

	if _, err := tx.Exec(ctx,
		`UPDATE audit_logs
		    SET user_id = NULL, ip_address = NULL, user_agent = NULL, metadata = '{}'::jsonb
		  WHERE user_id IN (`+doomed+`)`, cutoff); err != nil {
		return 0, fmt.Errorf("purge: de-identify audit logs: %w", err)
	}

	tag, err := tx.Exec(ctx, `DELETE FROM users WHERE id IN (`+doomed+`)`, cutoff)
	if err != nil {
		return 0, fmt.Errorf("purge: delete users: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("purge: commit: %w", err)
	}
	return tag.RowsAffected(), nil
}

// Run purges once shortly after start, then every interval, until ctx is cancelled.
// retention is how long a deactivated account is kept before it is erased.
func Run(ctx context.Context, pool *pgxpool.Pool, retention, interval time.Duration) {
	slog.Info("account purge enabled", "retention", retention.String(), "interval", interval.String())

	tick := func() {
		n, err := Once(ctx, pool, time.Now().Add(-retention))
		switch {
		case err != nil:
			slog.Error("account purge failed", "error", err)
		case n > 0:
			slog.Info("purged deactivated accounts", "count", n)
		}
	}

	select {
	case <-ctx.Done():
		return
	case <-time.After(time.Minute): // let the server finish starting first
	}
	tick()

	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			tick()
		}
	}
}
