package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/11DingKing/lushan-visit-pass-go/internal/clock"
	"github.com/11DingKing/lushan-visit-pass-go/internal/config"
	"github.com/11DingKing/lushan-visit-pass-go/internal/domain"
	"github.com/11DingKing/lushan-visit-pass-go/internal/httpapi"
	"github.com/11DingKing/lushan-visit-pass-go/internal/idgen"
	"github.com/11DingKing/lushan-visit-pass-go/internal/observability"
	"github.com/11DingKing/lushan-visit-pass-go/internal/service"
	"github.com/11DingKing/lushan-visit-pass-go/internal/storage/sqlite"
	"github.com/11DingKing/lushan-visit-pass-go/internal/worker"
)

func main() {
	logger := observability.New(os.Stdout, os.Getenv("LUSHAN_LOG_LEVEL"))
	if err := run(logger); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	settings, err := config.Load()
	if err != nil {
		return err
	}
	rootCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	store, err := sqlite.Open(rootCtx, settings.DatabasePath)
	if err != nil {
		return err
	}
	defer store.Close()
	current := clock.Real{}
	if err := store.SeedDevelopment(rootCtx, current.Now(), settings.Timezone); err != nil {
		return err
	}
	ids := idgen.Random{}
	svc, err := service.New(store, current, ids, settings.Timezone, settings.SessionTTL)
	if err != nil {
		return err
	}
	api, err := httpapi.New(svc, store, logger, settings.BodyLimit)
	if err != nil {
		return err
	}
	jobHandler := worker.HandlerFunc(func(ctx context.Context, job domain.OutboxJob) error {
		logger.InfoContext(ctx, "outbox delivered", "kind", job.Kind, "aggregate_id", job.AggregateID, "attempt", job.Attempts)
		return nil
	})
	outbox, err := worker.New(store, current, jobHandler, logger, "server-main", settings.WorkerInterval, settings.WorkerLease)
	if err != nil {
		return err
	}
	workerCtx, cancelWorker := context.WithCancel(rootCtx)
	defer cancelWorker()
	go func() {
		if err := outbox.Run(workerCtx); err != nil && !errors.Is(err, context.Canceled) {
			logger.Error("worker stopped", "error", err)
		}
	}()
	server := &http.Server{Addr: settings.HTTPAddr, Handler: api.Handler(ids), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("server listening", "address", settings.HTTPAddr)
		serverErrors <- server.ListenAndServe()
	}()
	select {
	case <-rootCtx.Done():
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), settings.ShutdownGrace)
	defer cancel()
	cancelWorker()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return err
	}
	return nil
}
