package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/11DingKing/lushan-visit-pass-go/internal/domain"
	"github.com/11DingKing/lushan-visit-pass-go/internal/repository"
)

func (s *Service) Reschedule(ctx context.Context, reservationID string, newDate time.Time) (domain.Reservation, error) {
	visitor, err := actor(ctx, domain.RoleVisitor)
	if err != nil {
		return domain.Reservation{}, err
	}
	if err := domain.ValidateVisitDate(newDate, s.clock.Now(), s.location); err != nil {
		return domain.Reservation{}, err
	}
	var replacement domain.Reservation
	err = s.store.WithinTx(ctx, func(tx repository.Tx) error {
		original, err := tx.ReservationByID(ctx, reservationID)
		if err != nil {
			return err
		}
		if original.VisitorID != visitor.ID {
			return domain.ErrForbidden
		}
		if original.Status != domain.ReservationHeld && original.Status != domain.ReservationActive {
			return domain.TransitionError{Entity: "reservation", From: string(original.Status), To: string(domain.ReservationRescheduled)}
		}
		if encodeBusinessDate(original.VisitDate, s.location) == encodeBusinessDate(newDate, s.location) {
			return domain.FieldError{Field: "visit_date", Problem: "must differ from current date"}
		}
		zone, err := tx.ZoneByID(ctx, original.ZoneID)
		if err != nil {
			return err
		}
		if err := tx.EnsureQuota(ctx, zone, newDate, s.clock.Now()); err != nil {
			return err
		}
		if err := tx.ClaimQuota(ctx, zone.ID, newDate, s.clock.Now()); err != nil {
			return err
		}
		id, err := s.ids.New("res")
		if err != nil {
			return err
		}
		now := s.clock.Now()
		replacement = domain.Reservation{ID: id, VisitorID: original.VisitorID, ZoneID: original.ZoneID, VisitDate: newDate.In(s.location), Status: original.Status, Version: 1, CreatedAt: now, UpdatedAt: now}
		if err := tx.CreateReservation(ctx, replacement); err != nil {
			return err
		}
		if original.Status == domain.ReservationActive {
			from, until, err := domain.PassWindow(newDate, s.location)
			if err != nil {
				return err
			}
			if err := tx.MoveEntitlement(ctx, original.ID, replacement.ID, from, until, now); err != nil {
				return err
			}
		}
		expected := original.Version
		if err := original.Transition(domain.ReservationRescheduled, now); err != nil {
			return err
		}
		original.ReplacedBy = replacement.ID
		if err := tx.UpdateReservation(ctx, original, expected); err != nil {
			return err
		}
		if err := tx.ReleaseQuota(ctx, original.ZoneID, original.VisitDate, now); err != nil {
			return err
		}
		if err := s.enqueue(ctx, tx, "reservation.rescheduled", replacement.ID, map[string]any{"previous_id": original.ID}); err != nil {
			return err
		}
		return s.audit(ctx, tx, visitor.ID, "reservation.reschedule", "reservation", original.ID, "success", map[string]any{"replacement_id": replacement.ID, "new_date": encodeBusinessDate(newDate, s.location)})
	})
	if err != nil {
		return domain.Reservation{}, fmt.Errorf("reschedule reservation: %w", err)
	}
	return replacement, nil
}

type RefundResult struct {
	RefundID    string             `json:"refund_id"`
	Reservation domain.Reservation `json:"reservation"`
	Payment     domain.Payment     `json:"payment"`
	Pass        domain.Pass        `json:"pass"`
}

func (s *Service) Refund(ctx context.Context, reservationID, reason string) (RefundResult, error) {
	visitor, err := actor(ctx, domain.RoleVisitor)
	if err != nil {
		return RefundResult{}, err
	}
	if strings.TrimSpace(reason) == "" {
		return RefundResult{}, domain.FieldError{Field: "reason", Problem: "is required"}
	}
	var result RefundResult
	err = s.store.WithinTx(ctx, func(tx repository.Tx) error {
		reservation, err := tx.ReservationByID(ctx, reservationID)
		if err != nil {
			return err
		}
		if reservation.VisitorID != visitor.ID {
			return domain.ErrForbidden
		}
		if reservation.Status != domain.ReservationActive {
			return domain.TransitionError{Entity: "reservation", From: string(reservation.Status), To: string(domain.ReservationRefunded)}
		}
		payment, err := tx.PaymentByReservation(ctx, reservation.ID)
		if err != nil {
			return err
		}
		pass, err := tx.PassByReservation(ctx, reservation.ID)
		if err != nil {
			return err
		}
		now := s.clock.Now()
		if !now.Before(pass.ValidFrom) {
			return domain.FieldError{Field: "reservation", Problem: "refund is unavailable after pass validity begins"}
		}
		reservationVersion, passVersion := reservation.Version, pass.Version
		if err := reservation.Transition(domain.ReservationRefunded, now); err != nil {
			return err
		}
		pass.Status, pass.Version, pass.UpdatedAt = domain.PassRevoked, pass.Version+1, now
		payment.Status, payment.RefundedAt = domain.PaymentRefunded, &now
		refundID, err := s.ids.New("rfd")
		if err != nil {
			return err
		}
		if err := tx.UpdateReservation(ctx, reservation, reservationVersion); err != nil {
			return err
		}
		if err := tx.UpdatePass(ctx, pass, passVersion); err != nil {
			return err
		}
		if err := tx.UpdatePayment(ctx, payment); err != nil {
			return err
		}
		if err := tx.ReleaseQuota(ctx, reservation.ZoneID, reservation.VisitDate, now); err != nil {
			return err
		}
		if err := tx.CreateRefund(ctx, repository.Refund{ID: refundID, ReservationID: reservation.ID, PaymentID: payment.ID, RequestedBy: visitor.ID, Reason: reason, Status: "completed", CreatedAt: now, CompletedAt: &now}); err != nil {
			return err
		}
		if err := s.enqueue(ctx, tx, "refund.completed", refundID, map[string]any{"reservation_id": reservation.ID, "amount_cents": payment.AmountCents}); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, visitor.ID, "reservation.refund", "reservation", reservation.ID, "success", map[string]any{"refund_id": refundID, "amount_cents": payment.AmountCents}); err != nil {
			return err
		}
		result = RefundResult{RefundID: refundID, Reservation: reservation, Payment: payment, Pass: pass}
		return nil
	})
	if err != nil {
		return RefundResult{}, fmt.Errorf("refund reservation: %w", err)
	}
	return result, nil
}

func (s *Service) CreateClosure(ctx context.Context, closure domain.Closure) (domain.Closure, error) {
	dispatcher, err := actor(ctx, domain.RoleDispatcher)
	if err != nil {
		return domain.Closure{}, err
	}
	closure.CreatedBy, closure.CreatedAt = dispatcher.ID, s.clock.Now()
	if err := domain.ValidateClosure(closure); err != nil {
		return domain.Closure{}, err
	}
	closure.ID, err = s.ids.New("cls")
	if err != nil {
		return domain.Closure{}, err
	}
	err = s.store.WithinTx(ctx, func(tx repository.Tx) error {
		if closure.VenueID != "" {
			if _, err := tx.VenueByID(ctx, closure.VenueID); err != nil {
				return err
			}
		}
		if closure.ZoneID != "" {
			if _, err := tx.ZoneByID(ctx, closure.ZoneID); err != nil {
				return err
			}
		}
		if err := tx.CreateClosure(ctx, closure); err != nil {
			return err
		}
		if err := s.enqueue(ctx, tx, "closure.created", closure.ID, closure); err != nil {
			return err
		}
		return s.audit(ctx, tx, dispatcher.ID, "closure.create", "closure", closure.ID, "success", map[string]any{"venue_id": closure.VenueID, "zone_id": closure.ZoneID})
	})
	if err != nil {
		return domain.Closure{}, fmt.Errorf("create closure: %w", err)
	}
	return closure, nil
}

func (s *Service) CreateExceptionalRelease(ctx context.Context, release domain.ExceptionalRelease) (domain.ExceptionalRelease, error) {
	dispatcher, err := actor(ctx, domain.RoleDispatcher)
	if err != nil {
		return domain.ExceptionalRelease{}, err
	}
	release.CreatedBy, release.CreatedAt, release.Version = dispatcher.ID, s.clock.Now(), 1
	if err := domain.ValidateRelease(release, s.clock.Now()); err != nil {
		return domain.ExceptionalRelease{}, err
	}
	release.ID, err = s.ids.New("rel")
	if err != nil {
		return domain.ExceptionalRelease{}, err
	}
	err = s.store.WithinTx(ctx, func(tx repository.Tx) error {
		if _, err := tx.UserByID(ctx, release.VisitorID); err != nil {
			return err
		}
		if _, err := tx.VenueByID(ctx, release.VenueID); err != nil {
			return err
		}
		if err := tx.CreateExceptionalRelease(ctx, release); err != nil {
			return err
		}
		return s.audit(ctx, tx, dispatcher.ID, "exceptional_release.create", "exceptional_release", release.ID, "success", map[string]any{"visitor_id": release.VisitorID, "venue_id": release.VenueID, "max_uses": release.MaxUses})
	})
	if err != nil {
		return domain.ExceptionalRelease{}, fmt.Errorf("create exceptional release: %w", err)
	}
	return release, nil
}

func (s *Service) AuditEvents(ctx context.Context, page domain.Page) ([]domain.AuditEvent, error) {
	if _, err := actor(ctx, domain.RoleDispatcher, domain.RoleVenueAdmin); err != nil {
		return nil, err
	}
	return s.store.AuditEvents(ctx, page)
}

func encodeBusinessDate(value time.Time, location *time.Location) string {
	return value.In(location).Format("2006-01-02")
}

var _ = errors.Is
