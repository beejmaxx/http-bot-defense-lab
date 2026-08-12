package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/beejmaxx/http-bot-defense-lab/internal/api"
	"github.com/beejmaxx/http-bot-defense-lab/internal/events"
	"github.com/beejmaxx/http-bot-defense-lab/internal/metrics"
)

func main() {
	address := flag.String("address", "127.0.0.1:8080", "HTTP listen address")
	eventPath := flag.String("events", "artifacts/api/requests.jsonl", "request-event JSONL path")
	auditBuffer := flag.Int("audit-buffer", 1024, "maximum audit events buffered before dropping newest")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	recorder, err := events.NewJSONLRecorder(*eventPath)
	if err != nil {
		logger.Error("create event recorder", "error", err)
		os.Exit(1)
	}
	asyncRecorder, err := events.NewAsyncRecorder(recorder, *auditBuffer)
	if err != nil {
		_ = recorder.Close()
		logger.Error("create asynchronous event recorder", "error", err)
		os.Exit(1)
	}

	registry := metrics.NewWithAuditStats(asyncRecorder)
	handler := api.New(api.Options{
		Recorder:       events.NewMultiRecorder(registry, asyncRecorder),
		Logger:         logger,
		MetricsHandler: registry,
	}).Handler()
	server := &http.Server{
		Addr:              *address,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	shutdownDone := make(chan error, 1)
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		shutdownDone <- server.Shutdown(shutdownCtx)
	}()

	logger.Info("HTTP API listening", "address", *address, "events", *eventPath, "audit_buffer", *auditBuffer)
	serveErr := server.ListenAndServe()
	if errors.Is(serveErr, http.ErrServerClosed) && ctx.Err() != nil {
		if err := <-shutdownDone; err != nil {
			logger.Error("graceful shutdown", "error", err)
		}
	}
	auditCtx, cancelAudit := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelAudit()
	if err := asyncRecorder.Shutdown(auditCtx); err != nil {
		logger.Error("shutdown event recorder", "error", err)
	}
	if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		logger.Error("serve HTTP API", "error", serveErr)
		os.Exit(1)
	}
}
