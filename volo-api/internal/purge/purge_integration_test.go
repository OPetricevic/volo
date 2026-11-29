package purge

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/volo/volo-api/internal/testutil"
)

func count(t *testing.T, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

// seedUser creates a user with one row in every table that references users, plus an audit log
// carrying identifying data. deletedAt nil means an active account.
func seedUser(t *testing.T, pool *pgxpool.Pool, email string, deletedAt *time.Time) string {
	t.Helper()
	ctx := context.Background()
	var id string
	if err := pool.QueryRow(ctx,
		`INSERT INTO users (id, email, deleted_at) VALUES (gen_random_uuid(), $1, $2) RETURNING id::text`,
		email, deletedAt).Scan(&id); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	stmts := []string{
		`INSERT INTO credentials (id, user_id, provider, password_hash) VALUES (gen_random_uuid(), $1::text::uuid, 'password', 'x')`,
		`INSERT INTO devices (id, user_id, device_id) VALUES (gen_random_uuid(), $1::text::uuid, 'dev-' || $1::text)`,
		`INSERT INTO sessions (id, user_id, device_id, token_hash, expires_at)
		   SELECT gen_random_uuid(), $1::text::uuid, d.id, 'tok-' || $1::text, now() + interval '1 day' FROM devices d WHERE d.user_id = $1::text::uuid`,
		`INSERT INTO commands (id, user_id, transcript, parsed_action) VALUES (gen_random_uuid(), $1::text::uuid, 'open youtube', 'open')`,
		`INSERT INTO patterns (id, user_id, pattern_type, value) VALUES (gen_random_uuid(), $1::text::uuid, 'site', 'youtube')`,
		`INSERT INTO tokens (id, user_id, type, token_hash, expires_at) VALUES (gen_random_uuid(), $1::text::uuid, 'password_reset', 'h-' || $1::text, now() + interval '1 day')`,
		`INSERT INTO macros (id, user_id, trigger_phrase, name) VALUES (gen_random_uuid(), $1::text::uuid, 'morning', 'Morning')`,
		`INSERT INTO audit_logs (id, user_id, request_id, action, status, metadata, ip_address, user_agent)
		   VALUES (gen_random_uuid(), $1::text::uuid, 'req-' || $1::text, 'login', 'ok', '{"email":"a@b.c"}', '203.0.113.9', 'Mozilla/5.0')`,
	}
	for _, q := range stmts {
		if _, err := pool.Exec(ctx, q, id); err != nil {
			t.Fatalf("seed %q: %v", q[:40], err)
		}
	}
	return id
}

func TestOnce_ErasesOnlyAccountsPastRetention(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db := testutil.SetupPostgres(t)
	ctx := context.Background()

	old := time.Now().Add(-45 * 24 * time.Hour)
	recent := time.Now().Add(-2 * 24 * time.Hour)
	oldID := seedUser(t, db.Pool, "old@example.com", &old)
	recentID := seedUser(t, db.Pool, "recent@example.com", &recent)
	activeID := seedUser(t, db.Pool, "active@example.com", nil)

	n, err := Once(ctx, db.Pool, time.Now().Add(-30*24*time.Hour))
	if err != nil {
		t.Fatalf("Once: %v", err)
	}
	if n != 1 {
		t.Fatalf("purged %d users, want 1", n)
	}

	// The expired account and everything attached to it is gone.
	for _, table := range []string{"credentials", "devices", "sessions", "commands", "patterns", "tokens", "macros"} {
		if c := count(t, db.Pool, `SELECT count(*) FROM `+table+` WHERE user_id = $1`, oldID); c != 0 {
			t.Errorf("%s still has %d rows for the purged user", table, c)
		}
	}
	if c := count(t, db.Pool, `SELECT count(*) FROM users WHERE id = $1`, oldID); c != 0 {
		t.Errorf("purged user still exists")
	}

	// Its audit log survives, de-identified.
	if c := count(t, db.Pool, `SELECT count(*) FROM audit_logs WHERE request_id = $1`, "req-"+oldID); c != 1 {
		t.Fatalf("audit log rows for purged user = %d, want 1 (kept)", c)
	}
	var uid *string
	var ip, ua *string
	var meta string
	if err := db.Pool.QueryRow(ctx,
		`SELECT user_id::text, host(ip_address), user_agent, metadata::text FROM audit_logs WHERE request_id = $1`,
		"req-"+oldID).Scan(&uid, &ip, &ua, &meta); err != nil {
		t.Fatalf("read audit log: %v", err)
	}
	if uid != nil || ip != nil || ua != nil || meta != "{}" {
		t.Errorf("audit log not de-identified: user=%v ip=%v ua=%v meta=%s", uid, ip, ua, meta)
	}

	// Recently deactivated and active accounts are untouched, with their data.
	for _, id := range []string{recentID, activeID} {
		if c := count(t, db.Pool, `SELECT count(*) FROM users WHERE id = $1`, id); c != 1 {
			t.Errorf("user %s was removed", id)
		}
		if c := count(t, db.Pool, `SELECT count(*) FROM commands WHERE user_id = $1`, id); c != 1 {
			t.Errorf("commands for %s were removed", id)
		}
	}

	// Running again finds nothing.
	if n, err := Once(ctx, db.Pool, time.Now().Add(-30*24*time.Hour)); err != nil || n != 0 {
		t.Errorf("second run = (%d, %v), want (0, nil)", n, err)
	}
}

func TestOnce_SkipsWhenAnotherInstanceHoldsTheLock(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db := testutil.SetupPostgres(t)
	ctx := context.Background()

	old := time.Now().Add(-45 * 24 * time.Hour)
	seedUser(t, db.Pool, "old@example.com", &old)

	// Another session holds the purge lock.
	conn, err := db.Pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, advisoryLockKey); err != nil {
		t.Fatal(err)
	}

	n, err := Once(ctx, db.Pool, time.Now().Add(-30*24*time.Hour))
	if err != nil || n != 0 {
		t.Fatalf("Once while locked = (%d, %v), want (0, nil)", n, err)
	}
	if c := count(t, db.Pool, `SELECT count(*) FROM users`); c != 1 {
		t.Errorf("user was purged despite the lock")
	}
}
