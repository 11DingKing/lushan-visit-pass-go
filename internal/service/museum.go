package service

import (
	"context"
	"fmt"

	"github.com/11DingKing/lushan-visit-pass-go/internal/domain"
	"github.com/11DingKing/lushan-visit-pass-go/internal/repository"
)

func (s *Service) BookMuseum(ctx context.Context, slotID string) (domain.MuseumBooking, error) {
	visitor, err := actor(ctx, domain.RoleVisitor)
	if err != nil {
		return domain.MuseumBooking{}, err
	}
	if slotID == "" {
		return domain.MuseumBooking{}, domain.FieldError{Field: "slot_id", Problem: "is required"}
	}
	var booking domain.MuseumBooking
	err = s.store.WithinTx(ctx, func(tx repository.Tx) error {
		slot, err := tx.MuseumSlotByID(ctx, slotID)
		if err != nil {
			return err
		}
		venue, err := tx.VenueByID(ctx, slot.VenueID)
		if err != nil {
			return err
		}
		if venue.Kind != domain.VenueMuseum {
			return domain.FieldError{Field: "slot_id", Problem: "does not belong to a museum"}
		}
		if _, err := tx.ActivePassForVisitor(ctx, visitor.ID, slot.StartsAt); err != nil {
			return fmt.Errorf("museum booking requires valid pass: %w", err)
		}
		if err := tx.ClaimMuseumSlot(ctx, slot.ID, s.clock.Now()); err != nil {
			return err
		}
		id, err := s.ids.New("mbk")
		if err != nil {
			return err
		}
		now := s.clock.Now()
		booking = domain.MuseumBooking{ID: id, SlotID: slot.ID, VisitorID: visitor.ID, Status: domain.BookingBooked, Version: 1, CreatedAt: now, UpdatedAt: now}
		if err := tx.CreateMuseumBooking(ctx, booking); err != nil {
			return err
		}
		return s.audit(ctx, tx, visitor.ID, "museum.book", "museum_booking", booking.ID, "success", map[string]any{"slot_id": slot.ID})
	})
	if err != nil {
		return domain.MuseumBooking{}, fmt.Errorf("book museum slot: %w", err)
	}
	return booking, nil
}

func (s *Service) CancelMuseumBooking(ctx context.Context, bookingID string) (domain.MuseumBooking, error) {
	visitor, err := actor(ctx, domain.RoleVisitor)
	if err != nil {
		return domain.MuseumBooking{}, err
	}
	var booking domain.MuseumBooking
	err = s.store.WithinTx(ctx, func(tx repository.Tx) error {
		var err error
		booking, err = tx.MuseumBookingByID(ctx, bookingID)
		if err != nil {
			return err
		}
		if booking.VisitorID != visitor.ID {
			return domain.ErrForbidden
		}
		slot, err := tx.MuseumSlotByID(ctx, booking.SlotID)
		if err != nil {
			return err
		}
		if !s.clock.Now().Before(slot.StartsAt) {
			return domain.FieldError{Field: "booking", Problem: "cannot cancel after slot starts"}
		}
		expected := booking.Version
		if err := booking.Transition(domain.BookingCancelled, s.clock.Now()); err != nil {
			return err
		}
		if err := tx.UpdateMuseumBooking(ctx, booking, expected); err != nil {
			return err
		}
		if err := tx.ReleaseMuseumSlot(ctx, slot.ID); err != nil {
			return err
		}
		return s.audit(ctx, tx, visitor.ID, "museum.cancel", "museum_booking", booking.ID, "success", map[string]any{"slot_id": slot.ID})
	})
	if err != nil {
		return domain.MuseumBooking{}, fmt.Errorf("cancel museum booking: %w", err)
	}
	return booking, nil
}
