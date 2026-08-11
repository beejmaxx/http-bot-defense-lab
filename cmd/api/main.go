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
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	recorder, err := events.NewJSONLRecorder(*eventPath)
	if err != nil {
		logger.Error("create event recorder", "error", err)
		os.Exit(1)
	}
	defer recorder.Close()

	registry := metrics.New()
	handler := api.New(api.Options{
		Recorder:       events.NewMultiRecorder(recorder, registry),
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
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("graceful shutdown", "error", err)
		}
	}()

	logger.Info("HTTP API listening", "address", *address, "events", *eventPath)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("serve HTTP API", "error", err)
		os.Exit(1)
	}
}
