package testutil

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
	"github.com/testcontainers/testcontainers-go/wait"
	"github.com/volo/volo-api/internal/migrate"
	"github.com/volo/volo-api/migrations"
)

// TestDB holds a test Postgres container and connection pool.
type TestDB struct {
	Pool      *pgxpool.Pool
	Container testcontainers.Container
}

// TestRedis holds a test Redis container and client.
type TestRedis struct {
	Client    *redis.Client
	Container testcontainers.Container
}

// SetupPostgres spins up an ephemeral Postgres container, applies ALL migrations with the
// same runner the API uses at startup, and returns a pool. Tests therefore see the real
// schema (an earlier version applied only 001_initial.sql, which hid a missing column).
func SetupPostgres(t *testing.T) *TestDB {
	t.Helper()
	db := SetupEmptyPostgres(t)

	if _, err := migrate.Run(context.Background(), db.Pool, migrations.FS); err != nil {
		t.Fatalf("failed to apply migrations: %v", err)
	}
	return db
}

// SetupEmptyPostgres spins up an ephemeral Postgres container with NO schema applied
// (SetupPostgres pre-applies 001_initial.sql). Used to test the migration runner itself.
func SetupEmptyPostgres(t *testing.T) *TestDB {
	t.Helper()
	ctx := context.Background()

	container, err := postgres.Run(ctx,
		"postgres:16-alpine",
		postgres.WithDatabase("volo_test"),
		postgres.WithUsername("test"),
		postgres.WithPassword("test"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(30*time.Second),
		),
	)
	if err != nil {
		t.Fatalf("failed to start postgres container: %v", err)
	}

	connStr, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("failed to get connection string: %v", err)
	}

	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		t.Fatalf("failed to connect to test database: %v", err)
	}

	t.Cleanup(func() {
		pool.Close()
		container.Terminate(ctx)
	})

	return &TestDB{Pool: pool, Container: container}
}

// SetupRedis spins up an ephemeral Redis container and returns a client.
func SetupRedis(t *testing.T) *TestRedis {
	t.Helper()
	ctx := context.Background()

	container, err := tcredis.Run(ctx,
		"redis:7-alpine",
		testcontainers.WithWaitStrategy(
			wait.ForLog("Ready to accept connections").
				WithStartupTimeout(15*time.Second),
		),
	)
	if err != nil {
		t.Fatalf("failed to start redis container: %v", err)
	}

	endpoint, err := container.Endpoint(ctx, "")
	if err != nil {
		t.Fatalf("failed to get redis endpoint: %v", err)
	}

	client := redis.NewClient(&redis.Options{
		Addr: endpoint,
	})

	t.Cleanup(func() {
		client.Close()
		container.Terminate(ctx)
	})

	return &TestRedis{Client: client, Container: container}
}
