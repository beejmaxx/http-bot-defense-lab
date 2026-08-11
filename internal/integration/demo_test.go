package integration

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/beejmaxx/http-bot-defense-lab/internal/api"
	"github.com/beejmaxx/http-bot-defense-lab/internal/behavior"
	clockpkg "github.com/beejmaxx/http-bot-defense-lab/internal/clock"
	"github.com/beejmaxx/http-bot-defense-lab/internal/evaluation"
	"github.com/beejmaxx/http-bot-defense-lab/internal/events"
	"github.com/beejmaxx/http-bot-defense-lab/internal/simulator"
)

func TestLayeredDetectionAcceptanceGate(t *testing.T) {
	scenario := simulator.DemoScenario(42, simulator.DefaultDemoOptions())
	manualClock := clockpkg.NewManual(scenario.Start)
	recorder := &events.MemoryRecorder{}
	service := api.New(api.Options{Clock: manualClock, Recorder: recorder})
	server := httptest.NewServer(service.Handler())
	defer server.Close()
	runner := simulator.Runner{BaseURL: server.URL, Client: server.Client(), Clock: manualClock}
	if _, err := runner.Run(context.Background(), scenario); err != nil {
		t.Fatal(err)
	}

	requests := recorder.Events()
	baseline := evaluation.Evaluate(requests, scenario.Truth, 60)
	if baseline.FalseNegative == 0 {
		t.Fatal("request-time baseline should expose its intended blind spots")
	}
	assessments := behavior.Analyze(requests, behavior.DefaultConfig())
	combined := evaluation.EvaluateWithScores(requests, scenario.Truth, 60, behavior.SupplementalScores(assessments))
	if combined.FalsePositive != 0 || combined.FalseNegative != 0 {
		t.Fatalf("layered acceptance gate failed: FP=%d FN=%d", combined.FalsePositive, combined.FalseNegative)
	}
}
