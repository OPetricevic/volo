package migrate_test

import (
	"context"
	"io/fs"
	"reflect"
	"sync"
	"testing"

	"github.com/volo/volo-api/internal/migrate"
	"github.com/volo/volo-api/internal/testutil"
	"github.com/volo/volo-api/migrations"
)

// allMigrations lists the embedded migration file names in order (so these tests keep
// working as new migrations are added).
func allMigrations(t *testing.T) []string {
	t.Helper()
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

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
	want := allMigrations(t)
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

	// Hand-apply every migration except the newest one: that simulates a database that is
	// one release behind and must get exactly the missing migration applied.
	all := allMigrations(t)
	for _, f := range all[:len(all)-1] {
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
	if want := all[len(all)-1:]; !reflect.DeepEqual(applied, want) {
		t.Fatalf("only the newest migration should run, got %v want %v", applied, want)
	}
	if got := versions(t, db); !reflect.DeepEqual(got, all) {
		t.Fatalf("tracked %v, want %v", got, all)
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
	if got := versions(t, db); len(got) != len(allMigrations(t)) {
		t.Fatalf("expected exactly %d tracked versions, got %v", len(allMigrations(t)), got)
	}
}
