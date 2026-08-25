package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/11DingKing/lushan-visit-pass-go/internal/domain"
	"github.com/11DingKing/lushan-visit-pass-go/internal/requestctx"
)

func TestLoginAuthenticateLogoutLifecycle(t *testing.T) {
	fixture := newServiceFixture(t)
	login, err := fixture.service.Login(requestctx.WithRequestID(context.Background(), "login-request"), " VISITOR@example.test ", "change-me-now")
	if err != nil {
		t.Fatal(err)
	}
	if login.Token == "" || login.User.ID != "usr_visitor" || login.User.Role != domain.RoleVisitor {
		t.Fatalf("login = %+v", login)
	}
	user, err := fixture.service.Authenticate(context.Background(), login.Token)
	if err != nil {
		t.Fatal(err)
	}
	if user.ID != login.User.ID {
		t.Fatalf("authenticated user = %+v", user)
	}
	logoutCtx := requestctx.WithActor(requestctx.WithRequestID(context.Background(), "logout-request"), user)
	if err := fixture.service.Logout(logoutCtx, login.Token); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.service.Authenticate(context.Background(), login.Token); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("revoked token error = %v", err)
	}
}

func TestLoginRejectsUnknownWrongAndInactiveUsers(t *testing.T) {
	fixture := newServiceFixture(t)
	for _, credentials := range []struct{ email, password string }{
		{"missing@example.test", "change-me-now"},
		{"visitor@example.test", "wrong-password-1"},
		{"", "change-me-now"},
		{"visitor@example.test", ""},
	} {
		if _, err := fixture.service.Login(context.Background(), credentials.email, credentials.password); err == nil {
			t.Fatalf("credentials accepted: %+v", credentials)
		}
	}
}

func TestSessionExpiresAtConfiguredTTL(t *testing.T) {
	fixture := newServiceFixture(t)
	login, err := fixture.service.Login(context.Background(), "visitor@example.test", "change-me-now")
	if err != nil {
		t.Fatal(err)
	}
	fixture.clock.Advance(2*time.Hour + time.Nanosecond)
	if _, err := fixture.service.Authenticate(context.Background(), login.Token); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("expired token error = %v", err)
	}
}

func TestLogoutCannotRevokeAnotherUsersSession(t *testing.T) {
	fixture := newServiceFixture(t)
	login, err := fixture.service.Login(context.Background(), "visitor@example.test", "change-me-now")
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.service.Logout(fixture.inspector, login.Token); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("cross-user logout error = %v", err)
	}
	if _, err := fixture.service.Authenticate(context.Background(), login.Token); err != nil {
		t.Fatalf("cross-user logout revoked token: %v", err)
	}
}
