package scoring

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/beejmaxx/http-bot-defense-lab/internal/policy"
)

func TestRedQueenContractDetectsFixedLoopAndResets(t *testing.T) {
	engine := policy.New(policy.DefaultConfig())
	server := New(engine)
	var last observeResponse
	for index := range 30 {
		payload := map[string]any{
			"action_id":  fmt.Sprintf("action-%d", index),
			"at":         float64(index) * 0.5,
			"endpoint":   "POST /v1/orders/buy",
			"account_id": "account-1",
			"session_id": "session-1",
			"device_id":  "device-1",
			"network_id": "network-1",
			"kind":       "create_buy",
			"item_id":    "item-1",
			"side":       "buy",
			"price":      100,
			"quantity":   1,
		}
		last = observe(t, server, payload)
	}
	if last.Decision != "challenge" || last.Score < 80 || last.DetectorVersion != "policy-v1" {
		t.Fatalf("unexpected final response: %+v", last)
	}

	reset := httptest.NewRequest(http.MethodPost, "/reset", bytes.NewReader([]byte(`{}`)))
	reset.Header.Set("Content-Type", "application/json")
	resetResponse := httptest.NewRecorder()
	server.Handler().ServeHTTP(resetResponse, reset)
	if resetResponse.Code != http.StatusOK || engine.Stats().ActiveAccounts != 0 {
		t.Fatalf("reset failed: status=%d stats=%+v", resetResponse.Code, engine.Stats())
	}
}

func TestDuplicateActionIDIsIdempotent(t *testing.T) {
	engine := policy.New(policy.DefaultConfig())
	server := New(engine)
	payload := map[string]any{
		"action_id": "same", "at": 1.0, "endpoint": "GET /v1/market/items",
		"account_id": "account", "session_id": "session",
	}
	first := observe(t, server, payload)
	second := observe(t, server, payload)
	if first.Decision != second.Decision || first.Score != second.Score {
		t.Fatalf("duplicate response changed: first=%+v second=%+v", first, second)
	}
	stats := engine.Stats()
	if stats.ActiveSamples != 1 || stats.DuplicateObservations != 1 {
		t.Fatalf("duplicate changed state: %+v", stats)
	}
}

func TestAllowResponseUsesEmptyReasonArray(t *testing.T) {
	result := observe(t, New(policy.New(policy.DefaultConfig())), map[string]any{
		"action_id": "allow", "at": 1.0, "endpoint": "GET /v1/market/items",
		"account_id": "account", "session_id": "session",
	})
	if result.ReasonCodes == nil || len(result.ReasonCodes) != 0 {
		t.Fatalf("reason_codes must be an empty array: %+v", result)
	}
}

func TestMalformedObservationIsRejected(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/observe", bytes.NewReader([]byte(`{"action_id":"x"}`)))
	response := httptest.NewRecorder()
	New(nil).Handler().ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400", response.Code)
	}
}

func TestCoordinationCandidateClosesFrozenV1Evasion(t *testing.T) {
	body, err := os.ReadFile("testdata/go-policy-v1-evasion.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Expected struct {
			Detected       bool `json:"detected"`
			RealizedProfit int  `json:"realized_profit"`
			MaxScore       int  `json:"max_score"`
		} `json:"expected"`
		Actions []observeRequest `json:"actions"`
	}
	if err := json.Unmarshal(body, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Expected.Detected || fixture.Expected.RealizedProfit != 2819 ||
		fixture.Expected.MaxScore != 0 || len(fixture.Actions) != 94 {
		t.Fatalf("frozen v1 failure contract changed: %+v actions=%d", fixture.Expected, len(fixture.Actions))
	}

	server := New(policy.New(policy.CoordinationCandidateConfig()))
	detected := false
	maxScore := 0
	for _, action := range fixture.Actions {
		result := observe(t, server, map[string]any{
			"action_id": action.ActionID, "at": action.At, "endpoint": action.Endpoint,
			"account_id": action.AccountID, "session_id": action.SessionID,
			"device_id": action.DeviceID, "network_id": action.NetworkID,
			"kind": action.Kind, "item_id": action.ItemID, "side": action.Side,
			"price": action.Price, "quantity": action.Quantity,
		})
		if result.Decision == "challenge" || result.Decision == "restrict" {
			detected = true
		}
		if result.Score > maxScore {
			maxScore = result.Score
		}
	}
	if !detected || maxScore != 100 {
		t.Fatalf("v4 no longer closes frozen v1 evasion: detected=%v max_score=%d", detected, maxScore)
	}
}

func observe(t *testing.T, server *Server, payload map[string]any) observeResponse {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/observe", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("observe status=%d body=%s", response.Code, response.Body.String())
	}
	var result observeResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}
