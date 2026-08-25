package migration

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+t.TempDir()+"/migration.db?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestLoadReturnsOrderedChecksummedMigrations(t *testing.T) {
	migrations, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(migrations) != 3 {
		t.Fatalf("migration count = %d", len(migrations))
	}
	for index, migration := range migrations {
		wantVersion := index + 1
		if migration.Version != wantVersion {
			t.Fatalf("migration %d version = %d", index, migration.Version)
		}
		if len(migration.Checksum) != 64 {
			t.Fatalf("migration %d checksum length = %d", index, len(migration.Checksum))
		}
		if migration.SQL == "" || !strings.HasSuffix(migration.Name, ".sql") {
			t.Fatalf("incomplete migration: %+v", migration)
		}
	}
}

func TestApplyCreatesSchemaAndIsIdempotent(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	if err := Apply(ctx, db); err != nil {
		t.Fatalf("first apply: %v", err)
	}
	if err := Apply(ctx, db); err != nil {
		t.Fatalf("second apply: %v", err)
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatalf("recorded migrations = %d", count)
	}
	for _, table := range []string{"users", "sessions", "zones", "zone_quotas", "reservations", "payments", "passes", "venues", "gate_checks", "museum_slots", "museum_bookings", "closures", "exceptional_releases", "idempotency_records", "audit_events", "outbox_jobs", "refunds", "offline_uploads"} {
		var name string
		if err := db.QueryRowContext(ctx, `SELECT name FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&name); err != nil {
			t.Fatalf("table %s absent: %v", table, err)
		}
	}
}

func TestApplyRejectsChecksumConflictWithoutChangingData(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	if err := Apply(ctx, db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE schema_migrations SET checksum='tampered' WHERE version=2`); err != nil {
		t.Fatal(err)
	}
	err := Apply(ctx, db)
	if err == nil || !strings.Contains(err.Error(), "checksum conflict") {
		t.Fatalf("error = %v", err)
	}
	var tableCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='reservations'`).Scan(&tableCount); err != nil {
		t.Fatal(err)
	}
	if tableCount != 1 {
		t.Fatal("conflict handling deleted schema")
	}
}

func TestApplyHonorsCancelledContext(t *testing.T) {
	db := openTestDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Apply(ctx, db); err == nil {
		t.Fatal("cancelled migration succeeded")
	}
}
