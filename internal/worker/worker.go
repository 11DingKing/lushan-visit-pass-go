package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"

	"github.com/11DingKing/lushan-visit-pass-go/internal/clock"
	"github.com/11DingKing/lushan-visit-pass-go/internal/domain"
	"github.com/11DingKing/lushan-visit-pass-go/internal/repository"
)

type Handler interface {
	Handle(context.Context, domain.OutboxJob) error
}

type HandlerFunc func(context.Context, domain.OutboxJob) error

func (f HandlerFunc) Handle(ctx context.Context, job domain.OutboxJob) error { return f(ctx, job) }

type PermanentError struct{ Err error }

func (e PermanentError) Error() string { return "permanent job failure: " + e.Err.Error() }
func (e PermanentError) Unwrap() error { return e.Err }

type Worker struct {
	store       repository.Store
	clock       clock.Clock
	handler     Handler
	logger      *slog.Logger
	owner       string
	interval    time.Duration
	lease       time.Duration
	maxAttempts int
}

func New(store repository.Store, current clock.Clock, handler Handler, logger *slog.Logger, owner string, interval, lease time.Duration) (*Worker, error) {
	if store == nil || current == nil || handler == nil || logger == nil {
		return nil, errors.New("worker dependencies are required")
	}
	if owner == "" || interval <= 0 || lease <= interval {
		return nil, errors.New("worker owner and valid timing are required")
	}
	return &Worker{store: store, clock: current, handler: handler, logger: logger, owner: owner, interval: interval, lease: lease, maxAttempts: 5}, nil
}

func (w *Worker) Run(ctx context.Context) error {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		if err := w.RunOnce(ctx); err != nil && !errors.Is(err, context.Canceled) {
			w.logger.ErrorContext(ctx, "outbox iteration failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (w *Worker) RunOnce(ctx context.Context) error {
	jobs, err := w.store.ClaimJobs(ctx, w.owner, w.clock.Now(), w.lease, 20)
	if err != nil {
		return fmt.Errorf("claim outbox jobs: %w", err)
	}
	var failures []error
	for _, job := range jobs {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(failures, err)...)
		}
		err := w.handler.Handle(ctx, job)
		if err == nil {
			if completeErr := w.store.CompleteJob(ctx, job.ID, w.owner, w.clock.Now()); completeErr != nil {
				failures = append(failures, completeErr)
			}
			continue
		}
		var permanent PermanentError
		isPermanent := errors.As(err, &permanent) || job.Attempts >= w.maxAttempts
		backoff := time.Duration(math.Pow(2, float64(max(job.Attempts-1, 0)))) * time.Second
		if retryErr := w.store.RetryJob(ctx, job.ID, w.owner, err.Error(), w.clock.Now().Add(backoff), w.clock.Now(), isPermanent); retryErr != nil {
			failures = append(failures, errors.Join(err, retryErr))
		}
	}
	return errors.Join(failures...)
}
