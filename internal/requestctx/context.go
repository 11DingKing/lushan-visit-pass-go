package requestctx

import (
	"context"

	"github.com/11DingKing/lushan-visit-pass-go/internal/domain"
)

type key int

const (
	requestIDKey key = iota
	actorKey
)

func WithRequestID(ctx context.Context, requestID string) context.Context {
	return context.WithValue(ctx, requestIDKey, requestID)
}

func RequestID(ctx context.Context) string {
	value, _ := ctx.Value(requestIDKey).(string)
	return value
}

func WithActor(ctx context.Context, actor domain.User) context.Context {
	return context.WithValue(ctx, actorKey, actor)
}

func Actor(ctx context.Context) (domain.User, bool) {
	actor, ok := ctx.Value(actorKey).(domain.User)
	return actor, ok
}
