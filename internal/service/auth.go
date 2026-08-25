package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/11DingKing/lushan-visit-pass-go/internal/auth"
	"github.com/11DingKing/lushan-visit-pass-go/internal/domain"
	"github.com/11DingKing/lushan-visit-pass-go/internal/repository"
)

type LoginResult struct {
	Token     string      `json:"token"`
	ExpiresAt string      `json:"expires_at"`
	User      domain.User `json:"user"`
}

func (s *Service) Login(ctx context.Context, email, password string) (LoginResult, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || password == "" {
		return LoginResult{}, domain.FieldError{Field: "credentials", Problem: "email and password are required"}
	}
	user, err := s.store.UserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return LoginResult{}, domain.ErrUnauthorized
		}
		return LoginResult{}, fmt.Errorf("load login user: %w", err)
	}
	if !user.Active || auth.VerifyPassword(user.PasswordHash, password) != nil {
		return LoginResult{}, domain.ErrUnauthorized
	}
	plain, hash, err := auth.NewToken()
	if err != nil {
		return LoginResult{}, err
	}
	now := s.clock.Now()
	expires := now.Add(s.sessionTTL)
	err = s.store.WithinTx(ctx, func(tx repository.Tx) error {
		if err := tx.CreateSession(ctx, domain.Session{TokenHash: hash, UserID: user.ID, ExpiresAt: expires, CreatedAt: now, LastSeenAt: now}); err != nil {
			return err
		}
		return s.audit(ctx, tx, user.ID, "session.login", "session", hash[:12], "success", map[string]any{"role": user.Role, "expires_at": expires})
	})
	if err != nil {
		return LoginResult{}, fmt.Errorf("create login session: %w", err)
	}
	return LoginResult{Token: plain, ExpiresAt: expires.UTC().Format("2006-01-02T15:04:05.999999999Z07:00"), User: user}, nil
}

func (s *Service) Authenticate(ctx context.Context, token string) (domain.User, error) {
	if token == "" {
		return domain.User{}, domain.ErrUnauthorized
	}
	hash := auth.HashToken(token)
	session, err := s.store.SessionByHash(ctx, hash)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.User{}, domain.ErrUnauthorized
		}
		return domain.User{}, fmt.Errorf("load session: %w", err)
	}
	now := s.clock.Now()
	if !session.ValidAt(now) {
		return domain.User{}, domain.ErrUnauthorized
	}
	user, err := s.store.UserByID(ctx, session.UserID)
	if err != nil || !user.Active {
		if err == nil || errors.Is(err, domain.ErrNotFound) {
			return domain.User{}, domain.ErrUnauthorized
		}
		return domain.User{}, fmt.Errorf("load session user: %w", err)
	}
	if now.Sub(session.LastSeenAt) >= 5*time.Minute {
		if err := s.store.TouchSession(ctx, hash, now); err != nil {
			return domain.User{}, fmt.Errorf("touch session: %w", err)
		}
	}
	return user, nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	user, err := actor(ctx)
	if err != nil {
		return err
	}
	hash := auth.HashToken(token)
	return s.store.WithinTx(ctx, func(tx repository.Tx) error {
		session, err := tx.SessionByHash(ctx, hash)
		if err != nil {
			return err
		}
		if session.UserID != user.ID {
			return domain.ErrForbidden
		}
		if session.RevokedAt != nil {
			return nil
		}
		if err := tx.RevokeSession(ctx, hash, s.clock.Now()); err != nil {
			return err
		}
		return s.audit(ctx, tx, user.ID, "session.logout", "session", hash[:12], "success", map[string]any{})
	})
}
