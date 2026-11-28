package repository

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/volo/volo-api/internal/testutil"
)

// Regression test: users.settings used to exist only in hand-edited databases (no migration
// created it), so GET /settings returned 500 on a fresh database. testutil.SetupPostgres now
// builds the schema from the real migrations, so this fails if the column ever goes missing.
func TestSettingsRepository_GetUpdateRoundTrip(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	db := testutil.SetupPostgres(t)
	repo := NewSettingsRepository(db.Pool)
	ctx := context.Background()

	newUser := func() string {
		id := uuid.NewString()
		if _, err := db.Pool.Exec(ctx, `INSERT INTO users (id) VALUES ($1)`, id); err != nil {
			t.Fatalf("insert user: %v", err)
		}
		return id
	}
	alice, bob := newUser(), newUser()

	// A new user gets the defaults.
	got, err := repo.Get(ctx, alice)
	if err != nil {
		t.Fatalf("Get on a fresh database must not fail: %v", err)
	}
	if got.MicMode != "always" || got.WakeWord != "hey volo" || got.Language != "en-US" || got.Theme != "dark" {
		t.Fatalf("unexpected defaults: %+v", got)
	}

	// Update persists, and only for that user.
	want := &UserSettings{MicMode: "once", WakeWord: "ok volo", Language: "de-AT", Theme: "light"}
	if err := repo.Update(ctx, alice, want); err != nil {
		t.Fatalf("Update: %v", err)
	}
	got, err = repo.Get(ctx, alice)
	if err != nil {
		t.Fatal(err)
	}
	if *got != *want {
		t.Fatalf("round trip: got %+v want %+v", got, want)
	}
	other, err := repo.Get(ctx, bob)
	if err != nil {
		t.Fatal(err)
	}
	if other.MicMode != "always" {
		t.Fatalf("settings leaked between users: %+v", other)
	}

	// Soft-deleted users have no settings (matches the query's deleted_at filter).
	if _, err := db.Pool.Exec(ctx, `UPDATE users SET deleted_at = now() WHERE id = $1`, bob); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Get(ctx, bob); err == nil {
		t.Fatal("expected an error for a soft-deleted user")
	}
}
