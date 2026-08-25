package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/11DingKing/lushan-visit-pass-go/internal/domain"
	"github.com/11DingKing/lushan-visit-pass-go/internal/repository"
)

func testDB(t *testing.T) (*DB, context.Context) {
	t.Helper()
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db, ctx
}

func insertFixtures(t *testing.T, db *DB, now time.Time, capacity int) {
	t.Helper()
	statements := []struct {
		query string
		args  []any
	}{
		{`INSERT INTO users(id,email,password_hash,role,real_name,identity_no,active,created_at,updated_at) VALUES(?,?,?,?,?,?,1,?,?)`, []any{"visitor", "visitor@test", "hash", "visitor", "Visitor", "IDENTITY-001", encodeTime(now), encodeTime(now)}},
		{`INSERT INTO users(id,email,password_hash,role,real_name,identity_no,active,created_at,updated_at) VALUES(?,?,?,?,?,?,1,?,?)`, []any{"inspector", "inspector@test", "hash", "inspector", "Inspector", "IDENTITY-002", encodeTime(now), encodeTime(now)}},
		{`INSERT INTO zones(id,name,capacity,version,created_at,updated_at) VALUES(?,?,?,1,?,?)`, []any{"zone", "Zone", capacity, encodeTime(now), encodeTime(now)}},
		{`INSERT INTO venues(id,zone_id,name,kind,repeat_policy,active,created_at) VALUES(?,?,?,?,?,1,?)`, []any{"venue", "zone", "Venue", "scenic", "once_per_day", encodeTime(now)}},
	}
	for _, statement := range statements {
		if _, err := db.db.ExecContext(context.Background(), statement.query, statement.args...); err != nil {
			t.Fatalf("fixture: %v", err)
		}
	}
}

func TestOpenPingAndRestartRecovery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "recovery.db")
	ctx := context.Background()
	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 25, 10, 0, 0, 0, time.UTC)
	insertFixtures(t, db, now, 2)
	reservation := domain.Reservation{ID: "reservation", VisitorID: "visitor", ZoneID: "zone", VisitDate: now.Add(24 * time.Hour), Status: domain.ReservationHeld, Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := db.CreateReservation(ctx, reservation); err != nil {
		t.Fatal(err)
	}
	if err := db.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err := reopened.ReservationByID(ctx, reservation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != reservation.ID || got.Status != domain.ReservationHeld {
		t.Fatalf("recovered reservation = %+v", got)
	}
}

func TestWithinTxRollsBackCrossEntityWrites(t *testing.T) {
	db, ctx := testDB(t)
	now := time.Date(2026, 8, 25, 10, 0, 0, 0, time.UTC)
	insertFixtures(t, db, now, 1)
	visit := now.Add(24 * time.Hour)
	sentinel := errors.New("audit unavailable")
	err := db.WithinTx(ctx, func(tx repository.Tx) error {
		zone, err := tx.ZoneByID(ctx, "zone")
		if err != nil {
			return err
		}
		if err := tx.EnsureQuota(ctx, zone, visit, now); err != nil {
			return err
		}
		if err := tx.ClaimQuota(ctx, zone.ID, visit, now); err != nil {
			return err
		}
		if err := tx.CreateReservation(ctx, domain.Reservation{ID: "rolled-back", VisitorID: "visitor", ZoneID: zone.ID, VisitDate: visit, Status: domain.ReservationHeld, Version: 1, CreatedAt: now, UpdatedAt: now}); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("error = %v", err)
	}
	if _, err := db.ReservationByID(ctx, "rolled-back"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("rolled back reservation visible: %v", err)
	}
	var reserved int
	if err := db.db.QueryRowContext(ctx, `SELECT reserved FROM zone_quotas WHERE zone_id='zone' AND visit_date=?`, encodeDate(visit)).Scan(&reserved); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("quota row survived rollback: reserved=%d err=%v", reserved, err)
	}
}

func TestConcurrentQuotaClaimsNeverOversell(t *testing.T) {
	db, ctx := testDB(t)
	now := time.Date(2026, 8, 25, 10, 0, 0, 0, time.UTC)
	insertFixtures(t, db, now, 3)
	visit := now.Add(48 * time.Hour)
	zone, err := db.ZoneByID(ctx, "zone")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.EnsureQuota(ctx, zone, visit, now); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 20)
	var wait sync.WaitGroup
	for index := 0; index < 20; index++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			<-start
			err := db.WithinTx(ctx, func(tx repository.Tx) error {
				return tx.ClaimQuota(ctx, "zone", visit, now.Add(time.Duration(index)*time.Millisecond))
			})
			results <- err
		}(index)
	}
	close(start)
	wait.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
			continue
		}
		if !errors.Is(err, domain.ErrCapacityExhausted) && !errors.Is(err, domain.ErrVersionConflict) {
			t.Fatalf("unexpected claim error: %v", err)
		}
	}
	if successes != 3 {
		t.Fatalf("successful claims = %d, want 3", successes)
	}
	var reserved, capacity int
	if err := db.db.QueryRowContext(ctx, `SELECT reserved, capacity FROM zone_quotas WHERE zone_id='zone' AND visit_date=?`, encodeDate(visit)).Scan(&reserved, &capacity); err != nil {
		t.Fatal(err)
	}
	if reserved != 3 || capacity != 3 {
		t.Fatalf("quota reserved/capacity = %d/%d", reserved, capacity)
	}
}

func TestOptimisticReservationUpdateRejectsStaleVersion(t *testing.T) {
	db, ctx := testDB(t)
	now := time.Date(2026, 8, 25, 10, 0, 0, 0, time.UTC)
	insertFixtures(t, db, now, 2)
	reservation := domain.Reservation{ID: "reservation", VisitorID: "visitor", ZoneID: "zone", VisitDate: now.Add(24 * time.Hour), Status: domain.ReservationHeld, Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := db.CreateReservation(ctx, reservation); err != nil {
		t.Fatal(err)
	}
	reservation.Status, reservation.Version = domain.ReservationCancelled, 2
	if err := db.UpdateReservation(ctx, reservation, 1); err != nil {
		t.Fatal(err)
	}
	reservation.Status, reservation.Version = domain.ReservationActive, 2
	if err := db.UpdateReservation(ctx, reservation, 1); !errors.Is(err, domain.ErrVersionConflict) {
		t.Fatalf("stale update error = %v", err)
	}
	got, err := db.ReservationByID(ctx, reservation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.ReservationCancelled {
		t.Fatalf("stale update overwrote status: %s", got.Status)
	}
}

func TestForeignKeysAreEnforced(t *testing.T) {
	db, ctx := testDB(t)
	now := time.Now()
	err := db.CreateReservation(ctx, domain.Reservation{ID: "bad", VisitorID: "missing", ZoneID: "missing", VisitDate: now, Status: domain.ReservationHeld, Version: 1, CreatedAt: now, UpdatedAt: now})
	if err == nil {
		t.Fatal("foreign key violation accepted")
	}
}

func TestClassifyNotFoundAndConflict(t *testing.T) {
	db, ctx := testDB(t)
	if _, err := db.UserByID(ctx, "missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("not found error = %v", err)
	}
	now := time.Now()
	insertFixtures(t, db, now, 2)
	if _, err := db.db.ExecContext(ctx, `INSERT INTO users(id,email,password_hash,role,real_name,identity_no,active,created_at,updated_at) VALUES(?,?,?,?,?,?,1,?,?)`, "other", "visitor@test", "hash", "visitor", "Other", "OTHER-ID", encodeTime(now), encodeTime(now)); err == nil {
		t.Fatal("duplicate fixture accepted")
	}
	if got := fmt.Sprint(classify(sql.ErrNoRows, "thing")); got == "" || !errors.Is(classify(sql.ErrNoRows, "thing"), domain.ErrNotFound) {
		t.Fatalf("classification = %q", got)
	}
}
