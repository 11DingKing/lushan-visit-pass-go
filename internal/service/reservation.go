package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/11DingKing/lushan-visit-pass-go/internal/domain"
	"github.com/11DingKing/lushan-visit-pass-go/internal/repository"
)

type ReserveInput struct {
	ZoneID         string
	VisitDate      time.Time
	IdempotencyKey string
}

func (s *Service) Reserve(ctx context.Context, input ReserveInput) (domain.Reservation, error) {
	user, err := actor(ctx, domain.RoleVisitor)
	if err != nil {
		return domain.Reservation{}, err
	}
	if strings.TrimSpace(input.ZoneID) == "" {
		return domain.Reservation{}, domain.FieldError{Field: "zone_id", Problem: "is required"}
	}
	if err := domain.ValidateVisitDate(input.VisitDate, s.clock.Now(), s.location); err != nil {
		return domain.Reservation{}, err
	}
	if err := requireKey(input.IdempotencyKey); err != nil {
		return domain.Reservation{}, err
	}
	fingerprint := requestHash(user.ID, input.ZoneID, input.VisitDate.Format("2006-01-02"))
	scope := "reservation.create:" + user.ID
	var result domain.Reservation
	err = s.store.WithinTx(ctx, func(tx repository.Tx) error {
		stored, replay, err := beginIdempotency(ctx, tx, scope, input.IdempotencyKey, fingerprint, s.clock.Now())
		if err != nil {
			return err
		}
		if replay {
			return json.Unmarshal(stored.ResponseBody, &result)
		}
		zone, err := tx.ZoneByID(ctx, input.ZoneID)
		if err != nil {
			return err
		}
		if err := tx.EnsureQuota(ctx, zone, input.VisitDate, s.clock.Now()); err != nil {
			return err
		}
		if err := tx.ClaimQuota(ctx, zone.ID, input.VisitDate, s.clock.Now()); err != nil {
			return err
		}
		id, err := s.ids.New("res")
		if err != nil {
			return err
		}
		now := s.clock.Now()
		result = domain.Reservation{ID: id, VisitorID: user.ID, ZoneID: zone.ID, VisitDate: input.VisitDate.In(s.location), Status: domain.ReservationHeld, Version: 1, CreatedAt: now, UpdatedAt: now}
		if err := tx.CreateReservation(ctx, result); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, user.ID, "reservation.create", "reservation", result.ID, "success", map[string]any{"zone_id": zone.ID, "visit_date": result.VisitDate.Format("2006-01-02")}); err != nil {
			return err
		}
		return completeIdempotency(ctx, tx, stored, result, now)
	})
	if err != nil {
		return domain.Reservation{}, fmt.Errorf("reserve admission: %w", err)
	}
	return result, nil
}

type ActivateInput struct {
	ReservationID  string
	ProviderRef    string
	AmountCents    int64
	IdempotencyKey string
}

type Activation struct {
	Reservation domain.Reservation `json:"reservation"`
	Payment     domain.Payment     `json:"payment"`
	Pass        domain.Pass        `json:"pass"`
}

func (s *Service) Activate(ctx context.Context, input ActivateInput) (Activation, error) {
	user, err := actor(ctx, domain.RoleVisitor)
	if err != nil {
		return Activation{}, err
	}
	if input.ReservationID == "" || input.ProviderRef == "" || input.AmountCents <= 0 {
		return Activation{}, domain.FieldError{Field: "activation", Problem: "reservation_id, provider_ref and positive amount_cents are required"}
	}
	if err := requireKey(input.IdempotencyKey); err != nil {
		return Activation{}, err
	}
	scope := "reservation.activate:" + user.ID
	fingerprint := requestHash(input.ReservationID, input.ProviderRef, fmt.Sprint(input.AmountCents))
	var result Activation
	err = s.store.WithinTx(ctx, func(tx repository.Tx) error {
		record, replay, err := beginIdempotency(ctx, tx, scope, input.IdempotencyKey, fingerprint, s.clock.Now())
		if err != nil {
			return err
		}
		if replay {
			return json.Unmarshal(record.ResponseBody, &result)
		}
		reservation, err := tx.ReservationByID(ctx, input.ReservationID)
		if err != nil {
			return err
		}
		if reservation.VisitorID != user.ID {
			return domain.ErrForbidden
		}
		expected := reservation.Version
		if err := reservation.Transition(domain.ReservationActive, s.clock.Now()); err != nil {
			return err
		}
		paymentID, err := s.ids.New("pay")
		if err != nil {
			return err
		}
		passID, err := s.ids.New("pass")
		if err != nil {
			return err
		}
		from, until, err := domain.PassWindow(reservation.VisitDate, s.location)
		if err != nil {
			return err
		}
		now := s.clock.Now()
		payment := domain.Payment{ID: paymentID, ReservationID: reservation.ID, ProviderRef: input.ProviderRef, AmountCents: input.AmountCents, Status: domain.PaymentCaptured, CapturedAt: now}
		pass := domain.Pass{ID: passID, VisitorID: user.ID, ReservationID: reservation.ID, ValidFrom: from, ValidUntil: until, Status: domain.PassActive, Version: 1, CreatedAt: now, UpdatedAt: now}
		if err := tx.UpdateReservation(ctx, reservation, expected); err != nil {
			return err
		}
		if err := tx.CreatePayment(ctx, payment); err != nil {
			return err
		}
		if err := tx.CreatePass(ctx, pass); err != nil {
			return err
		}
		if err := s.enqueue(ctx, tx, "pass.activated", reservation.ID, map[string]any{"pass_id": pass.ID}); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, user.ID, "reservation.activate", "reservation", reservation.ID, "success", map[string]any{"pass_id": pass.ID, "valid_until": until}); err != nil {
			return err
		}
		result = Activation{Reservation: reservation, Payment: payment, Pass: pass}
		return completeIdempotency(ctx, tx, record, result, now)
	})
	if err != nil {
		return Activation{}, fmt.Errorf("activate reservation: %w", err)
	}
	return result, nil
}

func beginIdempotency(ctx context.Context, tx repository.Tx, scope, key, fingerprint string, now time.Time) (repository.IdempotencyRecord, bool, error) {
	existing, err := tx.Idempotency(ctx, scope, key)
	if err == nil {
		if existing.RequestHash != fingerprint {
			return repository.IdempotencyRecord{}, false, domain.ErrIdempotencyReuse
		}
		if existing.State == "completed" {
			return existing, true, nil
		}
		if existing.LeaseUntil != nil && now.After(*existing.LeaseUntil) { return existing, false, nil }; return repository.IdempotencyRecord{}, false, fmt.Errorf("request is already in progress: %w", domain.ErrConflict)
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return repository.IdempotencyRecord{}, false, err
	}
	lease := now.Add(30 * time.Second)
	record := repository.IdempotencyRecord{Scope: scope, Key: key, RequestHash: fingerprint, State: "started", LeaseUntil: &lease, CreatedAt: now, UpdatedAt: now}
	if err := tx.BeginIdempotency(ctx, record); err != nil {
		return repository.IdempotencyRecord{}, false, err
	}
	return record, false, nil
}

func completeIdempotency(ctx context.Context, tx repository.Tx, record repository.IdempotencyRecord, response any, now time.Time) error {
	body, err := json.Marshal(response)
	if err != nil {
		return fmt.Errorf("encode idempotent response: %w", err)
	}
	record.ResponseCode, record.ResponseBody, record.State, record.UpdatedAt = 200, body, "completed", now
	return tx.CompleteIdempotency(ctx, record)
}

func requestHash(parts ...string) string {
	digest := sha256.Sum256([]byte(strings.Join(parts, "\x1f")))
	return hex.EncodeToString(digest[:])
}
