package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/11DingKing/lushan-visit-pass-go/internal/domain"
	"github.com/11DingKing/lushan-visit-pass-go/internal/repository"
)

const userColumns = `id, email, password_hash, role, real_name, identity_no, active, created_at, updated_at`
const sessionColumns = `token_hash, user_id, expires_at, revoked_at, created_at, last_seen_at`
const reservationColumns = `id, visitor_id, zone_id, visit_date, status, version, replaced_by, created_at, updated_at`
const passColumns = `id, visitor_id, reservation_id, valid_from, valid_until, status, version, created_at, updated_at`

func userByEmail(ctx context.Context, db runner, email string) (domain.User, error) {
	user, err := scanUser(db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE email = ?`, email))
	return user, classify(err, "user by email")
}

func (d *DB) UserByEmail(ctx context.Context, email string) (domain.User, error) {
	return userByEmail(ctx, d.db, email)
}

func (t *transaction) UserByEmail(ctx context.Context, email string) (domain.User, error) {
	return userByEmail(ctx, t.tx, email)
}

func userByID(ctx context.Context, db runner, id string) (domain.User, error) {
	user, err := scanUser(db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE id = ?`, id))
	return user, classify(err, "user")
}

func (d *DB) UserByID(ctx context.Context, id string) (domain.User, error) {
	return userByID(ctx, d.db, id)
}
func (t *transaction) UserByID(ctx context.Context, id string) (domain.User, error) {
	return userByID(ctx, t.tx, id)
}

func sessionByHash(ctx context.Context, db runner, hash string) (domain.Session, error) {
	session, err := scanSession(db.QueryRowContext(ctx, `SELECT `+sessionColumns+` FROM sessions WHERE token_hash = ?`, hash))
	return session, classify(err, "session")
}

func (d *DB) SessionByHash(ctx context.Context, hash string) (domain.Session, error) {
	return sessionByHash(ctx, d.db, hash)
}
func (t *transaction) SessionByHash(ctx context.Context, hash string) (domain.Session, error) {
	return sessionByHash(ctx, t.tx, hash)
}

func zoneByID(ctx context.Context, db runner, id string) (domain.Zone, error) {
	var zone domain.Zone
	var created, updated string
	err := db.QueryRowContext(ctx, `SELECT id, name, capacity, version, created_at, updated_at FROM zones WHERE id = ?`, id).
		Scan(&zone.ID, &zone.Name, &zone.Capacity, &zone.Version, &created, &updated)
	if err != nil {
		return domain.Zone{}, classify(err, "zone")
	}
	zone.CreatedAt, err = decodeTime(created)
	if err == nil {
		zone.UpdatedAt, err = decodeTime(updated)
	}
	return zone, err
}

func (d *DB) ZoneByID(ctx context.Context, id string) (domain.Zone, error) {
	return zoneByID(ctx, d.db, id)
}
func (t *transaction) ZoneByID(ctx context.Context, id string) (domain.Zone, error) {
	return zoneByID(ctx, t.tx, id)
}

func reservationByID(ctx context.Context, db runner, id string) (domain.Reservation, error) {
	reservation, err := scanReservation(db.QueryRowContext(ctx, `SELECT `+reservationColumns+` FROM reservations WHERE id = ?`, id))
	return reservation, classify(err, "reservation")
}

func (d *DB) ReservationByID(ctx context.Context, id string) (domain.Reservation, error) {
	return reservationByID(ctx, d.db, id)
}
func (t *transaction) ReservationByID(ctx context.Context, id string) (domain.Reservation, error) {
	return reservationByID(ctx, t.tx, id)
}

func reservationByIdentityDate(ctx context.Context, db runner, visitorID, zoneID string, date time.Time) (domain.Reservation, error) {
	reservation, err := scanReservation(db.QueryRowContext(ctx, `SELECT `+reservationColumns+` FROM reservations WHERE visitor_id = ? AND zone_id = ? AND visit_date = ?`, visitorID, zoneID, encodeDate(date)))
	return reservation, classify(err, "reservation identity/date")
}

func (d *DB) ReservationByIdentityDate(ctx context.Context, visitorID, zoneID string, date time.Time) (domain.Reservation, error) {
	return reservationByIdentityDate(ctx, d.db, visitorID, zoneID, date)
}
func (t *transaction) ReservationByIdentityDate(ctx context.Context, visitorID, zoneID string, date time.Time) (domain.Reservation, error) {
	return reservationByIdentityDate(ctx, t.tx, visitorID, zoneID, date)
}

func paymentByReservation(ctx context.Context, db runner, reservationID string) (domain.Payment, error) {
	var payment domain.Payment
	var status, captured string
	var refunded sql.NullString
	err := db.QueryRowContext(ctx, `SELECT id, reservation_id, provider_ref, amount_cents, status, captured_at, refunded_at FROM payments WHERE reservation_id = ?`, reservationID).
		Scan(&payment.ID, &payment.ReservationID, &payment.ProviderRef, &payment.AmountCents, &status, &captured, &refunded)
	if err != nil {
		return domain.Payment{}, classify(err, "payment")
	}
	payment.Status = domain.PaymentStatus(status)
	payment.CapturedAt, err = decodeTime(captured)
	if err == nil && refunded.Valid {
		value, parseErr := decodeTime(refunded.String)
		payment.RefundedAt, err = &value, parseErr
	}
	return payment, err
}

func (d *DB) PaymentByReservation(ctx context.Context, id string) (domain.Payment, error) {
	return paymentByReservation(ctx, d.db, id)
}
func (t *transaction) PaymentByReservation(ctx context.Context, id string) (domain.Payment, error) {
	return paymentByReservation(ctx, t.tx, id)
}

func passByReservation(ctx context.Context, db runner, reservationID string) (domain.Pass, error) {
	pass, err := scanPass(db.QueryRowContext(ctx, `SELECT `+passColumns+` FROM passes WHERE reservation_id = ?`, reservationID))
	return pass, classify(err, "pass")
}

func (d *DB) PassByReservation(ctx context.Context, id string) (domain.Pass, error) {
	return passByReservation(ctx, d.db, id)
}
func (t *transaction) PassByReservation(ctx context.Context, id string) (domain.Pass, error) {
	return passByReservation(ctx, t.tx, id)
}

func activePassForVisitor(ctx context.Context, db runner, visitorID string, at time.Time) (domain.Pass, error) {
	pass, err := scanPass(db.QueryRowContext(ctx, `SELECT `+passColumns+` FROM passes WHERE visitor_id = ? AND status = 'active' AND valid_from <= ? AND valid_until > ? ORDER BY valid_until DESC LIMIT 1`, visitorID, encodeTime(at), encodeTime(at)))
	return pass, classify(err, "active pass")
}

func (d *DB) ActivePassForVisitor(ctx context.Context, visitorID string, at time.Time) (domain.Pass, error) {
	return activePassForVisitor(ctx, d.db, visitorID, at)
}
func (t *transaction) ActivePassForVisitor(ctx context.Context, visitorID string, at time.Time) (domain.Pass, error) {
	return activePassForVisitor(ctx, t.tx, visitorID, at)
}

func venueByID(ctx context.Context, db runner, id string) (domain.Venue, error) {
	var venue domain.Venue
	var kind, repeat, created string
	var active int
	err := db.QueryRowContext(ctx, `SELECT id, zone_id, name, kind, repeat_policy, active, created_at FROM venues WHERE id = ?`, id).
		Scan(&venue.ID, &venue.ZoneID, &venue.Name, &kind, &repeat, &active, &created)
	if err != nil {
		return domain.Venue{}, classify(err, "venue")
	}
	venue.Kind, venue.RepeatPolicy, venue.Active = domain.VenueKind(kind), domain.RepeatPolicy(repeat), active == 1
	venue.CreatedAt, err = decodeTime(created)
	return venue, err
}

func (d *DB) VenueByID(ctx context.Context, id string) (domain.Venue, error) {
	return venueByID(ctx, d.db, id)
}
func (t *transaction) VenueByID(ctx context.Context, id string) (domain.Venue, error) {
	return venueByID(ctx, t.tx, id)
}

func museumSlotByID(ctx context.Context, db runner, id string) (domain.MuseumSlot, error) {
	var slot domain.MuseumSlot
	var starts, ends string
	err := db.QueryRowContext(ctx, `SELECT id, venue_id, starts_at, ends_at, capacity, reserved, version FROM museum_slots WHERE id = ?`, id).
		Scan(&slot.ID, &slot.VenueID, &starts, &ends, &slot.Capacity, &slot.Reserved, &slot.Version)
	if err != nil {
		return domain.MuseumSlot{}, classify(err, "museum slot")
	}
	slot.StartsAt, err = decodeTime(starts)
	if err == nil {
		slot.EndsAt, err = decodeTime(ends)
	}
	return slot, err
}

func (d *DB) MuseumSlotByID(ctx context.Context, id string) (domain.MuseumSlot, error) {
	return museumSlotByID(ctx, d.db, id)
}
func (t *transaction) MuseumSlotByID(ctx context.Context, id string) (domain.MuseumSlot, error) {
	return museumSlotByID(ctx, t.tx, id)
}

func museumBookingByID(ctx context.Context, db runner, id string) (domain.MuseumBooking, error) {
	var booking domain.MuseumBooking
	var status, created, updated string
	err := db.QueryRowContext(ctx, `SELECT id, slot_id, visitor_id, status, version, created_at, updated_at FROM museum_bookings WHERE id = ?`, id).
		Scan(&booking.ID, &booking.SlotID, &booking.VisitorID, &status, &booking.Version, &created, &updated)
	if err != nil {
		return domain.MuseumBooking{}, classify(err, "museum booking")
	}
	booking.Status = domain.BookingStatus(status)
	booking.CreatedAt, err = decodeTime(created)
	if err == nil {
		booking.UpdatedAt, err = decodeTime(updated)
	}
	return booking, err
}

func (d *DB) MuseumBookingByID(ctx context.Context, id string) (domain.MuseumBooking, error) {
	return museumBookingByID(ctx, d.db, id)
}
func (t *transaction) MuseumBookingByID(ctx context.Context, id string) (domain.MuseumBooking, error) {
	return museumBookingByID(ctx, t.tx, id)
}

func activeClosure(ctx context.Context, db runner, zoneID, venueID string, at time.Time) (domain.Closure, error) {
	var closure domain.Closure
	var venue, zone, starts, ends, revoked sql.NullString
	var created string
	err := db.QueryRowContext(ctx, `SELECT id, venue_id, zone_id, starts_at, ends_at, reason, created_by, revoked_at, created_at FROM closures WHERE revoked_at IS NULL AND starts_at <= ? AND ends_at > ? AND (venue_id = ? OR zone_id = ?) ORDER BY starts_at DESC LIMIT 1`, encodeTime(at), encodeTime(at), venueID, zoneID).
		Scan(&closure.ID, &venue, &zone, &starts, &ends, &closure.Reason, &closure.CreatedBy, &revoked, &created)
	if err != nil {
		return domain.Closure{}, classify(err, "active closure")
	}
	closure.VenueID, closure.ZoneID = venue.String, zone.String
	closure.StartsAt, err = decodeTime(starts.String)
	if err == nil {
		closure.EndsAt, err = decodeTime(ends.String)
	}
	if err == nil {
		closure.CreatedAt, err = decodeTime(created)
	}
	return closure, err
}

func (d *DB) ActiveClosure(ctx context.Context, zoneID, venueID string, at time.Time) (domain.Closure, error) {
	return activeClosure(ctx, d.db, zoneID, venueID, at)
}
func (t *transaction) ActiveClosure(ctx context.Context, zoneID, venueID string, at time.Time) (domain.Closure, error) {
	return activeClosure(ctx, t.tx, zoneID, venueID, at)
}

func availableRelease(ctx context.Context, db runner, visitorID, venueID string, at time.Time) (domain.ExceptionalRelease, error) {
	var release domain.ExceptionalRelease
	var expires, created string
	var revoked sql.NullString
	err := db.QueryRowContext(ctx, `SELECT id, visitor_id, venue_id, reason, expires_at, max_uses, used_count, version, created_by, revoked_at, created_at FROM exceptional_releases WHERE visitor_id = ? AND venue_id = ? AND revoked_at IS NULL AND expires_at > ? AND used_count < max_uses ORDER BY expires_at LIMIT 1`, visitorID, venueID, encodeTime(at)).
		Scan(&release.ID, &release.VisitorID, &release.VenueID, &release.Reason, &expires, &release.MaxUses, &release.UsedCount, &release.Version, &release.CreatedBy, &revoked, &created)
	if err != nil {
		return domain.ExceptionalRelease{}, classify(err, "exceptional release")
	}
	release.ExpiresAt, err = decodeTime(expires)
	if err == nil {
		release.CreatedAt, err = decodeTime(created)
	}
	return release, err
}

func (d *DB) AvailableRelease(ctx context.Context, visitorID, venueID string, at time.Time) (domain.ExceptionalRelease, error) {
	return availableRelease(ctx, d.db, visitorID, venueID, at)
}
func (t *transaction) AvailableRelease(ctx context.Context, visitorID, venueID string, at time.Time) (domain.ExceptionalRelease, error) {
	return availableRelease(ctx, t.tx, visitorID, venueID, at)
}

func gateCheckByDeviceEvent(ctx context.Context, db runner, deviceID, eventID string) (domain.GateCheck, error) {
	var check domain.GateCheck
	var passID, inspector sql.NullString
	var decision, occurred, received string
	err := db.QueryRowContext(ctx, `SELECT id, pass_id, visitor_id, venue_id, inspector_id, device_id, device_event_id, decision, reason_code, occurred_at, received_at, request_id FROM gate_checks WHERE device_id = ? AND device_event_id = ? AND device_event_id <> ''`, deviceID, eventID).
		Scan(&check.ID, &passID, &check.VisitorID, &check.VenueID, &inspector, &check.DeviceID, &check.DeviceEventID, &decision, &check.ReasonCode, &occurred, &received, &check.RequestID)
	if err != nil {
		return domain.GateCheck{}, classify(err, "gate check")
	}
	check.PassID, check.InspectorID, check.Decision = passID.String, inspector.String, domain.GateDecision(decision)
	check.OccurredAt, err = decodeTime(occurred)
	if err == nil {
		check.ReceivedAt, err = decodeTime(received)
	}
	return check, err
}

func (d *DB) GateCheckByDeviceEvent(ctx context.Context, deviceID, eventID string) (domain.GateCheck, error) {
	return gateCheckByDeviceEvent(ctx, d.db, deviceID, eventID)
}
func (t *transaction) GateCheckByDeviceEvent(ctx context.Context, deviceID, eventID string) (domain.GateCheck, error) {
	return gateCheckByDeviceEvent(ctx, t.tx, deviceID, eventID)
}

func allowedGateCheckCount(ctx context.Context, db runner, passID, venueID string, from, until time.Time) (int, error) {
	var count int
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM gate_checks WHERE pass_id = ? AND venue_id = ? AND decision = 'allowed' AND occurred_at >= ? AND occurred_at < ?`, passID, venueID, encodeTime(from), encodeTime(until)).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count allowed gate checks: %w", err)
	}
	return count, nil
}

func (d *DB) AllowedGateCheckCount(ctx context.Context, passID, venueID string, from, until time.Time) (int, error) {
	return allowedGateCheckCount(ctx, d.db, passID, venueID, from, until)
}
func (t *transaction) AllowedGateCheckCount(ctx context.Context, passID, venueID string, from, until time.Time) (int, error) {
	return allowedGateCheckCount(ctx, t.tx, passID, venueID, from, until)
}

func idempotency(ctx context.Context, db runner, scope, key string) (repository.IdempotencyRecord, error) {
	var record repository.IdempotencyRecord
	var code sql.NullInt64
	var lease sql.NullString
	var created, updated string
	err := db.QueryRowContext(ctx, `SELECT scope, key, request_hash, response_code, response_body, state, lease_until, created_at, updated_at FROM idempotency_records WHERE scope = ? AND key = ?`, scope, key).
		Scan(&record.Scope, &record.Key, &record.RequestHash, &code, &record.ResponseBody, &record.State, &lease, &created, &updated)
	if err != nil {
		return repository.IdempotencyRecord{}, classify(err, "idempotency record")
	}
	record.ResponseCode = int(code.Int64)
	record.CreatedAt, err = decodeTime(created)
	if err == nil {
		record.UpdatedAt, err = decodeTime(updated)
	}
	if err == nil && lease.Valid {
		value, parseErr := decodeTime(lease.String)
		record.LeaseUntil, err = &value, parseErr
	}
	return record, err
}

func (d *DB) Idempotency(ctx context.Context, scope, key string) (repository.IdempotencyRecord, error) {
	return idempotency(ctx, d.db, scope, key)
}
func (t *transaction) Idempotency(ctx context.Context, scope, key string) (repository.IdempotencyRecord, error) {
	return idempotency(ctx, t.tx, scope, key)
}

func auditEvents(ctx context.Context, db runner, page domain.Page) ([]domain.AuditEvent, error) {
	page = page.Normalize()
	rows, err := db.QueryContext(ctx, `SELECT seq, id, COALESCE(actor_id,''), action, object_type, object_id, result, request_id, details_json, previous_hash, event_hash, created_at FROM audit_events ORDER BY seq LIMIT ? OFFSET ?`, page.Limit, page.Offset)
	if err != nil {
		return nil, fmt.Errorf("query audit events: %w", err)
	}
	defer rows.Close()
	events := make([]domain.AuditEvent, 0, page.Limit)
	for rows.Next() {
		var event domain.AuditEvent
		var created string
		if err := rows.Scan(&event.Sequence, &event.ID, &event.ActorID, &event.Action, &event.ObjectType, &event.ObjectID, &event.Result, &event.RequestID, &event.DetailsJSON, &event.PreviousHash, &event.EventHash, &created); err != nil {
			return nil, fmt.Errorf("scan audit event: %w", err)
		}
		if event.CreatedAt, err = decodeTime(created); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func (d *DB) AuditEvents(ctx context.Context, page domain.Page) ([]domain.AuditEvent, error) {
	return auditEvents(ctx, d.db, page)
}
func (t *transaction) AuditEvents(ctx context.Context, page domain.Page) ([]domain.AuditEvent, error) {
	return auditEvents(ctx, t.tx, page)
}

func latestAuditEvent(ctx context.Context, db runner) (domain.AuditEvent, error) {
	var event domain.AuditEvent
	var created string
	err := db.QueryRowContext(ctx, `SELECT seq, id, COALESCE(actor_id,''), action, object_type, object_id, result, request_id, details_json, previous_hash, event_hash, created_at FROM audit_events ORDER BY seq DESC LIMIT 1`).
		Scan(&event.Sequence, &event.ID, &event.ActorID, &event.Action, &event.ObjectType, &event.ObjectID, &event.Result, &event.RequestID, &event.DetailsJSON, &event.PreviousHash, &event.EventHash, &created)
	if err != nil {
		return domain.AuditEvent{}, classify(err, "latest audit event")
	}
	event.CreatedAt, err = decodeTime(created)
	return event, err
}

func (d *DB) LatestAuditEvent(ctx context.Context) (domain.AuditEvent, error) {
	return latestAuditEvent(ctx, d.db)
}
func (t *transaction) LatestAuditEvent(ctx context.Context) (domain.AuditEvent, error) {
	return latestAuditEvent(ctx, t.tx)
}
