package metrics

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/beejmaxx/http-bot-defense-lab/internal/events"
)

func TestPrometheusOutputUsesNormalizedLabels(t *testing.T) {
	registry := New()
	_ = registry.Record(events.Request{
		Endpoint: "POST /v1/orders", LatencyMicros: 250,
		Decision: events.Decision{Action: "allow"},
	})
	response := httptest.NewRecorder()
	registry.ServeHTTP(response, httptest.NewRequest("GET", "/metrics", nil))
	body := response.Body.String()
	for wanted := range map[string]bool{
		`botdefense_http_requests_total{endpoint="POST /v1/orders"} 1`: true,
		`botdefense_policy_decisions_total{action="allow"} 1`:          true,
		`botdefense_request_latency_microseconds_count 1`:              true,
	} {
		if !strings.Contains(body, wanted) {
			t.Errorf("metrics missing %q:\n%s", wanted, body)
		}
	}
}
