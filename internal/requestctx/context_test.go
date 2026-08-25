package requestctx

import (
	"context"
	"testing"

	"github.com/11DingKing/lushan-visit-pass-go/internal/domain"
)

func TestRequestAndActorContext(t *testing.T) {
	base := context.Background()
	if RequestID(base) != "" {
		t.Fatal("empty context has request ID")
	}
	if _, ok := Actor(base); ok {
		t.Fatal("empty context has actor")
	}
	withRequest := WithRequestID(base, "req-123")
	if RequestID(withRequest) != "req-123" {
		t.Fatalf("request ID = %q", RequestID(withRequest))
	}
	user := domain.User{ID: "user-1", Role: domain.RoleVisitor, Active: true}
	complete := WithActor(withRequest, user)
	actor, ok := Actor(complete)
	if !ok || actor.ID != user.ID || actor.Role != user.Role {
		t.Fatalf("actor = %+v, ok=%v", actor, ok)
	}
	if RequestID(complete) != "req-123" {
		t.Fatal("adding actor discarded request ID")
	}
}
