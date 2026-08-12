package main

import (
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/beejmaxx/http-bot-defense-lab/internal/policy"
	"github.com/beejmaxx/http-bot-defense-lab/internal/scoring"
)

func main() {
	address := flag.String("address", "127.0.0.1:8090", "loopback listen address")
	policyVersion := flag.String("policy", "v1", "policy version: v1, v3, or v4")
	flag.Parse()

	host, _, err := net.SplitHostPort(*address)
	if err != nil {
		fatal("invalid address", err)
	}
	ip := net.ParseIP(host)
	if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		fatal("refusing non-loopback address", fmt.Errorf("%q is not loopback", host))
	}

	config := policy.DefaultConfig()
	switch *policyVersion {
	case "v1":
	case "v3":
		config = policy.CadenceCandidateConfig()
	case "v4":
		config = policy.CoordinationCandidateConfig()
	default:
		fatal("invalid policy version", fmt.Errorf("%q", *policyVersion))
	}

	server := &http.Server{
		Addr:              *address,
		Handler:           scoring.New(policy.New(config)).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	slog.Info("loopback scorer listening", "address", *address, "policy", config.Version)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fatal("serve scorer", err)
	}
}

func fatal(message string, err error) {
	slog.Error(message, "error", err)
	os.Exit(1)
}
