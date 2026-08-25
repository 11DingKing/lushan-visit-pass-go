package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/11DingKing/lushan-visit-pass-go/internal/audit"
	"github.com/11DingKing/lushan-visit-pass-go/internal/domain"
)

func TestGateRepeatPolicyAndMultipleEntry(t *testing.T) {
	fixture := newServiceFixture(t)
	activation := fixture.reserveAndActivate(t, "zone_guling", fixture.clock.Now().AddDate(0, 0, 1))
	visitTime := activation.Pass.ValidFrom.Add(10 * time.Hour)
	fixture.clock.Set(visitTime.Add(-time.Hour))
	first, err := fixture.service.CheckGate(fixture.inspector, GateCheckInput{VisitorID: "usr_visitor", VenueID: "venue_wulaofeng_gate", OccurredAt: visitTime})
	if err != nil {
		t.Fatal(err)
	}
	if first.Decision != domain.GateAllowed {
		t.Fatalf("first decision = %+v", first)
	}
	second, err := fixture.service.CheckGate(fixture.inspector, GateCheckInput{VisitorID: "usr_visitor", VenueID: "venue_wulaofeng_gate", OccurredAt: visitTime.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if second.Decision != domain.GateDenied || second.ReasonCode != "repeat_not_allowed" {
		t.Fatalf("second decision = %+v", second)
	}
	for index := 0; index < 2; index++ {
		check, err := fixture.service.CheckGate(fixture.inspector, GateCheckInput{VisitorID: "usr_visitor", VenueID: "venue_flower_path", OccurredAt: visitTime.Add(time.Duration(index) * time.Hour)})
		if err != nil {
			t.Fatal(err)
		}
		if check.Decision != domain.GateAllowed {
			t.Fatalf("multiple-entry check %d = %+v", index, check)
		}
	}
}

func TestClosureAndExceptionalRelease(t *testing.T) {
	fixture := newServiceFixture(t)
	activation := fixture.reserveAndActivate(t, "zone_guling", fixture.clock.Now().AddDate(0, 0, 1))
	visitTime := activation.Pass.ValidFrom.Add(10 * time.Hour)
	fixture.clock.Set(visitTime.Add(-time.Hour))
	closure, err := fixture.service.CreateClosure(fixture.dispatcher, domain.Closure{VenueID: "venue_flower_path", StartsAt: visitTime.Add(-time.Hour), EndsAt: visitTime.Add(3 * time.Hour), Reason: "high wind"})
	if err != nil || closure.ID == "" {
		t.Fatalf("closure: %+v %v", closure, err)
	}
	denied, err := fixture.service.CheckGate(fixture.inspector, GateCheckInput{VisitorID: "usr_visitor", VenueID: "venue_flower_path", OccurredAt: visitTime})
	if err != nil {
		t.Fatal(err)
	}
	if denied.Decision != domain.GateDenied || denied.ReasonCode != "temporary_closure" {
		t.Fatalf("closed gate = %+v", denied)
	}
	release, err := fixture.service.CreateExceptionalRelease(fixture.dispatcher, domain.ExceptionalRelease{VisitorID: "usr_visitor", VenueID: "venue_flower_path", Reason: "guided evacuation", ExpiresAt: visitTime.Add(2 * time.Hour), MaxUses: 1})
	if err != nil {
		t.Fatal(err)
	}
	if release.MaxUses != 1 || release.Version != 1 {
		t.Fatalf("release = %+v", release)
	}
	allowed, err := fixture.service.CheckGate(fixture.inspector, GateCheckInput{VisitorID: "usr_visitor", VenueID: "venue_flower_path", OccurredAt: visitTime.Add(time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	if allowed.Decision != domain.GateAllowed || allowed.ReasonCode != "exceptional_release" {
		t.Fatalf("release check = %+v", allowed)
	}
	again, err := fixture.service.CheckGate(fixture.inspector, GateCheckInput{VisitorID: "usr_visitor", VenueID: "venue_flower_path", OccurredAt: visitTime.Add(2 * time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	if again.Decision != domain.GateDenied || again.ReasonCode != "temporary_closure" {
		t.Fatalf("exhausted release check = %+v", again)
	}
}

func TestGateWithoutPassIsDurablyDenied(t *testing.T) {
	fixture := newServiceFixture(t)
	check, err := fixture.service.CheckGate(fixture.inspector, GateCheckInput{VisitorID: "usr_visitor", VenueID: "venue_flower_path", OccurredAt: fixture.clock.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if check.Decision != domain.GateDenied || check.ReasonCode != "pass_not_found" || check.ID == "" {
		t.Fatalf("check = %+v", check)
	}
}

func TestOfflineUploadDeduplicatesAndReportsPartialValidation(t *testing.T) {
	fixture := newServiceFixture(t)
	activation := fixture.reserveAndActivate(t, "zone_guling", fixture.clock.Now().AddDate(0, 0, 1))
	fixture.clock.Set(activation.Pass.ValidFrom.Add(10 * time.Hour))
	input := OfflineUploadInput{DeviceID: "gate-device-01", BatchKey: "batch-20260826-01", Items: []OfflineItem{
		{EventID: "event-1", VisitorID: "usr_visitor", VenueID: "venue_flower_path", OccurredAt: fixture.clock.Now().Add(-time.Minute)},
		{EventID: "event-1", VisitorID: "usr_visitor", VenueID: "venue_flower_path", OccurredAt: fixture.clock.Now()},
		{EventID: "event-2", VisitorID: "", VenueID: "venue_flower_path", OccurredAt: fixture.clock.Now()},
		{EventID: "event-3", VisitorID: "usr_visitor", VenueID: "venue_flower_path", OccurredAt: fixture.clock.Now().Add(-80 * time.Hour)},
	}}
	result, err := fixture.service.UploadOfflineScans(fixture.inspector, input)
	if err != nil {
		t.Fatal(err)
	}
	if result.Accepted != 1 || result.Rejected != 3 || len(result.Items) != 4 {
		t.Fatalf("result = %+v", result)
	}
	if result.Items[0].Check.Decision != domain.GateAllowed {
		t.Fatalf("first item = %+v", result.Items[0])
	}
	if result.Items[1].Error != "duplicate event_id in batch" {
		t.Fatalf("duplicate item = %+v", result.Items[1])
	}
	replayInput := OfflineUploadInput{DeviceID: "gate-device-01", BatchKey: "batch-20260826-02", Items: []OfflineItem{{EventID: "event-1", VisitorID: "usr_visitor", VenueID: "venue_flower_path", OccurredAt: fixture.clock.Now()}}}
	replay, err := fixture.service.UploadOfflineScans(fixture.inspector, replayInput)
	if err != nil {
		t.Fatal(err)
	}
	if !replay.Items[0].Replay || replay.Items[0].Check.ID != result.Items[0].Check.ID {
		t.Fatalf("replay = %+v", replay)
	}
}

func TestOfflineUploadRoleAndBatchValidation(t *testing.T) {
	fixture := newServiceFixture(t)
	input := OfflineUploadInput{DeviceID: "device", BatchKey: "batch", Items: []OfflineItem{{EventID: "event", VisitorID: "usr_visitor", VenueID: "venue_flower_path", OccurredAt: fixture.clock.Now()}}}
	if _, err := fixture.service.UploadOfflineScans(fixture.visitor, input); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("visitor upload error = %v", err)
	}
	input.Items = nil
	if _, err := fixture.service.UploadOfflineScans(fixture.inspector, input); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("empty batch error = %v", err)
	}
}

func TestMuseumBookingAndCancellation(t *testing.T) {
	fixture := newServiceFixture(t)
	fixture.reserveAndActivate(t, "zone_guling", fixture.clock.Now().AddDate(0, 0, 1))
	booking, err := fixture.service.BookMuseum(fixture.visitor, "slot_museum_tomorrow_am")
	if err != nil {
		t.Fatal(err)
	}
	if booking.Status != domain.BookingBooked {
		t.Fatalf("booking = %+v", booking)
	}
	cancelled, err := fixture.service.CancelMuseumBooking(fixture.visitor, booking.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cancelled.Status != domain.BookingCancelled || cancelled.Version != 2 {
		t.Fatalf("cancelled = %+v", cancelled)
	}
	if _, err := fixture.service.CancelMuseumBooking(fixture.visitor, booking.ID); !errors.Is(err, domain.ErrInvalidTransition) {
		t.Fatalf("second cancellation error = %v", err)
	}
}

func TestAuditAccessPreservesPagination(t *testing.T) {
	fixture := newServiceFixture(t)
	for index := 0; index < 3; index++ {
		_, err := fixture.service.CheckGate(fixture.inspector, GateCheckInput{VisitorID: "usr_visitor", VenueID: "venue_flower_path", OccurredAt: fixture.clock.Now().Add(time.Duration(index) * time.Minute)})
		if err != nil {
			t.Fatal(err)
		}
	}
	first, err := fixture.service.AuditEvents(fixture.dispatcher, domain.Page{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	second, err := fixture.service.AuditEvents(fixture.dispatcher, domain.Page{Limit: 2, Offset: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 2 || len(second) != 1 {
		t.Fatalf("pages = %d and %d", len(first), len(second))
	}
	if first[1].Sequence >= second[0].Sequence {
		t.Fatalf("audit ordering/pages overlap: %+v %+v", first, second)
	}
	if err := audit.Verify(append(first, second...)); err != nil {
		t.Fatalf("paged chain: %v", err)
	}
}

var _ = context.Background
