package service

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/11DingKing/lushan-visit-pass-go/internal/audit"
	"github.com/11DingKing/lushan-visit-pass-go/internal/clock"
	"github.com/11DingKing/lushan-visit-pass-go/internal/domain"
	"github.com/11DingKing/lushan-visit-pass-go/internal/idgen"
	"github.com/11DingKing/lushan-visit-pass-go/internal/requestctx"
	"github.com/11DingKing/lushan-visit-pass-go/internal/storage/sqlite"
)

type serviceFixture struct {
	service    *Service
	store      *sqlite.DB
	clock      *clock.Fake
	location   *time.Location
	visitor    context.Context
	inspector  context.Context
	venueAdmin context.Context
	dispatcher context.Context
}

func newServiceFixture(t *testing.T) serviceFixture {
	t.Helper()
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 25, 10, 0, 0, 0, location)
	current := clock.NewFake(now)
	store, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "service.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.SeedDevelopment(context.Background(), now, location); err != nil {
		t.Fatal(err)
	}
	svc, err := New(store, current, idgen.NewSequence(100), location, 2*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	ctx := func(id string, role domain.Role) context.Context {
		value := requestctx.WithRequestID(context.Background(), "request-"+id)
		return requestctx.WithActor(value, domain.User{ID: id, Role: role, Active: true})
	}
	return serviceFixture{
		service: svc, store: store, clock: current, location: location,
		visitor:    ctx("usr_visitor", domain.RoleVisitor),
		inspector:  ctx("usr_inspector", domain.RoleInspector),
		venueAdmin: ctx("usr_venue", domain.RoleVenueAdmin),
		dispatcher: ctx("usr_dispatcher", domain.RoleDispatcher),
	}
}

func (f serviceFixture) reserveAndActivate(t *testing.T, zone string, date time.Time) Activation {
	t.Helper()
	reservation, err := f.service.Reserve(f.visitor, ReserveInput{ZoneID: zone, VisitDate: date, IdempotencyKey: "reserve-key-0001"})
	if err != nil {
		t.Fatal(err)
	}
	activation, err := f.service.Activate(f.visitor, ActivateInput{ReservationID: reservation.ID, ProviderRef: "provider-ref-0001", AmountCents: 16000, IdempotencyKey: "activate-key-001"})
	if err != nil {
		t.Fatal(err)
	}
	return activation
}

func TestReservationActivationIdempotencyAndAudit(t *testing.T) {
	fixture := newServiceFixture(t)
	visit := fixture.clock.Now().AddDate(0, 0, 1)
	input := ReserveInput{ZoneID: "zone_guling", VisitDate: visit, IdempotencyKey: "reserve-stable-01"}
	first, err := fixture.service.Reserve(fixture.visitor, input)
	if err != nil {
		t.Fatal(err)
	}
	second, err := fixture.service.Reserve(fixture.visitor, input)
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != first.ID {
		t.Fatalf("idempotent replay returned %s, want %s", second.ID, first.ID)
	}
	changed := input
	changed.ZoneID = "zone_wulaofeng"
	if _, err := fixture.service.Reserve(fixture.visitor, changed); !errors.Is(err, domain.ErrIdempotencyReuse) {
		t.Fatalf("reuse error = %v", err)
	}
	activationInput := ActivateInput{ReservationID: first.ID, ProviderRef: "wechat-payment-1", AmountCents: 16000, IdempotencyKey: "activation-stable-1"}
	activation, err := fixture.service.Activate(fixture.visitor, activationInput)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := fixture.service.Activate(fixture.visitor, activationInput)
	if err != nil {
		t.Fatal(err)
	}
	if replay.Pass.ID != activation.Pass.ID || replay.Payment.ID != activation.Payment.ID {
		t.Fatalf("activation replay changed entities: %+v %+v", activation, replay)
	}
	if activation.Reservation.Status != domain.ReservationActive {
		t.Fatalf("status = %s", activation.Reservation.Status)
	}
	wantUntil := time.Date(2026, 9, 2, 0, 0, 0, 0, fixture.location)
	if !activation.Pass.ValidUntil.Equal(wantUntil) {
		t.Fatalf("valid_until = %v, want %v", activation.Pass.ValidUntil, wantUntil)
	}
	events, err := fixture.store.AuditEvents(context.Background(), domain.Page{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("audit event count = %d, want 2", len(events))
	}
	if err := audit.Verify(events); err != nil {
		t.Fatalf("audit chain: %v", err)
	}
}

func TestActiveReservationRescheduleMovesEntitlement(t *testing.T) {
	fixture := newServiceFixture(t)
	activation := fixture.reserveAndActivate(t, "zone_guling", fixture.clock.Now().AddDate(0, 0, 1))
	newDate := fixture.clock.Now().AddDate(0, 0, 3)
	replacement, err := fixture.service.Reschedule(fixture.visitor, activation.Reservation.ID, newDate)
	if err != nil {
		t.Fatal(err)
	}
	if replacement.Status != domain.ReservationActive {
		t.Fatalf("replacement status = %s", replacement.Status)
	}
	original, err := fixture.store.ReservationByID(context.Background(), activation.Reservation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if original.Status != domain.ReservationRescheduled || original.ReplacedBy != replacement.ID {
		t.Fatalf("original = %+v", original)
	}
	payment, err := fixture.store.PaymentByReservation(context.Background(), replacement.ID)
	if err != nil {
		t.Fatalf("payment not moved: %v", err)
	}
	pass, err := fixture.store.PassByReservation(context.Background(), replacement.ID)
	if err != nil {
		t.Fatalf("pass not moved: %v", err)
	}
	if payment.ID != activation.Payment.ID || pass.ID != activation.Pass.ID {
		t.Fatal("reschedule recreated purchased entitlement")
	}
	wantFrom := time.Date(2026, 8, 28, 0, 0, 0, 0, fixture.location)
	if !pass.ValidFrom.Equal(wantFrom) {
		t.Fatalf("pass valid_from = %v, want %v", pass.ValidFrom, wantFrom)
	}
}

func TestRefundRevokesPassAndReleasesReservation(t *testing.T) {
	fixture := newServiceFixture(t)
	activation := fixture.reserveAndActivate(t, "zone_guling", fixture.clock.Now().AddDate(0, 0, 2))
	result, err := fixture.service.Refund(fixture.visitor, activation.Reservation.ID, "travel cancelled")
	if err != nil {
		t.Fatal(err)
	}
	if result.Reservation.Status != domain.ReservationRefunded {
		t.Fatalf("reservation status = %s", result.Reservation.Status)
	}
	if result.Pass.Status != domain.PassRevoked {
		t.Fatalf("pass status = %s", result.Pass.Status)
	}
	if result.Payment.Status != domain.PaymentRefunded || result.Payment.RefundedAt == nil {
		t.Fatalf("payment = %+v", result.Payment)
	}
	if result.RefundID == "" {
		t.Fatal("refund ID empty")
	}
	if _, err := fixture.service.Refund(fixture.visitor, activation.Reservation.ID, "again"); !errors.Is(err, domain.ErrInvalidTransition) {
		t.Fatalf("second refund error = %v", err)
	}
}

func TestRefundRejectedAfterPassStartsWithoutMutation(t *testing.T) {
	fixture := newServiceFixture(t)
	activation := fixture.reserveAndActivate(t, "zone_guling", fixture.clock.Now().AddDate(0, 0, 1))
	fixture.clock.Set(activation.Pass.ValidFrom.Add(time.Hour))
	if _, err := fixture.service.Refund(fixture.visitor, activation.Reservation.ID, "too late"); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("error = %v", err)
	}
	reservation, err := fixture.store.ReservationByID(context.Background(), activation.Reservation.ID)
	if err != nil {
		t.Fatal(err)
	}
	pass, err := fixture.store.PassByReservation(context.Background(), activation.Reservation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reservation.Status != domain.ReservationActive || pass.Status != domain.PassActive {
		t.Fatalf("failed refund mutated state: reservation=%s pass=%s", reservation.Status, pass.Status)
	}
}

func TestBusinessRoleChecksAreEnforcedInService(t *testing.T) {
	fixture := newServiceFixture(t)
	visit := fixture.clock.Now().AddDate(0, 0, 1)
	if _, err := fixture.service.Reserve(fixture.inspector, ReserveInput{ZoneID: "zone_guling", VisitDate: visit, IdempotencyKey: "wrong-role-key"}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("inspector reserve error = %v", err)
	}
	closure := domain.Closure{VenueID: "venue_flower_path", StartsAt: fixture.clock.Now(), EndsAt: fixture.clock.Now().Add(time.Hour), Reason: "wind"}
	if _, err := fixture.service.CreateClosure(fixture.visitor, closure); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("visitor closure error = %v", err)
	}
	if _, err := fixture.service.AuditEvents(fixture.inspector, domain.Page{}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("inspector audit error = %v", err)
	}
	if _, err := fixture.service.AuditEvents(fixture.venueAdmin, domain.Page{}); err != nil {
		t.Fatalf("venue admin audit: %v", err)
	}
}

func TestServiceRejectsCancelledContext(t *testing.T) {
	fixture := newServiceFixture(t)
	ctx, cancel := context.WithCancel(fixture.visitor)
	cancel()
	_, err := fixture.service.Reserve(ctx, ReserveInput{ZoneID: "zone_guling", VisitDate: fixture.clock.Now().AddDate(0, 0, 1), IdempotencyKey: "cancelled-key-1"})
	if err == nil {
		t.Fatal("cancelled reservation succeeded")
	}
}
