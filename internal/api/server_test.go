package api

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	clockpkg "github.com/beejmaxx/http-bot-defense-lab/internal/clock"
	"github.com/beejmaxx/http-bot-defense-lab/internal/events"
	"github.com/beejmaxx/http-bot-defense-lab/internal/policy"
)

type errorRecorder struct {
	err error
}

func (r errorRecorder) Record(events.Request) error { return r.err }

func TestMissingIdentityIsAuditedAndDenied(t *testing.T) {
	recorder := &events.MemoryRecorder{}
	server := New(Options{Recorder: recorder})
	request := httptest.NewRequest(http.MethodGet, "/v1/market/items", nil)
	response := httptest.NewRecorder()

	server.Handler().ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
	recorded := recorder.Events()
	if len(recorded) != 1 || recorded[0].Decision.Action != "deny" {
		t.Fatalf("unexpected audit events: %+v", recorded)
	}
}

func TestCreateAndListOrder(t *testing.T) {
	recorder := &events.MemoryRecorder{}
	server := New(Options{Recorder: recorder})

	create := authorizedRequest(http.MethodPost, "/v1/orders", []byte(`{
		"item_id":"item-curveball","side":"buy","price":120,"quantity":1
	}`))
	createResponse := httptest.NewRecorder()
	server.Handler().ServeHTTP(createResponse, create)
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body=%s", createResponse.Code, createResponse.Body.String())
	}

	list := authorizedRequest(http.MethodGet, "/v1/orders", nil)
	listResponse := httptest.NewRecorder()
	server.Handler().ServeHTTP(listResponse, list)
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d, body=%s", listResponse.Code, listResponse.Body.String())
	}
	if !bytes.Contains(listResponse.Body.Bytes(), []byte("order-00000001")) {
		t.Fatalf("order missing from body: %s", listResponse.Body.String())
	}
	if len(recorder.Events()) != 2 {
		t.Fatalf("recorded %d events, want 2", len(recorder.Events()))
	}
}

func TestFixedLoopTrafficIsEventuallyChallenged(t *testing.T) {
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	manualClock := clockpkg.NewManual(start)
	recorder := &events.MemoryRecorder{}
	server := New(Options{Clock: manualClock, Recorder: recorder})
	challenged := false
	for i := range 30 {
		manualClock.Set(start.Add(time.Duration(i) * 500 * time.Millisecond))
		request := authorizedRequest(http.MethodPost, "/v1/orders", []byte(`{
			"item_id":"item-curveball","side":"buy","price":120,"quantity":1
		}`))
		response := httptest.NewRecorder()
		server.Handler().ServeHTTP(response, request)
		if response.Header().Get("X-Policy-Action") == "challenge" {
			challenged = true
		}
	}
	if !challenged {
		t.Fatal("fixed-loop traffic was never challenged")
	}
}

func TestShadowDecisionIsAuditedButNotEnforced(t *testing.T) {
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	manualClock := clockpkg.NewManual(start)
	recorder := &events.MemoryRecorder{}
	server := New(Options{
		Clock: manualClock, Recorder: recorder,
		Policy: policy.New(policy.DefaultConfig()), ShadowPolicy: policy.New(policy.CandidateConfig()),
	})
	for i := range 22 {
		manualClock.Set(start.Add(time.Duration(i) * 300 * time.Millisecond))
		response := httptest.NewRecorder()
		server.Handler().ServeHTTP(response, authorizedRequest(http.MethodGet, "/v1/market/items", nil))
		if response.Code != http.StatusOK || response.Header().Get("X-Policy-Action") != "allow" {
			t.Fatalf("baseline response was changed by shadow at request %d: status=%d action=%q", i, response.Code, response.Header().Get("X-Policy-Action"))
		}
	}
	last := recorder.Events()[21]
	if last.Decision.Version != "policy-v1" || last.ShadowDecision == nil || last.ShadowDecision.Version != "policy-v2" {
		t.Fatalf("versioned decisions not recorded: %+v", last)
	}
	if last.ShadowDecision.Action == last.Decision.Action {
		t.Fatalf("test did not produce a policy disagreement: %+v", last)
	}
}

func TestMarketplaceMetadataFeedsCoordinationShadowWithoutChangingBodyHandling(t *testing.T) {
	recorder := &events.MemoryRecorder{}
	server := New(Options{
		Recorder:     recorder,
		Policy:       policy.New(policy.DefaultConfig()),
		ShadowPolicy: policy.New(policy.CoordinationCandidateConfig()),
	})
	for index := range 4 {
		request := authorizedRequest(http.MethodPost, "/v1/orders", []byte(`{
			"item_id":"item-curveball","side":"buy","price":120,"quantity":1
		}`))
		request.Header.Set("X-Account-ID", fmt.Sprintf("account-%d", index))
		request.Header.Set("X-Session-ID", fmt.Sprintf("session-%d", index))
		response := httptest.NewRecorder()
		server.Handler().ServeHTTP(response, request)
		if response.Code != http.StatusCreated {
			t.Fatalf("request %d status=%d body=%s", index, response.Code, response.Body.String())
		}
	}
	last := recorder.Events()[3]
	if last.ShadowDecision == nil || last.ShadowDecision.Action != "deny" ||
		!slices.Contains(last.ShadowDecision.Reasons, policy.ReasonTargetSynchronization) {
		t.Fatalf("market target metadata did not reach coordination shadow: %+v", last)
	}
	if last.TargetID != "item-curveball" || last.Side != "buy" {
		t.Fatalf("coordination inputs missing from audit evidence: %+v", last)
	}
}

func TestRejectedOrderDoesNotContributeCoordinationEvidence(t *testing.T) {
	recorder := &events.MemoryRecorder{}
	server := New(Options{
		Recorder:     recorder,
		Policy:       policy.New(policy.DefaultConfig()),
		ShadowPolicy: policy.New(policy.CoordinationCandidateConfig()),
	})
	for index := range 4 {
		body := []byte(`{"item_id":"item-curveball","side":"buy","price":120,"quantity":1}`)
		if index == 0 {
			body = []byte(`{"item_id":"item-curveball","side":"buy","price":120,"quantity":0}`)
		}
		request := authorizedRequest(http.MethodPost, "/v1/orders", body)
		request.Header.Set("X-Account-ID", fmt.Sprintf("account-%d", index))
		request.Header.Set("X-Session-ID", fmt.Sprintf("session-%d", index))
		server.Handler().ServeHTTP(httptest.NewRecorder(), request)
	}
	for _, event := range recorder.Events() {
		if event.ShadowDecision != nil && slices.Contains(
			event.ShadowDecision.Reasons, policy.ReasonTargetSynchronization,
		) {
			t.Fatalf("rejected order poisoned coordination evidence: %+v", event)
		}
	}
}

func TestUnknownPathsUseBoundedMetricEndpoint(t *testing.T) {
	recorder := &events.MemoryRecorder{}
	server := New(Options{Recorder: recorder})
	for index := range 100 {
		request := authorizedRequest(http.MethodGet, fmt.Sprintf("/unknown/%d", index), nil)
		server.Handler().ServeHTTP(httptest.NewRecorder(), request)
	}
	for _, event := range recorder.Events() {
		if event.Endpoint != "OTHER" {
			t.Fatalf("unbounded endpoint label: %q", event.Endpoint)
		}
	}
}

func TestRecorderOverloadFailsOpenWithoutPerRequestLog(t *testing.T) {
	var logs bytes.Buffer
	server := New(Options{
		Recorder: errorRecorder{err: events.ErrRecorderQueueFull},
		Logger:   slog.New(slog.NewTextHandler(&logs, nil)),
	})
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(
		response,
		authorizedRequest(http.MethodGet, "/v1/market/items", nil),
	)

	if response.Code != http.StatusOK || response.Header().Get("X-Policy-Action") != "allow" {
		t.Fatalf("overload changed response: status=%d action=%q", response.Code, response.Header().Get("X-Policy-Action"))
	}
	if logs.Len() != 0 {
		t.Fatalf("expected overflow to use counters, got log: %s", logs.String())
	}
}

func TestUnexpectedRecorderFailureFailsOpenAndLogs(t *testing.T) {
	var logs bytes.Buffer
	wantErr := errors.New("synthetic recorder failure")
	server := New(Options{
		Recorder: errorRecorder{err: wantErr},
		Logger:   slog.New(slog.NewTextHandler(&logs, nil)),
	})
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(
		response,
		authorizedRequest(http.MethodGet, "/v1/market/items", nil),
	)

	if response.Code != http.StatusOK {
		t.Fatalf("recorder failure changed status: %d", response.Code)
	}
	if !bytes.Contains(logs.Bytes(), []byte(wantErr.Error())) {
		t.Fatalf("unexpected recorder failure was not logged: %s", logs.String())
	}
}

func TestJoinedUnexpectedRecorderFailureIsNotHiddenByOverload(t *testing.T) {
	var logs bytes.Buffer
	wantErr := errors.New("synthetic registry failure")
	server := New(Options{
		Recorder: errorRecorder{err: errors.Join(events.ErrRecorderQueueFull, wantErr)},
		Logger:   slog.New(slog.NewTextHandler(&logs, nil)),
	})
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(
		response,
		authorizedRequest(http.MethodGet, "/v1/market/items", nil),
	)

	if response.Code != http.StatusOK {
		t.Fatalf("joined recorder failure changed status: %d", response.Code)
	}
	if !bytes.Contains(logs.Bytes(), []byte(wantErr.Error())) {
		t.Fatalf("unexpected joined failure was not logged: %s", logs.String())
	}
}

func TestDefaultRecorderIsBoundedDiscard(t *testing.T) {
	server := New(Options{})
	if _, ok := server.recorder.(events.DiscardRecorder); !ok {
		t.Fatalf("default recorder = %T, want events.DiscardRecorder", server.recorder)
	}
}

func authorizedRequest(method, target string, body []byte) *http.Request {
	request := httptest.NewRequest(method, target, bytes.NewReader(body))
	request.Header.Set("X-Account-ID", "account-test")
	request.Header.Set("X-Session-ID", "session-test")
	request.Header.Set("X-Device-ID", "device-test")
	request.Header.Set("X-Network-ID", "network-test")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	return request
}
