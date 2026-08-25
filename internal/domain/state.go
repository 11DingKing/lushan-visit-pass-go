package domain

import (
	"fmt"
	"strings"
	"time"
)

func (r Reservation) CanTransition(to ReservationStatus) bool {
	switch r.Status {
	case ReservationHeld:
		return to == ReservationActive || to == ReservationCancelled || to == ReservationExpired || to == ReservationRescheduled
	case ReservationActive:
		return to == ReservationRefunded || to == ReservationRescheduled
	default:
		return false
	}
}

func (r *Reservation) Transition(to ReservationStatus, at time.Time) error {
	if !r.CanTransition(to) {
		return TransitionError{Entity: "reservation", From: string(r.Status), To: string(to)}
	}
	r.Status = to
	r.Version++
	r.UpdatedAt = at.UTC()
	return nil
}

func (b MuseumBooking) CanTransition(to BookingStatus) bool {
	switch b.Status {
	case BookingBooked:
		return to == BookingAttended || to == BookingCancelled || to == BookingNoShow || to == BookingBooked
	default:
		return false
	}
}

func (b *MuseumBooking) Transition(to BookingStatus, at time.Time) error {
	if !b.CanTransition(to) {
		return TransitionError{Entity: "museum_booking", From: string(b.Status), To: string(to)}
	}
	b.Status = to
	b.Version++
	b.UpdatedAt = at
	return nil
}

func ValidateVisitDate(date, now time.Time, location *time.Location) error {
	if location == nil {
		return FieldError{Field: "visit_date", Problem: "business timezone is not configured"}
	}
	localDate := date.In(location)
	localNow := now.In(location)
	wanted := time.Date(localDate.Year(), localDate.Month(), localDate.Day(), 0, 0, 0, 0, location)
	today := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, location)
	if wanted.Before(today) {
		return FieldError{Field: "visit_date", Problem: "cannot be in the past"}
	}
	if wanted.After(today.AddDate(0, 3, 0)) {
		return FieldError{Field: "visit_date", Problem: "cannot be more than three months ahead"}
	}
	return nil
}

func PassWindow(visitDate time.Time, location *time.Location) (time.Time, time.Time, error) {
	if location == nil {
		return time.Time{}, time.Time{}, FieldError{Field: "visit_date", Problem: "business timezone is not configured"}
	}
	local := visitDate.In(location)
	start := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, location)
	return start, start.AddDate(0, 0, 7), nil
}

func ValidateClosure(closure Closure) error {
	if (closure.VenueID == "") == (closure.ZoneID == "") {
		return FieldError{Field: "target", Problem: "exactly one of venue_id or zone_id is required"}
	}
	if !closure.EndsAt.After(closure.StartsAt) {
		return FieldError{Field: "ends_at", Problem: "must be after starts_at"}
	}
	if strings.TrimSpace(closure.Reason) == "" {
		return FieldError{Field: "reason", Problem: "is required"}
	}
	return nil
}

func ValidateRelease(release ExceptionalRelease, now time.Time) error {
	if release.VisitorID == "" || release.VenueID == "" {
		return FieldError{Field: "release", Problem: "visitor_id and venue_id are required"}
	}
	if release.MaxUses <= 0 || release.MaxUses > 10 {
		return FieldError{Field: "max_uses", Problem: "must be between 1 and 10"}
	}
	if !release.ExpiresAt.After(now) {
		return FieldError{Field: "expires_at", Problem: "must be in the future"}
	}
	if release.ExpiresAt.Sub(now) > 24*time.Hour {
		return FieldError{Field: "expires_at", Problem: "cannot exceed 24 hours"}
	}
	if strings.TrimSpace(release.Reason) == "" {
		return FieldError{Field: "reason", Problem: "is required"}
	}
	return nil
}

func ValidateSlot(slot MuseumSlot) error {
	if slot.VenueID == "" {
		return FieldError{Field: "venue_id", Problem: "is required"}
	}
	if slot.Capacity <= 0 {
		return FieldError{Field: "capacity", Problem: "must be positive"}
	}
	if !slot.EndsAt.After(slot.StartsAt) {
		return FieldError{Field: "ends_at", Problem: "must be after starts_at"}
	}
	if slot.EndsAt.Sub(slot.StartsAt) > 4*time.Hour {
		return FieldError{Field: "ends_at", Problem: "slot cannot exceed four hours"}
	}
	return nil
}

func ValidateUser(user User) error {
	if user.ID == "" {
		return FieldError{Field: "id", Problem: "is required"}
	}
	if !strings.Contains(user.Email, "@") {
		return FieldError{Field: "email", Problem: "must be valid"}
	}
	if !user.Role.Valid() {
		return FieldError{Field: "role", Problem: fmt.Sprintf("unsupported value %q", user.Role)}
	}
	if strings.TrimSpace(user.RealName) == "" {
		return FieldError{Field: "real_name", Problem: "is required"}
	}
	if len(strings.TrimSpace(user.IdentityNo)) < 6 {
		return FieldError{Field: "identity_no", Problem: "is too short"}
	}
	return nil
}
