package migrate_test

import (
	"context"
	"reflect"
	"sync"
	"testing"

	"github.com/volo/volo-api/internal/migrate"
	"github.com/volo/volo-api/internal/testutil"
	"github.com/volo/volo-api/migrations"
)

func tableExists(t *testing.T, db *testutil.TestDB, name string) bool {
	t.Helper()
	var ok bool
	if err := db.Pool.QueryRow(context.Background(), "SELECT to_regclass($1::text) IS NOT NULL", name).Scan(&ok); err != nil {
		t.Fatal(err)
	}
	return ok
}

func versions(t *testing.T, db *testutil.TestDB) []string {
	t.Helper()
	rows, err := db.Pool.Query(context.Background(), "SELECT version FROM schema_migrations ORDER BY version")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	return out
}

func TestRunOnEmptyDatabase(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test (needs Docker)")
	}
	db := testutil.SetupEmptyPostgres(t)
	ctx := context.Background()

	applied, err := migrate.Run(ctx, db.Pool, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"001_initial.sql", "002_macros.sql"}
	if !reflect.DeepEqual(applied, want) {
		t.Fatalf("applied %v, want %v", applied, want)
	}
	for _, tbl := range []string{"users", "commands", "macros", "schema_migrations"} {
		if !tableExists(t, db, tbl) {
			t.Errorf("table %s missing after migrate", tbl)
		}
	}
	if got := versions(t, db); !reflect.DeepEqual(got, want) {
		t.Fatalf("tracked %v, want %v", got, want)
	}

	// Idempotent.
	again, err := migrate.Run(ctx, db.Pool, migrations.FS)
	if err != nil || len(again) != 0 {
		t.Fatalf("second run applied %v err %v", again, err)
	}
}

// A database created by hand (001 via psql, then 002) must be adopted, not re-run
// (re-running 001 would fail with "relation already exists").
func TestRunAdoptsHandBuiltDatabase(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test (needs Docker)")
	}
	db := testutil.SetupEmptyPostgres(t)
	ctx := context.Background()

	for _, f := range []string{"001_initial.sql", "002_macros.sql"} {
		body, err := migrations.FS.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Pool.Exec(ctx, string(body)); err != nil {
			t.Fatalf("hand-applying %s: %v", f, err)
		}
	}

	applied, err := migrate.Run(ctx, db.Pool, migrations.FS)
	if err != nil {
		t.Fatalf("adoption failed: %v", err)
	}
	if len(applied) != 0 {
		t.Fatalf("nothing should be re-applied, got %v", applied)
	}
	if got := versions(t, db); !reflect.DeepEqual(got, []string{"001_initial.sql", "002_macros.sql"}) {
		t.Fatalf("tracked %v", got)
	}
}

// Several API instances starting at once must serialise on the advisory lock.
func TestConcurrentRunnersAreSafe(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test (needs Docker)")
	}
	db := testutil.SetupEmptyPostgres(t)

	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := migrate.Run(context.Background(), db.Pool, migrations.FS)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent runner failed: %v", err)
		}
	}
	if got := versions(t, db); len(got) != 2 {
		t.Fatalf("expected exactly 2 tracked versions, got %v", got)
	}
}
