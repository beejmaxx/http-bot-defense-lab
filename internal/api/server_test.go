package api

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	clockpkg "github.com/beejmaxx/http-bot-defense-lab/internal/clock"
	"github.com/beejmaxx/http-bot-defense-lab/internal/events"
	"github.com/beejmaxx/http-bot-defense-lab/internal/policy"
)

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
