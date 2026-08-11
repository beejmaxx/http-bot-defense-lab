package behavior

import (
	"slices"
	"testing"
	"time"

	"github.com/beejmaxx/http-bot-defense-lab/internal/events"
)

func TestLongOrderDominantAccountIsFlagged(t *testing.T) {
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	var requests []events.Request
	for i := range 70 {
		requests = append(requests, events.Request{
			AccountID: "humanized-bot",
			At:        start.Add(time.Duration(i) * 30 * time.Second),
			Endpoint:  "POST /v1/orders",
			DeviceID:  "device-one",
			NetworkID: "network-one",
		})
	}
	assessment := Analyze(requests, DefaultConfig())[0]
	if assessment.Score < 60 {
		t.Fatalf("score = %d, want >= 60: %+v", assessment.Score, assessment)
	}
	for _, reason := range []string{ReasonOrderActionDominance, ReasonLongActiveSession} {
		if !slices.Contains(assessment.Reasons, reason) {
			t.Errorf("missing reason %q in %v", reason, assessment.Reasons)
		}
	}
}

func TestSharedNetworkAloneDoesNotScore(t *testing.T) {
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	requests := []events.Request{
		{AccountID: "family-a", At: start, Endpoint: "GET /v1/market/items", NetworkID: "home"},
		{AccountID: "family-b", At: start.Add(3 * time.Minute), Endpoint: "GET /v1/market/items", NetworkID: "home"},
		{AccountID: "family-c", At: start.Add(8 * time.Minute), Endpoint: "GET /v1/market/items", NetworkID: "home"},
	}
	for _, assessment := range Analyze(requests, DefaultConfig()) {
		if assessment.Score != 0 {
			t.Fatalf("shared network produced score: %+v", assessment)
		}
	}
}

func TestSynchronizedOrderAccountsAreCorrelated(t *testing.T) {
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	var requests []events.Request
	for i := range 30 {
		at := start.Add(time.Duration(i) * 20 * time.Second)
		for accountIndex, accountID := range []string{"coord-a", "coord-b", "coord-c"} {
			requests = append(requests, events.Request{
				AccountID: accountID,
				At:        at.Add(time.Duration(accountIndex) * 50 * time.Millisecond),
				Endpoint:  "POST /v1/orders",
				DeviceID:  "device-" + accountID,
				NetworkID: "shared-network",
			})
		}
	}
	for _, assessment := range Analyze(requests, DefaultConfig()) {
		if assessment.Score < 60 || !slices.Contains(assessment.Reasons, ReasonCoordinatedActions) {
			t.Fatalf("coordinated account not detected: %+v", assessment)
		}
	}
}
