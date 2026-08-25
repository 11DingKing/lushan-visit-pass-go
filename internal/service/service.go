package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/11DingKing/lushan-visit-pass-go/internal/clock"
	"github.com/11DingKing/lushan-visit-pass-go/internal/domain"
	"github.com/11DingKing/lushan-visit-pass-go/internal/idgen"
	"github.com/11DingKing/lushan-visit-pass-go/internal/repository"
	"github.com/11DingKing/lushan-visit-pass-go/internal/requestctx"
)

type Service struct {
	store      repository.Store
	clock      clock.Clock
	ids        idgen.Generator
	location   *time.Location
	sessionTTL time.Duration
}

func New(store repository.Store, current clock.Clock, ids idgen.Generator, location *time.Location, sessionTTL time.Duration) (*Service, error) {
	if store == nil || current == nil || ids == nil {
		return nil, errors.New("service dependencies are required")
	}
	if location == nil {
		return nil, errors.New("business timezone is required")
	}
	if sessionTTL <= 0 {
		return nil, errors.New("session TTL must be positive")
	}
	return &Service{store: store, clock: current, ids: ids, location: location, sessionTTL: sessionTTL}, nil
}

func actor(ctx context.Context, roles ...domain.Role) (domain.User, error) {
	user, ok := requestctx.Actor(ctx)
	if !ok || user.ID == "" || !user.Active {
		return domain.User{}, domain.ErrUnauthorized
	}
	if len(roles) == 0 {
		return user, nil
	}
	for _, role := range roles {
		if user.Role == role {
			return user, nil
		}
	}
	return domain.User{}, fmt.Errorf("role %s: %w", user.Role, domain.ErrForbidden)
}

func (s *Service) audit(ctx context.Context, tx repository.Tx, actorID, action, objectType, objectID, result string, details any) error {
	id, err := s.ids.New("aud")
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(details)
	if err != nil {
		return fmt.Errorf("encode audit details: %w", err)
	}
	event := domain.AuditEvent{
		ID: id, ActorID: actorID, Action: action, ObjectType: objectType, ObjectID: objectID,
		Result: result, RequestID: requestctx.RequestID(ctx), DetailsJSON: string(encoded), CreatedAt: s.clock.Now(),
	}
	if event.RequestID == "" {
		event.RequestID = "internal"
	}
	if _, err := tx.AppendAuditEvent(ctx, event); err != nil {
		return fmt.Errorf("append audit event: %w", err)
	}
	return nil
}

func (s *Service) enqueue(ctx context.Context, tx repository.Tx, kind, aggregateID string, payload any) error {
	id, err := s.ids.New("job")
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode job payload: %w", err)
	}
	now := s.clock.Now()
	return tx.EnqueueJob(ctx, domain.OutboxJob{
		ID: id, Kind: kind, AggregateID: aggregateID, PayloadJSON: string(encoded), State: domain.JobPending,
		AvailableAt: now, CreatedAt: now, UpdatedAt: now,
	})
}

func requireKey(key string) error {
	key = strings.TrimSpace(key)
	if len(key) < 8 || len(key) > 128 {
		return domain.FieldError{Field: "Idempotency-Key", Problem: "must contain 8 to 128 characters"}
	}
	return nil
}
