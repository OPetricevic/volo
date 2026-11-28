package migrate

import (
	"context"
	"errors"
	"reflect"
	"regexp"
	"strconv"
	"testing"
	"testing/fstest"

	"github.com/volo/volo-api/migrations"
)

// fakeStore is an in-memory store that records every call.
type fakeStore struct {
	tracked  map[string]bool
	tables   map[string]bool
	calls    []string
	failOn   string // version whose apply() fails
	lockErr  error
	locked   bool
	unlocked bool
}

func newFake() *fakeStore {
	return &fakeStore{tracked: map[string]bool{}, tables: map[string]bool{}}
}

func (f *fakeStore) lock(context.Context) error {
	if f.lockErr != nil {
		return f.lockErr
	}
	f.locked = true
	return nil
}
func (f *fakeStore) unlock(context.Context) error { f.unlocked = true; return nil }
func (f *fakeStore) ensureTable(context.Context) error {
	f.calls = append(f.calls, "ensure")
	return nil
}
func (f *fakeStore) applied(context.Context) (map[string]bool, error) {
	out := map[string]bool{}
	for k := range f.tracked {
		out[k] = true
	}
	return out, nil
}
func (f *fakeStore) tableExists(_ context.Context, name string) (bool, error) {
	return f.tables[name], nil
}
func (f *fakeStore) apply(_ context.Context, version, _ string) error {
	if version == f.failOn {
		return errors.New("boom")
	}
	f.calls = append(f.calls, "apply:"+version)
	f.tracked[version] = true
	return nil
}
func (f *fakeStore) record(_ context.Context, version string) error {
	f.calls = append(f.calls, "record:"+version)
	f.tracked[version] = true
	return nil
}

func testFS(names ...string) fstest.MapFS {
	m := fstest.MapFS{}
	for _, n := range names {
		m[n] = &fstest.MapFile{Data: []byte("-- " + n)}
	}
	return m
}

func TestFreshDatabaseAppliesAllInOrder(t *testing.T) {
	st := newFake()
	// Deliberately unordered in the map; must apply 001, 002, 010.
	applied, err := run(context.Background(), st, testFS("010_c.sql", "001_initial.sql", "002_macros.sql"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"001_initial.sql", "002_macros.sql", "010_c.sql"}
	if !reflect.DeepEqual(applied, want) {
		t.Fatalf("applied %v, want %v", applied, want)
	}
	if !st.locked || !st.unlocked {
		t.Fatalf("lock/unlock not paired: locked=%v unlocked=%v", st.locked, st.unlocked)
	}
}

func TestSecondRunIsNoOp(t *testing.T) {
	st := newFake()
	fsys := testFS("001_initial.sql", "002_macros.sql")
	if _, err := run(context.Background(), st, fsys); err != nil {
		t.Fatal(err)
	}
	applied, err := run(context.Background(), st, fsys)
	if err != nil || len(applied) != 0 {
		t.Fatalf("second run applied %v, err %v; want nothing", applied, err)
	}
}

func TestOnlyPendingAreApplied(t *testing.T) {
	st := newFake()
	st.tracked["001_initial.sql"] = true
	applied, err := run(context.Background(), st, testFS("001_initial.sql", "002_macros.sql"))
	if err != nil || !reflect.DeepEqual(applied, []string{"002_macros.sql"}) {
		t.Fatalf("applied %v err %v", applied, err)
	}
}

func TestBaselineAdoptsHandAppliedSchema(t *testing.T) {
	st := newFake()
	st.tables["users"] = true
	st.tables["macros"] = true
	applied, err := run(context.Background(), st, testFS("001_initial.sql", "002_macros.sql", "003_new.sql"))
	if err != nil {
		t.Fatal(err)
	}
	// 001 and 002 adopted (recorded, NOT run); only 003 actually applied.
	if !reflect.DeepEqual(applied, []string{"003_new.sql"}) {
		t.Fatalf("applied %v", applied)
	}
	want := []string{"ensure", "record:001_initial.sql", "record:002_macros.sql", "apply:003_new.sql"}
	if !reflect.DeepEqual(st.calls, want) {
		t.Fatalf("calls %v, want %v", st.calls, want)
	}
}

func TestBaselinePartial(t *testing.T) {
	st := newFake()
	st.tables["users"] = true // 001 applied by hand, macros table missing
	applied, err := run(context.Background(), st, testFS("001_initial.sql", "002_macros.sql"))
	if err != nil || !reflect.DeepEqual(applied, []string{"002_macros.sql"}) {
		t.Fatalf("applied %v err %v", applied, err)
	}
	if !st.tracked["001_initial.sql"] {
		t.Fatal("001 should have been adopted")
	}
}

func TestBaselineDoesNotRunWhenAlreadyTracking(t *testing.T) {
	// A tracked database must never be "adopted" again, even if a sentinel table exists.
	st := newFake()
	st.tracked["001_initial.sql"] = true
	st.tables["macros"] = true
	_, err := run(context.Background(), st, testFS("001_initial.sql", "002_macros.sql"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range st.calls {
		if c == "record:002_macros.sql" {
			t.Fatalf("002 was adopted on an already-tracked database: %v", st.calls)
		}
	}
}

func TestFailureStopsAndReturnsProgress(t *testing.T) {
	st := newFake()
	st.failOn = "002_macros.sql"
	applied, err := run(context.Background(), st, testFS("001_initial.sql", "002_macros.sql", "003_x.sql"))
	if err == nil {
		t.Fatal("expected error")
	}
	if !regexp.MustCompile(`002_macros\.sql`).MatchString(err.Error()) {
		t.Fatalf("error should name the failing migration: %v", err)
	}
	if !reflect.DeepEqual(applied, []string{"001_initial.sql"}) {
		t.Fatalf("applied %v; 001 should be done, 002/003 not", applied)
	}
	if st.tracked["002_macros.sql"] || st.tracked["003_x.sql"] {
		t.Fatalf("failed/later migrations must not be recorded: %v", st.tracked)
	}
	if !st.unlocked {
		t.Fatal("lock must be released on failure")
	}
}

func TestLockFailureAppliesNothing(t *testing.T) {
	st := newFake()
	st.lockErr = errors.New("no lock")
	applied, err := run(context.Background(), st, testFS("001_initial.sql"))
	if err == nil || len(applied) != 0 {
		t.Fatalf("applied %v err %v", applied, err)
	}
	if st.unlocked {
		t.Fatal("must not unlock a lock that was never taken")
	}
}

func TestBadFileNameRejectedBeforeAnythingRuns(t *testing.T) {
	for _, bad := range []string{"1_short.sql", "001-initial.sql", "001_Initial.sql", "initial.sql"} {
		st := newFake()
		_, err := run(context.Background(), st, testFS("001_ok.sql", bad))
		if err == nil {
			t.Errorf("%q should be rejected", bad)
		}
		if len(st.calls) != 0 {
			t.Errorf("%q: nothing may run when a name is invalid, got %v", bad, st.calls)
		}
	}
}

func TestNonSQLFilesIgnored(t *testing.T) {
	fsys := testFS("001_initial.sql", "README.md", "embed.go")
	applied, err := run(context.Background(), newFake(), fsys)
	if err != nil || !reflect.DeepEqual(applied, []string{"001_initial.sql"}) {
		t.Fatalf("applied %v err %v", applied, err)
	}
}

// Guards the real embedded migrations: valid names, contiguous numbering, non-empty.
func TestEmbeddedMigrationsAreWellFormed(t *testing.T) {
	names, err := listMigrations(migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) < 2 {
		t.Fatalf("expected at least 001 and 002, got %v", names)
	}
	for i, n := range names {
		num, _ := strconv.Atoi(n[:3])
		if num != i+1 {
			t.Errorf("migration numbering gap/dup at %q (position %d)", n, i+1)
		}
		body, err := migrations.FS.ReadFile(n)
		if err != nil || len(body) == 0 {
			t.Errorf("%s unreadable or empty", n)
		}
	}
	// Every baseline sentinel must refer to a migration that actually exists.
	for name := range baselineSentinels {
		found := false
		for _, n := range names {
			if n == name {
				found = true
			}
		}
		if !found {
			t.Errorf("baseline sentinel references missing migration %s", name)
		}
	}
}
