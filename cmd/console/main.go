package main

import (
	"flag"
	"log/slog"
	"net/http"
	"os"

	"github.com/beejmaxx/http-bot-defense-lab/internal/behavior"
	consolepkg "github.com/beejmaxx/http-bot-defense-lab/internal/console"
	"github.com/beejmaxx/http-bot-defense-lab/internal/events"
)

func main() {
	address := flag.String("address", "127.0.0.1:8081", "console listen address")
	eventPath := flag.String("events", "artifacts/demo/requests.jsonl", "request-event JSONL path")
	assessmentPath := flag.String("assessments", "artifacts/demo/assessments.jsonl", "assessment JSONL path")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	requestFile, err := os.Open(*eventPath)
	if err != nil {
		logger.Error("open request events; run `go run ./cmd/demo` first", "error", err)
		os.Exit(1)
	}
	defer requestFile.Close()
	requests, err := events.ReadRequests(requestFile)
	if err != nil {
		logger.Error("read request events", "error", err)
		os.Exit(1)
	}
	assessmentFile, err := os.Open(*assessmentPath)
	if err != nil {
		logger.Error("open assessments; run `go run ./cmd/demo` first", "error", err)
		os.Exit(1)
	}
	defer assessmentFile.Close()
	assessments, err := behavior.ReadAssessments(assessmentFile)
	if err != nil {
		logger.Error("read assessments", "error", err)
		os.Exit(1)
	}

	console, err := consolepkg.New(requests, assessments, nil)
	if err != nil {
		logger.Error("create console", "error", err)
		os.Exit(1)
	}
	logger.Info("investigation console listening", "address", *address, "accounts", len(assessments))
	if err := http.ListenAndServe(*address, console.Handler()); err != nil {
		logger.Error("serve investigation console", "error", err)
		os.Exit(1)
	}
}
