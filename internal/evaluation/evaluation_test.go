package evaluation

import (
	"testing"
	"time"

	"github.com/beejmaxx/http-bot-defense-lab/internal/events"
)

func TestEvaluateConfusionMatrixAndDelay(t *testing.T) {
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	truth := []events.Truth{
		{AccountID: "human", Class: "legitimate", Profile: "casual-human"},
		{AccountID: "bot", Class: "bot", Profile: "fixed-loop-bot"},
	}
	requests := []events.Request{
		{AccountID: "human", At: start, Decision: events.Decision{Score: 0}},
		{AccountID: "bot", At: start, Decision: events.Decision{Score: 0}},
		{AccountID: "bot", At: start.Add(5 * time.Second), Decision: events.Decision{Score: 85}},
	}
	report := Evaluate(requests, truth, 60)
	if report.TruePositive != 1 || report.TrueNegative != 1 || report.FalsePositive != 0 || report.FalseNegative != 0 {
		t.Fatalf("unexpected confusion matrix: %+v", report)
	}
	if report.AverageDetectionDelay != 5*time.Second {
		t.Fatalf("detection delay = %s, want 5s", report.AverageDetectionDelay)
	}
}
