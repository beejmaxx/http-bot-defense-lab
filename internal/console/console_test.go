package console

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/beejmaxx/http-bot-defense-lab/internal/behavior"
	"github.com/beejmaxx/http-bot-defense-lab/internal/events"
)

func TestQueueAndAccountContainEvidenceWithoutTruth(t *testing.T) {
	at := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	requests := []events.Request{{
		AccountID: "account-0001", At: at, Endpoint: "POST /v1/orders", Status: 403,
		Decision: events.Decision{Action: "challenge", Score: 85, Reasons: []string{"ORDER_RATE_EXTREME"}},
	}}
	assessments := []behavior.Assessment{{AccountID: "account-0001", At: at, Score: 30, RequestCount: 50, OrderCount: 50}}
	server, err := New(requests, assessments, nil)
	if err != nil {
		t.Fatal(err)
	}

	queue := httptest.NewRecorder()
	server.Handler().ServeHTTP(queue, httptest.NewRequest(http.MethodGet, "/", nil))
	if queue.Code != http.StatusOK || !strings.Contains(queue.Body.String(), "account-0001") {
		t.Fatalf("unexpected queue response: status=%d body=%s", queue.Code, queue.Body.String())
	}
	for forbidden := range map[string]bool{"fixed-loop-bot": true, "legitimate": true} {
		if strings.Contains(queue.Body.String(), forbidden) {
			t.Fatalf("queue leaked truth value %q", forbidden)
		}
	}

	account := httptest.NewRecorder()
	server.Handler().ServeHTTP(account, httptest.NewRequest(http.MethodGet, "/accounts/account-0001", nil))
	if account.Code != http.StatusOK || !strings.Contains(account.Body.String(), "ORDER_RATE_EXTREME") {
		t.Fatalf("unexpected account response: status=%d body=%s", account.Code, account.Body.String())
	}
}

func TestAnalystActionRequiresNoteAndIsAudited(t *testing.T) {
	requests := []events.Request{{AccountID: "account-0001", At: time.Now(), Decision: events.Decision{Score: 85}}}
	server, err := New(requests, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	missingNote := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/accounts/account-0001/actions", strings.NewReader("action=challenge"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	server.Handler().ServeHTTP(missingNote, request)
	if missingNote.Code != http.StatusBadRequest {
		t.Fatalf("missing-note status = %d, want 400", missingNote.Code)
	}

	recorded := httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodPost, "/accounts/account-0001/actions", strings.NewReader("action=challenge&note=Repeated+machine-rate+orders"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	server.Handler().ServeHTTP(recorded, request)
	if recorded.Code != http.StatusSeeOther {
		t.Fatalf("record status = %d, want 303", recorded.Code)
	}
	if len(server.cases.Actions()) != 1 {
		t.Fatalf("audit actions = %d, want 1", len(server.cases.Actions()))
	}
}
