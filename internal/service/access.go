package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/11DingKing/lushan-visit-pass-go/internal/domain"
	"github.com/11DingKing/lushan-visit-pass-go/internal/repository"
	"github.com/11DingKing/lushan-visit-pass-go/internal/requestctx"
)

type GateCheckInput struct {
	VisitorID     string
	VenueID       string
	OccurredAt    time.Time
	DeviceID      string
	DeviceEventID string
}

func (s *Service) CheckGate(ctx context.Context, input GateCheckInput) (domain.GateCheck, error) {
	inspector, err := actor(ctx, domain.RoleInspector)
	if err != nil {
		return domain.GateCheck{}, err
	}
	if input.VisitorID == "" || input.VenueID == "" {
		return domain.GateCheck{}, domain.FieldError{Field: "gate_check", Problem: "visitor_id and venue_id are required"}
	}
	if input.OccurredAt.IsZero() {
		input.OccurredAt = s.clock.Now()
	}
	var check domain.GateCheck
	err = s.store.WithinTx(ctx, func(tx repository.Tx) error {
		var err error
		check, err = s.evaluateGate(ctx, tx, inspector.ID, input)
		return err
	})
	if err != nil {
		return domain.GateCheck{}, fmt.Errorf("check gate access: %w", err)
	}
	return check, nil
}

func (s *Service) evaluateGate(ctx context.Context, tx repository.Tx, inspectorID string, input GateCheckInput) (domain.GateCheck, error) {
	venue, err := tx.VenueByID(ctx, input.VenueID)
	if err != nil {
		return domain.GateCheck{}, err
	}
	if !venue.Active {
		return domain.GateCheck{}, fmt.Errorf("venue inactive: %w", domain.ErrClosed)
	}
	id, err := s.ids.New("scan")
	if err != nil {
		return domain.GateCheck{}, err
	}
	check := domain.GateCheck{
		ID: id, VisitorID: input.VisitorID, VenueID: venue.ID, InspectorID: inspectorID,
		DeviceID: input.DeviceID, DeviceEventID: input.DeviceEventID, OccurredAt: input.OccurredAt,
		ReceivedAt: s.clock.Now(), RequestID: requestIDOrInternal(ctx), Decision: domain.GateDenied, ReasonCode: "pass_not_found",
	}
	pass, passErr := tx.ActivePassForVisitor(ctx, input.VisitorID, input.OccurredAt)
	if passErr == nil {
		check.PassID = pass.ID
		check.ReasonCode = "allowed"
		if !pass.Covers(input.OccurredAt) {
			check.ReasonCode = "pass_outside_validity"
		}
		closure, closureErr := tx.ActiveClosure(ctx, venue.ZoneID, venue.ID, input.OccurredAt)
		if closureErr == nil && closure.ActiveAt(input.OccurredAt) {
			check.ReasonCode = "temporary_closure"
			release, releaseErr := tx.AvailableRelease(ctx, input.VisitorID, venue.ID, input.OccurredAt)
			if releaseErr == nil && release.AvailableAt(input.OccurredAt) {
				expected := release.Version
				release.UsedCount++
				release.Version++
				if err := tx.UseExceptionalRelease(ctx, release, expected); err != nil {
					return domain.GateCheck{}, err
				}
				check.ReasonCode = "exceptional_release"
			} else if releaseErr != nil && !errors.Is(releaseErr, domain.ErrNotFound) {
				return domain.GateCheck{}, releaseErr
			}
		} else if closureErr != nil && !errors.Is(closureErr, domain.ErrNotFound) {
			return domain.GateCheck{}, closureErr
		}
		if check.ReasonCode == "allowed" && venue.RepeatPolicy == domain.RepeatOncePerDay {
			local := input.OccurredAt.In(s.location)
			start := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, s.location)
			count, err := tx.AllowedGateCheckCount(ctx, pass.ID, venue.ID, start, start.AddDate(0, 0, 1))
			if err != nil {
				return domain.GateCheck{}, err
			}
			if count > 0 {
				check.ReasonCode = "repeat_not_allowed"
			}
		}
	} else if !errors.Is(passErr, domain.ErrNotFound) {
		return domain.GateCheck{}, passErr
	}
	if check.ReasonCode == "allowed" || check.ReasonCode == "exceptional_release" {
		check.Decision = domain.GateAllowed
	}
	if err := tx.CreateGateCheck(ctx, check); err != nil {
		return domain.GateCheck{}, err
	}
	if err := s.audit(ctx, tx, inspectorID, "gate.check", "gate_check", check.ID, string(check.Decision), map[string]any{"visitor_id": input.VisitorID, "venue_id": venue.ID, "reason_code": check.ReasonCode}); err != nil {
		return domain.GateCheck{}, err
	}
	return check, nil
}

func requestIDOrInternal(ctx context.Context) string {
	value := requestctx.RequestID(ctx)
	if value == "" {
		return "internal"
	}
	return value
}
