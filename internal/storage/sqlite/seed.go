package sqlite

import (
	"context"
	"fmt"
	"time"

	"github.com/11DingKing/lushan-visit-pass-go/internal/auth"
	"github.com/11DingKing/lushan-visit-pass-go/internal/repository"
)

func (d *DB) SeedDevelopment(ctx context.Context, now time.Time, location *time.Location) error {
	passwordHash, err := auth.HashPassword("change-me-now")
	if err != nil {
		return fmt.Errorf("hash development password: %w", err)
	}
	users := []struct{ id, email, role, name, identity string }{
		{"usr_visitor", "visitor@example.test", "visitor", "Sample Visitor", "VISITOR-000001"},
		{"usr_inspector", "inspector@example.test", "inspector", "Sample Inspector", "STAFF-INSPECT-001"},
		{"usr_venue", "venue@example.test", "venue_admin", "Sample Venue Admin", "STAFF-VENUE-001"},
		{"usr_dispatcher", "dispatcher@example.test", "dispatcher", "Sample Dispatcher", "STAFF-DISPATCH-001"},
	}
	localNow := now.In(location)
	tomorrow := time.Date(localNow.Year(), localNow.Month(), localNow.Day()+1, 9, 0, 0, 0, location)
	return d.WithinTx(ctx, func(tx repository.Tx) error {
		concrete := tx.(*transaction)
		for _, user := range users {
			if _, err := concrete.tx.ExecContext(ctx, `INSERT INTO users(id, email, password_hash, role, real_name, identity_no, active, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, 1, ?, ?) ON CONFLICT(id) DO NOTHING`, user.id, user.email, passwordHash, user.role, user.name, user.identity, encodeTime(now), encodeTime(now)); err != nil {
				return fmt.Errorf("seed user %s: %w", user.id, err)
			}
		}
		zones := []struct {
			id, name string
			capacity int
		}{
			{"zone_guling", "Guling Scenic Zone", 5000},
			{"zone_wulaofeng", "Wulaofeng Scenic Zone", 1800},
		}
		for _, zone := range zones {
			if _, err := concrete.tx.ExecContext(ctx, `INSERT INTO zones(id, name, capacity, version, created_at, updated_at) VALUES(?, ?, ?, 1, ?, ?) ON CONFLICT(id) DO NOTHING`, zone.id, zone.name, zone.capacity, encodeTime(now), encodeTime(now)); err != nil {
				return fmt.Errorf("seed zone %s: %w", zone.id, err)
			}
		}
		venues := []struct{ id, zoneID, name, kind, repeat string }{
			{"venue_flower_path", "zone_guling", "Flower Path", "scenic", "multiple"},
			{"venue_wulaofeng_gate", "zone_wulaofeng", "Wulaofeng Gate", "scenic", "once_per_day"},
			{"venue_lushan_museum", "zone_guling", "Lushan Museum", "museum", "once_per_day"},
		}
		for _, venue := range venues {
			if _, err := concrete.tx.ExecContext(ctx, `INSERT INTO venues(id, zone_id, name, kind, repeat_policy, active, created_at) VALUES(?, ?, ?, ?, ?, 1, ?) ON CONFLICT(id) DO NOTHING`, venue.id, venue.zoneID, venue.name, venue.kind, venue.repeat, encodeTime(now)); err != nil {
				return fmt.Errorf("seed venue %s: %w", venue.id, err)
			}
		}
		if _, err := concrete.tx.ExecContext(ctx, `INSERT INTO museum_slots(id, venue_id, starts_at, ends_at, capacity, reserved, version) VALUES(?, ?, ?, ?, 100, 0, 1) ON CONFLICT(id) DO NOTHING`, "slot_museum_tomorrow_am", "venue_lushan_museum", encodeTime(tomorrow), encodeTime(tomorrow.Add(2*time.Hour))); err != nil {
			return fmt.Errorf("seed museum slot: %w", err)
		}
		return nil
	})
}
