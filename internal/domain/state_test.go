package domain

import (
	"errors"
	"testing"
	"time"
)

func TestReservationTransitions(t *testing.T) {
	now := time.Date(2026, 8, 25, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		from    ReservationStatus
		to      ReservationStatus
		allowed bool
	}{
		{"held to active", ReservationHeld, ReservationActive, true},
		{"held to cancelled", ReservationHeld, ReservationCancelled, true},
		{"held to expired", ReservationHeld, ReservationExpired, true},
		{"held to rescheduled", ReservationHeld, ReservationRescheduled, true},
		{"active to refunded", ReservationActive, ReservationRefunded, true},
		{"active to rescheduled", ReservationActive, ReservationRescheduled, true},
		{"active to cancelled", ReservationActive, ReservationCancelled, false},
		{"cancelled to active", ReservationCancelled, ReservationActive, false},
		{"expired to held", ReservationExpired, ReservationHeld, false},
		{"refunded to active", ReservationRefunded, ReservationActive, false},
		{"rescheduled to active", ReservationRescheduled, ReservationActive, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			reservation := Reservation{Status: test.from, Version: 4, UpdatedAt: now.Add(-time.Hour)}
			err := reservation.Transition(test.to, now)
			if test.allowed {
				if err != nil {
					t.Fatalf("transition failed: %v", err)
				}
				if reservation.Status != test.to {
					t.Fatalf("status = %s, want %s", reservation.Status, test.to)
				}
				if reservation.Version != 5 {
					t.Fatalf("version = %d, want 5", reservation.Version)
				}
				if !reservation.UpdatedAt.Equal(now) {
					t.Fatalf("updated_at = %v", reservation.UpdatedAt)
				}
				return
			}
			if !errors.Is(err, ErrInvalidTransition) {
				t.Fatalf("error = %v, want invalid transition", err)
			}
			if reservation.Status != test.from || reservation.Version != 4 {
				t.Fatalf("rejected transition mutated reservation: %+v", reservation)
			}
		})
	}
}

func TestMuseumBookingTransitions(t *testing.T) {
	now := time.Date(2026, 8, 25, 11, 0, 0, 0, time.UTC)
	for _, destination := range []BookingStatus{BookingAttended, BookingCancelled, BookingNoShow} {
		t.Run(string(destination), func(t *testing.T) {
			booking := MuseumBooking{Status: BookingBooked, Version: 1}
			if err := booking.Transition(destination, now); err != nil {
				t.Fatalf("transition: %v", err)
			}
			if booking.Status != destination || booking.Version != 2 {
				t.Fatalf("unexpected booking: %+v", booking)
			}
		})
	}
	terminal := []BookingStatus{BookingAttended, BookingCancelled, BookingNoShow}
	for _, source := range terminal {
		booking := MuseumBooking{Status: source, Version: 3}
		if err := booking.Transition(BookingBooked, now); !errors.Is(err, ErrInvalidTransition) {
			t.Fatalf("source %s error = %v", source, err)
		}
		if booking.Version != 3 {
			t.Fatalf("source %s mutated version", source)
		}
	}
}

func TestValidateVisitDate(t *testing.T) {
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 25, 23, 30, 0, 0, location)
	tests := []struct {
		name  string
		date  time.Time
		valid bool
	}{
		{"today", time.Date(2026, 8, 25, 0, 0, 0, 0, location), true},
		{"tomorrow", time.Date(2026, 8, 26, 0, 0, 0, 0, location), true},
		{"three months", time.Date(2026, 11, 25, 0, 0, 0, 0, location), true},
		{"yesterday", time.Date(2026, 8, 24, 23, 59, 0, 0, location), false},
		{"too far", time.Date(2026, 11, 26, 0, 0, 0, 0, location), false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateVisitDate(test.date, now, location)
			if test.valid && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !test.valid && !errors.Is(err, ErrValidation) {
				t.Fatalf("error = %v, want validation", err)
			}
		})
	}
	if err := ValidateVisitDate(now, now, nil); !errors.Is(err, ErrValidation) {
		t.Fatalf("nil location error = %v", err)
	}
}

func TestPassWindowUsesCalendarDays(t *testing.T) {
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	visit := time.Date(2026, 8, 25, 18, 45, 0, 0, location)
	from, until, err := PassWindow(visit, location)
	if err != nil {
		t.Fatal(err)
	}
	if got := from.Format(time.RFC3339); got != "2026-08-25T00:00:00+08:00" {
		t.Fatalf("from = %s", got)
	}
	if got := until.Format(time.RFC3339); got != "2026-09-01T00:00:00+08:00" {
		t.Fatalf("until = %s", got)
	}
	pass := Pass{Status: PassActive, ValidFrom: from, ValidUntil: until}
	checks := []struct {
		at      time.Time
		covered bool
	}{
		{from.Add(-time.Nanosecond), false},
		{from, true},
		{until.Add(-time.Nanosecond), true},
		{until, false},
	}
	for _, check := range checks {
		if got := pass.Covers(check.at); got != check.covered {
			t.Fatalf("Covers(%v) = %v, want %v", check.at, got, check.covered)
		}
	}
	pass.Status = PassRevoked
	if pass.Covers(from.Add(time.Hour)) {
		t.Fatal("revoked pass covered visit")
	}
}

func TestValidateClosure(t *testing.T) {
	now := time.Date(2026, 8, 25, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		closure Closure
		valid   bool
	}{
		{"venue", Closure{VenueID: "venue", StartsAt: now, EndsAt: now.Add(time.Hour), Reason: "wind"}, true},
		{"zone", Closure{ZoneID: "zone", StartsAt: now, EndsAt: now.Add(time.Hour), Reason: "storm"}, true},
		{"neither target", Closure{StartsAt: now, EndsAt: now.Add(time.Hour), Reason: "storm"}, false},
		{"both targets", Closure{VenueID: "venue", ZoneID: "zone", StartsAt: now, EndsAt: now.Add(time.Hour), Reason: "storm"}, false},
		{"reverse window", Closure{VenueID: "venue", StartsAt: now, EndsAt: now.Add(-time.Hour), Reason: "storm"}, false},
		{"empty reason", Closure{VenueID: "venue", StartsAt: now, EndsAt: now.Add(time.Hour), Reason: "  "}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateClosure(test.closure)
			if test.valid && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !test.valid && !errors.Is(err, ErrValidation) {
				t.Fatalf("error = %v", err)
			}
		})
	}
	closure := Closure{VenueID: "venue", StartsAt: now, EndsAt: now.Add(time.Hour), Reason: "storm"}
	if closure.ActiveAt(now.Add(-time.Nanosecond)) || !closure.ActiveAt(now) || closure.ActiveAt(now.Add(time.Hour)) {
		t.Fatal("closure interval boundaries are incorrect")
	}
	revoked := now
	closure.RevokedAt = &revoked
	if closure.ActiveAt(now.Add(time.Minute)) {
		t.Fatal("revoked closure remained active")
	}
}

func TestValidateExceptionalRelease(t *testing.T) {
	now := time.Date(2026, 8, 25, 10, 0, 0, 0, time.UTC)
	base := ExceptionalRelease{VisitorID: "visitor", VenueID: "venue", Reason: "medical evacuation", ExpiresAt: now.Add(time.Hour), MaxUses: 1}
	if err := ValidateRelease(base, now); err != nil {
		t.Fatalf("valid release: %v", err)
	}
	tests := []struct {
		name   string
		mutate func(*ExceptionalRelease)
	}{
		{"missing visitor", func(value *ExceptionalRelease) { value.VisitorID = "" }},
		{"missing venue", func(value *ExceptionalRelease) { value.VenueID = "" }},
		{"zero uses", func(value *ExceptionalRelease) { value.MaxUses = 0 }},
		{"too many uses", func(value *ExceptionalRelease) { value.MaxUses = 11 }},
		{"past expiry", func(value *ExceptionalRelease) { value.ExpiresAt = now }},
		{"too long", func(value *ExceptionalRelease) { value.ExpiresAt = now.Add(25 * time.Hour) }},
		{"missing reason", func(value *ExceptionalRelease) { value.Reason = " " }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			value := base
			test.mutate(&value)
			if err := ValidateRelease(value, now); !errors.Is(err, ErrValidation) {
				t.Fatalf("error = %v", err)
			}
		})
	}
	if !base.AvailableAt(now) {
		t.Fatal("fresh release unavailable")
	}
	base.UsedCount = base.MaxUses
	if base.AvailableAt(now) {
		t.Fatal("exhausted release available")
	}
}

func TestValidateMuseumSlot(t *testing.T) {
	now := time.Date(2026, 8, 26, 9, 0, 0, 0, time.UTC)
	valid := MuseumSlot{VenueID: "museum", StartsAt: now, EndsAt: now.Add(2 * time.Hour), Capacity: 100}
	if err := ValidateSlot(valid); err != nil {
		t.Fatal(err)
	}
	invalid := []MuseumSlot{
		{StartsAt: now, EndsAt: now.Add(time.Hour), Capacity: 1},
		{VenueID: "museum", StartsAt: now, EndsAt: now.Add(time.Hour), Capacity: 0},
		{VenueID: "museum", StartsAt: now, EndsAt: now, Capacity: 1},
		{VenueID: "museum", StartsAt: now, EndsAt: now.Add(5 * time.Hour), Capacity: 1},
	}
	for index, slot := range invalid {
		if err := ValidateSlot(slot); !errors.Is(err, ErrValidation) {
			t.Fatalf("case %d error = %v", index, err)
		}
	}
}

func TestValidateUserAndRole(t *testing.T) {
	user := User{ID: "user", Email: "person@example.test", Role: RoleVisitor, RealName: "Person", IdentityNo: "IDENTITY-1"}
	if err := ValidateUser(user); err != nil {
		t.Fatal(err)
	}
	for _, role := range []Role{RoleVisitor, RoleInspector, RoleVenueAdmin, RoleDispatcher} {
		if !role.Valid() {
			t.Fatalf("role %q invalid", role)
		}
	}
	if Role("root").Valid() {
		t.Fatal("unknown role valid")
	}
	tests := []struct {
		name   string
		mutate func(*User)
	}{
		{"missing id", func(value *User) { value.ID = "" }},
		{"bad email", func(value *User) { value.Email = "invalid" }},
		{"bad role", func(value *User) { value.Role = "root" }},
		{"missing name", func(value *User) { value.RealName = " " }},
		{"short identity", func(value *User) { value.IdentityNo = "12" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			value := user
			test.mutate(&value)
			if err := ValidateUser(value); !errors.Is(err, ErrValidation) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestPageNormalize(t *testing.T) {
	tests := []struct {
		input Page
		want  Page
	}{
		{Page{}, Page{Limit: 50}},
		{Page{Limit: -1, Offset: -2}, Page{Limit: 50}},
		{Page{Limit: 10, Offset: 20}, Page{Limit: 10, Offset: 20}},
		{Page{Limit: 1000, Offset: 3}, Page{Limit: 200, Offset: 3}},
	}
	for _, test := range tests {
		if got := test.input.Normalize(); got != test.want {
			t.Fatalf("Normalize(%+v) = %+v, want %+v", test.input, got, test.want)
		}
	}
}

func TestTypedErrorsPreserveSentinels(t *testing.T) {
	field := FieldError{Field: "visit_date", Problem: "invalid"}
	if !errors.Is(field, ErrValidation) {
		t.Fatal("field error does not unwrap validation")
	}
	transition := TransitionError{Entity: "pass", From: "active", To: "active"}
	if !errors.Is(transition, ErrInvalidTransition) {
		t.Fatal("transition error does not unwrap sentinel")
	}
	conflict := ConflictError{Resource: "reservation", Key: "same-day"}
	if !errors.Is(conflict, ErrConflict) {
		t.Fatal("conflict error does not unwrap sentinel")
	}
	if field.Error() != "visit_date: invalid" {
		t.Fatalf("field error = %q", field.Error())
	}
}
