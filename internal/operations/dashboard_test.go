package operations

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDashboardRendersCustomScenario(t *testing.T) {
	dashboard, err := NewDashboard()
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/?daily_accounts=100000&bot_prevalence=2&detector_recall=80&false_positive_rate=.2", nil)
	response := httptest.NewRecorder()
	dashboard.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	for _, expected := range []string{"Anti-Abuse Operations Lab", "100,000", "Custom scenario", "Synthetic scenario"} {
		if !strings.Contains(response.Body.String(), expected) {
			t.Fatalf("response missing %q", expected)
		}
	}
}
