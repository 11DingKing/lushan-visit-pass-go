package worker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/11DingKing/lushan-visit-pass-go/internal/clock"
	"github.com/11DingKing/lushan-visit-pass-go/internal/domain"
	"github.com/11DingKing/lushan-visit-pass-go/internal/observability"
	"github.com/11DingKing/lushan-visit-pass-go/internal/repository"
	"github.com/11DingKing/lushan-visit-pass-go/internal/storage/sqlite"
)

type workerFixture struct {
	store *sqlite.DB
	clock *clock.Fake
}

func newWorkerFixture(t *testing.T) workerFixture {
	t.Helper()
	store, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "worker.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return workerFixture{store: store, clock: clock.NewFake(time.Date(2026, 8, 25, 10, 0, 0, 0, time.UTC))}
}

func (f workerFixture) enqueue(t *testing.T, id string) {
	t.Helper()
	now := f.clock.Now()
	if err := f.store.EnqueueJob(context.Background(), domain.OutboxJob{ID: id, Kind: "test.event", AggregateID: "aggregate-" + id, PayloadJSON: `{}`, State: domain.JobPending, AvailableAt: now, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
}

func newWorker(t *testing.T, fixture workerFixture, handler Handler) *Worker {
	t.Helper()
	worker, err := New(fixture.store, fixture.clock, handler, observability.New(io.Discard, "debug"), "worker-test", time.Second, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	return worker
}

func TestRunOnceCompletesClaimedJob(t *testing.T) {
	fixture := newWorkerFixture(t)
	fixture.enqueue(t, "job-1")
	var handled []domain.OutboxJob
	worker := newWorker(t, fixture, HandlerFunc(func(_ context.Context, job domain.OutboxJob) error { handled = append(handled, job); return nil }))
	if err := worker.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(handled) != 1 || handled[0].ID != "job-1" || handled[0].Attempts != 1 || handled[0].LeaseOwner != "worker-test" {
		t.Fatalf("handled = %+v", handled)
	}
	if err := worker.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(handled) != 1 {
		t.Fatalf("completed job ran again: %+v", handled)
	}
}

func TestRunOnceRetriesWithBackoffThenCompletes(t *testing.T) {
	fixture := newWorkerFixture(t)
	fixture.enqueue(t, "job-retry")
	calls := 0
	worker := newWorker(t, fixture, HandlerFunc(func(_ context.Context, job domain.OutboxJob) error {
		calls++
		if calls == 1 {
			return errors.New("temporary downstream outage")
		}
		return nil
	}))
	if err := worker.RunOnce(context.Background()); err != nil {
		t.Fatalf("retry scheduling: %v", err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d", calls)
	}
	if err := worker.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatal("job ignored backoff")
	}
	fixture.clock.Advance(time.Second)
	if err := worker.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("calls after backoff = %d", calls)
	}
	if err := worker.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatal("completed retry ran again")
	}
}

func TestPermanentFailureIsNotRetried(t *testing.T) {
	fixture := newWorkerFixture(t)
	fixture.enqueue(t, "job-permanent")
	calls := 0
	worker := newWorker(t, fixture, HandlerFunc(func(context.Context, domain.OutboxJob) error {
		calls++
		return PermanentError{Err: errors.New("invalid payload")}
	}))
	if err := worker.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	fixture.clock.Advance(24 * time.Hour)
	if err := worker.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("permanent job calls = %d", calls)
	}
}

func TestStaleLeaseIsRecoveredByAnotherOwner(t *testing.T) {
	fixture := newWorkerFixture(t)
	fixture.enqueue(t, "job-stale")
	claimed, err := fixture.store.ClaimJobs(context.Background(), "dead-worker", fixture.clock.Now(), 5*time.Second, 1)
	if err != nil || len(claimed) != 1 {
		t.Fatalf("initial claim = %+v err=%v", claimed, err)
	}
	calls := 0
	worker := newWorker(t, fixture, HandlerFunc(func(context.Context, domain.OutboxJob) error { calls++; return nil }))
	if err := worker.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatal("worker stole live lease")
	}
	fixture.clock.Advance(5 * time.Second)
	if err := worker.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("stale lease calls = %d", calls)
	}
}

func TestRunStopsOnCancellation(t *testing.T) {
	fixture := newWorkerFixture(t)
	worker := newWorker(t, fixture, HandlerFunc(func(context.Context, domain.OutboxJob) error { return nil }))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := worker.Run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Run error = %v", err)
	}
}

func TestRunOncePropagatesCancellationToHandler(t *testing.T) {
	fixture := newWorkerFixture(t)
	fixture.enqueue(t, "job-cancel")
	started := make(chan struct{})
	release := make(chan struct{})
	worker := newWorker(t, fixture, HandlerFunc(func(ctx context.Context, _ domain.OutboxJob) error { close(started); <-release; return ctx.Err() }))
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() { result <- worker.RunOnce(ctx) }()
	<-started
	cancel()
	close(release)
	if err := <-result; err == nil {
		t.Fatal("cancelled handler reported success")
	}
}

func TestConcurrentWorkersClaimEachJobOnce(t *testing.T) {
	fixture := newWorkerFixture(t)
	for index := 0; index < 20; index++ {
		fixture.enqueue(t, fmt.Sprintf("job-%02d", index))
	}
	var mu sync.Mutex
	seen := make(map[string]int)
	handler := HandlerFunc(func(_ context.Context, job domain.OutboxJob) error {
		mu.Lock()
		seen[job.ID]++
		mu.Unlock()
		return nil
	})
	workerA, err := New(fixture.store, fixture.clock, handler, observability.New(io.Discard, "info"), "worker-a", time.Second, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	workerB, err := New(fixture.store, fixture.clock, handler, observability.New(io.Discard, "info"), "worker-b", time.Second, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	var wait sync.WaitGroup
	for _, current := range []*Worker{workerA, workerB} {
		wait.Add(1)
		go func(value *Worker) {
			defer wait.Done()
			if err := value.RunOnce(context.Background()); err != nil {
				t.Error(err)
			}
		}(current)
	}
	wait.Wait()
	if len(seen) != 20 {
		t.Fatalf("handled jobs = %d", len(seen))
	}
	for id, count := range seen {
		if count != 1 {
			t.Fatalf("job %s handled %d times", id, count)
		}
	}
}

func TestNewValidatesDependenciesAndTiming(t *testing.T) {
	fixture := newWorkerFixture(t)
	logger := observability.New(io.Discard, "info")
	handler := HandlerFunc(func(context.Context, domain.OutboxJob) error { return nil })
	tests := []struct {
		name            string
		store           repository.Store
		current         clock.Clock
		handler         Handler
		owner           string
		interval, lease time.Duration
	}{
		{"nil store", nil, fixture.clock, handler, "owner", time.Second, 2 * time.Second},
		{"nil clock", fixture.store, nil, handler, "owner", time.Second, 2 * time.Second},
		{"nil handler", fixture.store, fixture.clock, nil, "owner", time.Second, 2 * time.Second},
		{"empty owner", fixture.store, fixture.clock, handler, "", time.Second, 2 * time.Second},
		{"zero interval", fixture.store, fixture.clock, handler, "owner", 0, 2 * time.Second},
		{"short lease", fixture.store, fixture.clock, handler, "owner", 2 * time.Second, time.Second},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := New(test.store, test.current, test.handler, logger, test.owner, test.interval, test.lease); err == nil {
				t.Fatal("invalid worker accepted")
			}
		})
	}
}
