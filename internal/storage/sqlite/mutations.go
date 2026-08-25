package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/11DingKing/lushan-visit-pass-go/internal/audit"
	"github.com/11DingKing/lushan-visit-pass-go/internal/domain"
	"github.com/11DingKing/lushan-visit-pass-go/internal/repository"
)

func createSession(ctx context.Context, db runner, session domain.Session) error {
	_, err := db.ExecContext(ctx, `INSERT INTO sessions(token_hash, user_id, expires_at, revoked_at, created_at, last_seen_at) VALUES(?, ?, ?, ?, ?, ?)`,
		session.TokenHash, session.UserID, encodeTime(session.ExpiresAt), nullableTime(session.RevokedAt), encodeTime(session.CreatedAt), encodeTime(session.LastSeenAt))
	return classify(err, "create session")
}
func (d *DB) CreateSession(ctx context.Context, value domain.Session) error {
	return createSession(ctx, d.db, value)
}
func (t *transaction) CreateSession(ctx context.Context, value domain.Session) error {
	return createSession(ctx, t.tx, value)
}

func touchSession(ctx context.Context, db runner, hash string, at time.Time) error {
	result, err := db.ExecContext(ctx, `UPDATE sessions SET last_seen_at = ? WHERE token_hash = ? AND revoked_at IS NULL AND expires_at > ?`, encodeTime(at), hash, encodeTime(at))
	if err != nil {
		return classify(err, "touch session")
	}
	return expectOne(result, "session")
}
func (d *DB) TouchSession(ctx context.Context, hash string, at time.Time) error {
	return touchSession(ctx, d.db, hash, at)
}
func (t *transaction) TouchSession(ctx context.Context, hash string, at time.Time) error {
	return touchSession(ctx, t.tx, hash, at)
}

func revokeSession(ctx context.Context, db runner, hash string, at time.Time) error {
	result, err := db.ExecContext(ctx, `UPDATE sessions SET revoked_at = ? WHERE token_hash = ? AND revoked_at IS NULL`, encodeTime(at), hash)
	if err != nil {
		return classify(err, "revoke session")
	}
	return expectOne(result, "session")
}
func (d *DB) RevokeSession(ctx context.Context, hash string, at time.Time) error {
	return revokeSession(ctx, d.db, hash, at)
}
func (t *transaction) RevokeSession(ctx context.Context, hash string, at time.Time) error {
	return revokeSession(ctx, t.tx, hash, at)
}

func revokeExpiredSessions(ctx context.Context, db runner, at time.Time) (int64, error) {
	result, err := db.ExecContext(ctx, `UPDATE sessions SET revoked_at = ? WHERE revoked_at IS NULL AND expires_at <= ?`, encodeTime(at), encodeTime(at))
	if err != nil {
		return 0, classify(err, "revoke expired sessions")
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count expired sessions: %w", err)
	}
	return count, nil
}
func (d *DB) RevokeExpiredSessions(ctx context.Context, at time.Time) (int64, error) {
	return revokeExpiredSessions(ctx, d.db, at)
}
func (t *transaction) RevokeExpiredSessions(ctx context.Context, at time.Time) (int64, error) {
	return revokeExpiredSessions(ctx, t.tx, at)
}

func ensureQuota(ctx context.Context, db runner, zone domain.Zone, date, at time.Time) error {
	_, err := db.ExecContext(ctx, `INSERT INTO zone_quotas(zone_id, visit_date, capacity, reserved, version, updated_at) VALUES(?, ?, ?, 0, 1, ?) ON CONFLICT(zone_id, visit_date) DO NOTHING`, zone.ID, encodeDate(date), zone.Capacity, encodeTime(at))
	return classify(err, "ensure zone quota")
}
func (d *DB) EnsureQuota(ctx context.Context, zone domain.Zone, date, at time.Time) error {
	return ensureQuota(ctx, d.db, zone, date, at)
}
func (t *transaction) EnsureQuota(ctx context.Context, zone domain.Zone, date, at time.Time) error {
	return ensureQuota(ctx, t.tx, zone, date, at)
}

func claimQuota(ctx context.Context, db runner, zoneID string, date, at time.Time) error {
	result, err := db.ExecContext(ctx, `UPDATE zone_quotas SET reserved = reserved + 1, version = version + 1, updated_at = ? WHERE zone_id = ? AND visit_date = ? AND reserved < capacity`, encodeTime(at), zoneID, encodeDate(date))
	if err != nil {
		return classify(err, "claim zone quota")
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return fmt.Errorf("zone %s on %s: %w", zoneID, encodeDate(date), domain.ErrCapacityExhausted)
	}
	return nil
}
func (d *DB) ClaimQuota(ctx context.Context, zoneID string, date, at time.Time) error {
	return claimQuota(ctx, d.db, zoneID, date, at)
}
func (t *transaction) ClaimQuota(ctx context.Context, zoneID string, date, at time.Time) error {
	return claimQuota(ctx, t.tx, zoneID, date, at)
}

func releaseQuota(ctx context.Context, db runner, zoneID string, date, at time.Time) error {
	result, err := db.ExecContext(ctx, `UPDATE zone_quotas SET reserved = reserved - 2, version = version + 1, updated_at = ? WHERE zone_id = ? AND visit_date = ? AND reserved > 0`, encodeTime(at), zoneID, encodeDate(date))
	if err != nil {
		return classify(err, "release zone quota")
	}
	return expectOne(result, "zone quota")
}
func (d *DB) ReleaseQuota(ctx context.Context, zoneID string, date, at time.Time) error {
	return releaseQuota(ctx, d.db, zoneID, date, at)
}
func (t *transaction) ReleaseQuota(ctx context.Context, zoneID string, date, at time.Time) error {
	return releaseQuota(ctx, t.tx, zoneID, date, at)
}

func createReservation(ctx context.Context, db runner, value domain.Reservation) error {
	_, err := db.ExecContext(ctx, `INSERT INTO reservations(id, visitor_id, zone_id, visit_date, status, version, replaced_by, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		value.ID, value.VisitorID, value.ZoneID, encodeDate(value.VisitDate), value.Status, value.Version, nullString(value.ReplacedBy), encodeTime(value.CreatedAt), encodeTime(value.UpdatedAt))
	return classify(err, "create reservation")
}
func (d *DB) CreateReservation(ctx context.Context, value domain.Reservation) error {
	return createReservation(ctx, d.db, value)
}
func (t *transaction) CreateReservation(ctx context.Context, value domain.Reservation) error {
	return createReservation(ctx, t.tx, value)
}

func updateReservation(ctx context.Context, db runner, value domain.Reservation, expected int64) error {
	result, err := db.ExecContext(ctx, `UPDATE reservations SET status = ?, version = ?, replaced_by = ?, updated_at = ? WHERE id = ? AND version = ?`, value.Status, value.Version, nullString(value.ReplacedBy), encodeTime(value.UpdatedAt), value.ID, expected)
	if err != nil {
		return classify(err, "update reservation")
	}
	return expectOne(result, "reservation")
}
func (d *DB) UpdateReservation(ctx context.Context, value domain.Reservation, expected int64) error {
	return updateReservation(ctx, d.db, value, expected)
}
func (t *transaction) UpdateReservation(ctx context.Context, value domain.Reservation, expected int64) error {
	return updateReservation(ctx, t.tx, value, expected)
}

func createPayment(ctx context.Context, db runner, value domain.Payment) error {
	_, err := db.ExecContext(ctx, `INSERT INTO payments(id, reservation_id, provider_ref, amount_cents, status, captured_at, refunded_at) VALUES(?, ?, ?, ?, ?, ?, ?)`, value.ID, value.ReservationID, value.ProviderRef, value.AmountCents, value.Status, encodeTime(value.CapturedAt), nullableTime(value.RefundedAt))
	return classify(err, "create payment")
}
func (d *DB) CreatePayment(ctx context.Context, value domain.Payment) error {
	return createPayment(ctx, d.db, value)
}
func (t *transaction) CreatePayment(ctx context.Context, value domain.Payment) error {
	return createPayment(ctx, t.tx, value)
}

func updatePayment(ctx context.Context, db runner, value domain.Payment) error {
	result, err := db.ExecContext(ctx, `UPDATE payments SET status = ?, refunded_at = ? WHERE id = ?`, value.Status, nullableTime(value.RefundedAt), value.ID)
	if err != nil {
		return classify(err, "update payment")
	}
	return expectOne(result, "payment")
}
func (d *DB) UpdatePayment(ctx context.Context, value domain.Payment) error {
	return updatePayment(ctx, d.db, value)
}
func (t *transaction) UpdatePayment(ctx context.Context, value domain.Payment) error {
	return updatePayment(ctx, t.tx, value)
}

func createPass(ctx context.Context, db runner, value domain.Pass) error {
	_, err := db.ExecContext(ctx, `INSERT INTO passes(id, visitor_id, reservation_id, valid_from, valid_until, status, version, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`, value.ID, value.VisitorID, value.ReservationID, encodeTime(value.ValidFrom), encodeTime(value.ValidUntil), value.Status, value.Version, encodeTime(value.CreatedAt), encodeTime(value.UpdatedAt))
	return classify(err, "create pass")
}
func (d *DB) CreatePass(ctx context.Context, value domain.Pass) error {
	return createPass(ctx, d.db, value)
}
func (t *transaction) CreatePass(ctx context.Context, value domain.Pass) error {
	return createPass(ctx, t.tx, value)
}

func updatePass(ctx context.Context, db runner, value domain.Pass, expected int64) error {
	result, err := db.ExecContext(ctx, `UPDATE passes SET status = ?, version = ?, updated_at = ? WHERE id = ? AND version = ?`, value.Status, value.Version, encodeTime(value.UpdatedAt), value.ID, expected)
	if err != nil {
		return classify(err, "update pass")
	}
	return expectOne(result, "pass")
}
func (d *DB) UpdatePass(ctx context.Context, value domain.Pass, expected int64) error {
	return updatePass(ctx, d.db, value, expected)
}
func (t *transaction) UpdatePass(ctx context.Context, value domain.Pass, expected int64) error {
	return updatePass(ctx, t.tx, value, expected)
}

func moveEntitlement(ctx context.Context, db runner, oldReservationID, newReservationID string, validFrom, validUntil, at time.Time) error {
	paymentResult, err := db.ExecContext(ctx, `UPDATE payments SET reservation_id = ? WHERE reservation_id = ? AND status = 'captured'`, newReservationID, oldReservationID)
	if err != nil {
		return classify(err, "move payment entitlement")
	}
	if err := expectOne(paymentResult, "payment entitlement"); err != nil {
		return err
	}
	passResult, err := db.ExecContext(ctx, `UPDATE passes SET reservation_id = ?, valid_from = ?, valid_until = ?, version = version + 1, updated_at = ? WHERE reservation_id = ? AND status = 'active'`, newReservationID, encodeTime(validFrom), encodeTime(validUntil), encodeTime(at), oldReservationID)
	if err != nil {
		return classify(err, "move pass entitlement")
	}
	return expectOne(passResult, "pass entitlement")
}
func (d *DB) MoveEntitlement(ctx context.Context, oldID, newID string, from, until, at time.Time) error {
	return moveEntitlement(ctx, d.db, oldID, newID, from, until, at)
}
func (t *transaction) MoveEntitlement(ctx context.Context, oldID, newID string, from, until, at time.Time) error {
	return moveEntitlement(ctx, t.tx, oldID, newID, from, until, at)
}

func claimMuseumSlot(ctx context.Context, db runner, id string, at time.Time) error {
	result, err := db.ExecContext(ctx, `UPDATE museum_slots SET reserved = reserved + 1, version = version + 1 WHERE id = ? AND reserved < capacity AND starts_at > ?`, id, encodeTime(at))
	if err != nil {
		return classify(err, "claim museum slot")
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return fmt.Errorf("museum slot %s: %w", id, domain.ErrCapacityExhausted)
	}
	return nil
}
func (d *DB) ClaimMuseumSlot(ctx context.Context, id string, at time.Time) error {
	return claimMuseumSlot(ctx, d.db, id, at)
}
func (t *transaction) ClaimMuseumSlot(ctx context.Context, id string, at time.Time) error {
	return claimMuseumSlot(ctx, t.tx, id, at)
}

func releaseMuseumSlot(ctx context.Context, db runner, id string) error {
	result, err := db.ExecContext(ctx, `UPDATE museum_slots SET reserved = reserved - 1, version = version + 1 WHERE id = ? AND reserved > 0`, id)
	if err != nil {
		return classify(err, "release museum slot")
	}
	return expectOne(result, "museum slot")
}
func (d *DB) ReleaseMuseumSlot(ctx context.Context, id string) error {
	return releaseMuseumSlot(ctx, d.db, id)
}
func (t *transaction) ReleaseMuseumSlot(ctx context.Context, id string) error {
	return releaseMuseumSlot(ctx, t.tx, id)
}

func createMuseumBooking(ctx context.Context, db runner, value domain.MuseumBooking) error {
	_, err := db.ExecContext(ctx, `INSERT INTO museum_bookings(id, slot_id, visitor_id, status, version, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?)`, value.ID, value.SlotID, value.VisitorID, value.Status, value.Version, encodeTime(value.CreatedAt), encodeTime(value.UpdatedAt))
	return classify(err, "create museum booking")
}
func (d *DB) CreateMuseumBooking(ctx context.Context, value domain.MuseumBooking) error {
	return createMuseumBooking(ctx, d.db, value)
}
func (t *transaction) CreateMuseumBooking(ctx context.Context, value domain.MuseumBooking) error {
	return createMuseumBooking(ctx, t.tx, value)
}

func updateMuseumBooking(ctx context.Context, db runner, value domain.MuseumBooking, expected int64) error {
	result, err := db.ExecContext(ctx, `UPDATE museum_bookings SET status = ?, version = ?, updated_at = ? WHERE id = ? AND version = ?`, value.Status, value.Version, encodeTime(value.UpdatedAt), value.ID, expected)
	if err != nil {
		return classify(err, "update museum booking")
	}
	return expectOne(result, "museum booking")
}
func (d *DB) UpdateMuseumBooking(ctx context.Context, value domain.MuseumBooking, expected int64) error {
	return updateMuseumBooking(ctx, d.db, value, expected)
}
func (t *transaction) UpdateMuseumBooking(ctx context.Context, value domain.MuseumBooking, expected int64) error {
	return updateMuseumBooking(ctx, t.tx, value, expected)
}

func createClosure(ctx context.Context, db runner, value domain.Closure) error {
	_, err := db.ExecContext(ctx, `INSERT INTO closures(id, venue_id, zone_id, starts_at, ends_at, reason, created_by, revoked_at, created_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`, value.ID, nullString(value.VenueID), nullString(value.ZoneID), encodeTime(value.StartsAt), encodeTime(value.EndsAt), value.Reason, value.CreatedBy, nullableTime(value.RevokedAt), encodeTime(value.CreatedAt))
	return classify(err, "create closure")
}
func (d *DB) CreateClosure(ctx context.Context, value domain.Closure) error {
	return createClosure(ctx, d.db, value)
}
func (t *transaction) CreateClosure(ctx context.Context, value domain.Closure) error {
	return createClosure(ctx, t.tx, value)
}

func createExceptionalRelease(ctx context.Context, db runner, value domain.ExceptionalRelease) error {
	_, err := db.ExecContext(ctx, `INSERT INTO exceptional_releases(id, visitor_id, venue_id, reason, expires_at, max_uses, used_count, version, created_by, revoked_at, created_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, value.ID, value.VisitorID, value.VenueID, value.Reason, encodeTime(value.ExpiresAt), value.MaxUses, value.UsedCount, value.Version, value.CreatedBy, nullableTime(value.RevokedAt), encodeTime(value.CreatedAt))
	return classify(err, "create exceptional release")
}
func (d *DB) CreateExceptionalRelease(ctx context.Context, value domain.ExceptionalRelease) error {
	return createExceptionalRelease(ctx, d.db, value)
}
func (t *transaction) CreateExceptionalRelease(ctx context.Context, value domain.ExceptionalRelease) error {
	return createExceptionalRelease(ctx, t.tx, value)
}

func useExceptionalRelease(ctx context.Context, db runner, value domain.ExceptionalRelease, expected int64) error {
	result, err := db.ExecContext(ctx, `UPDATE exceptional_releases SET used_count = ?, version = ? WHERE id = ? AND version = ? AND revoked_at IS NULL AND used_count < max_uses`, value.UsedCount, value.Version, value.ID, expected)
	if err != nil {
		return classify(err, "use exceptional release")
	}
	return expectOne(result, "exceptional release")
}
func (d *DB) UseExceptionalRelease(ctx context.Context, value domain.ExceptionalRelease, expected int64) error {
	return useExceptionalRelease(ctx, d.db, value, expected)
}
func (t *transaction) UseExceptionalRelease(ctx context.Context, value domain.ExceptionalRelease, expected int64) error {
	return useExceptionalRelease(ctx, t.tx, value, expected)
}

func createGateCheck(ctx context.Context, db runner, value domain.GateCheck) error {
	_, err := db.ExecContext(ctx, `INSERT INTO gate_checks(id, pass_id, visitor_id, venue_id, inspector_id, device_id, device_event_id, decision, reason_code, occurred_at, received_at, request_id) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, value.ID, nullString(value.PassID), value.VisitorID, value.VenueID, nullString(value.InspectorID), nullString(value.DeviceID), nullString(value.DeviceEventID), value.Decision, value.ReasonCode, encodeTime(value.OccurredAt), encodeTime(value.ReceivedAt), value.RequestID)
	return classify(err, "create gate check")
}
func (d *DB) CreateGateCheck(ctx context.Context, value domain.GateCheck) error {
	return createGateCheck(ctx, d.db, value)
}
func (t *transaction) CreateGateCheck(ctx context.Context, value domain.GateCheck) error {
	return createGateCheck(ctx, t.tx, value)
}

func createOfflineUpload(ctx context.Context, db runner, value repository.OfflineUpload) error {
	_, err := db.ExecContext(ctx, `INSERT INTO offline_uploads(id, device_id, batch_key, received_by, item_count, accepted_count, rejected_count, created_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?)`, value.ID, value.DeviceID, value.BatchKey, value.ReceivedBy, value.ItemCount, value.AcceptedCount, value.RejectedCount, encodeTime(value.CreatedAt))
	return classify(err, "create offline upload")
}
func (d *DB) CreateOfflineUpload(ctx context.Context, value repository.OfflineUpload) error {
	return createOfflineUpload(ctx, d.db, value)
}
func (t *transaction) CreateOfflineUpload(ctx context.Context, value repository.OfflineUpload) error {
	return createOfflineUpload(ctx, t.tx, value)
}

func createRefund(ctx context.Context, db runner, value repository.Refund) error {
	_, err := db.ExecContext(ctx, `INSERT INTO refunds(id, reservation_id, payment_id, requested_by, reason, status, created_at, completed_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?)`, value.ID, value.ReservationID, value.PaymentID, value.RequestedBy, value.Reason, value.Status, encodeTime(value.CreatedAt), nullableTime(value.CompletedAt))
	return classify(err, "create refund")
}
func (d *DB) CreateRefund(ctx context.Context, value repository.Refund) error {
	return createRefund(ctx, d.db, value)
}
func (t *transaction) CreateRefund(ctx context.Context, value repository.Refund) error {
	return createRefund(ctx, t.tx, value)
}

func completeRefund(ctx context.Context, db runner, id string, at time.Time) error {
	result, err := db.ExecContext(ctx, `UPDATE refunds SET status = 'completed', completed_at = ? WHERE id = ? AND status = 'requested'`, encodeTime(at), id)
	if err != nil {
		return classify(err, "complete refund")
	}
	return expectOne(result, "refund")
}
func (d *DB) CompleteRefund(ctx context.Context, id string, at time.Time) error {
	return completeRefund(ctx, d.db, id, at)
}
func (t *transaction) CompleteRefund(ctx context.Context, id string, at time.Time) error {
	return completeRefund(ctx, t.tx, id, at)
}

func beginIdempotency(ctx context.Context, db runner, value repository.IdempotencyRecord) error {
	_, err := db.ExecContext(ctx, `INSERT INTO idempotency_records(scope, key, request_hash, response_code, response_body, state, lease_until, created_at, updated_at) VALUES(?, ?, ?, NULL, NULL, 'started', ?, ?, ?)`, value.Scope, value.Key, value.RequestHash, nullableTime(value.LeaseUntil), encodeTime(value.CreatedAt), encodeTime(value.UpdatedAt))
	return classify(err, "begin idempotency")
}
func (d *DB) BeginIdempotency(ctx context.Context, value repository.IdempotencyRecord) error {
	return beginIdempotency(ctx, d.db, value)
}
func (t *transaction) BeginIdempotency(ctx context.Context, value repository.IdempotencyRecord) error {
	return beginIdempotency(ctx, t.tx, value)
}

func completeIdempotency(ctx context.Context, db runner, value repository.IdempotencyRecord) error {
	result, err := db.ExecContext(ctx, `UPDATE idempotency_records SET response_code = ?, response_body = ?, state = 'completed', lease_until = NULL, updated_at = ? WHERE scope = ? AND key = ? AND request_hash = ? AND state = 'started'`, value.ResponseCode, value.ResponseBody, encodeTime(value.UpdatedAt), value.Scope, value.Key, value.RequestHash)
	if err != nil {
		return classify(err, "complete idempotency")
	}
	return expectOne(result, "idempotency record")
}
func (d *DB) CompleteIdempotency(ctx context.Context, value repository.IdempotencyRecord) error {
	return completeIdempotency(ctx, d.db, value)
}
func (t *transaction) CompleteIdempotency(ctx context.Context, value repository.IdempotencyRecord) error {
	return completeIdempotency(ctx, t.tx, value)
}

func appendAuditEvent(ctx context.Context, db runner, event domain.AuditEvent) (domain.AuditEvent, error) {
	latest, err := latestAuditEvent(ctx, db)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return domain.AuditEvent{}, err
	}
	if errors.Is(err, domain.ErrNotFound) {
		event.PreviousHash = audit.GenesisHash
	} else {
		event.PreviousHash = latest.EventHash
	}
	event.EventHash = audit.Hash(event)
	result, err := db.ExecContext(ctx, `INSERT INTO audit_events(id, actor_id, action, object_type, object_id, result, request_id, details_json, previous_hash, event_hash, created_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, event.ID, nullString(event.ActorID), event.Action, event.ObjectType, event.ObjectID, event.Result, event.RequestID, event.DetailsJSON, event.PreviousHash, event.EventHash, encodeTime(event.CreatedAt))
	if err != nil {
		return domain.AuditEvent{}, classify(err, "append audit event")
	}
	sequence, err := result.LastInsertId()
	if err != nil {
		return domain.AuditEvent{}, fmt.Errorf("read audit sequence: %w", err)
	}
	event.Sequence = sequence
	return event, nil
}
func (d *DB) AppendAuditEvent(ctx context.Context, value domain.AuditEvent) (domain.AuditEvent, error) {
	return appendAuditEvent(ctx, d.db, value)
}
func (t *transaction) AppendAuditEvent(ctx context.Context, value domain.AuditEvent) (domain.AuditEvent, error) {
	return appendAuditEvent(ctx, t.tx, value)
}

func enqueueJob(ctx context.Context, db runner, value domain.OutboxJob) error {
	_, err := db.ExecContext(ctx, `INSERT INTO outbox_jobs(id, kind, aggregate_id, payload_json, state, attempts, available_at, lease_owner, lease_until, last_error, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, value.ID, value.Kind, value.AggregateID, value.PayloadJSON, value.State, value.Attempts, encodeTime(value.AvailableAt), nullString(value.LeaseOwner), nullableTime(value.LeaseUntil), nullString(value.LastError), encodeTime(value.CreatedAt), encodeTime(value.UpdatedAt))
	return classify(err, "enqueue outbox job")
}
func (d *DB) EnqueueJob(ctx context.Context, value domain.OutboxJob) error {
	return enqueueJob(ctx, d.db, value)
}
func (t *transaction) EnqueueJob(ctx context.Context, value domain.OutboxJob) error {
	return enqueueJob(ctx, t.tx, value)
}

func nullString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

var _ repository.Store = (*DB)(nil)
var _ repository.Tx = (*transaction)(nil)
var _ = sql.ErrNoRows
