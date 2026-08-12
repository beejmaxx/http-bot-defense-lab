// Package scoring exposes a resettable loopback-only adapter around the online
// policy engine. It is test infrastructure for defensive replay, not a public
// production API.
package scoring

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/beejmaxx/http-bot-defense-lab/internal/policy"
)

const maxBody = 16 << 10

type Server struct {
	engine  *policy.Engine
	handler http.Handler
}

type statsResponse struct {
	Policy policy.ConfigSnapshot `json:"policy"`
	State  policy.Stats          `json:"state"`
}

func New(engine *policy.Engine) *Server {
	if engine == nil {
		engine = policy.New(policy.DefaultConfig())
	}
	server := &Server{engine: engine}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", server.health)
	mux.HandleFunc("GET /stats", server.stats)
	mux.HandleFunc("POST /reset", server.reset)
	mux.HandleFunc("POST /observe", server.observe)
	server.handler = mux
	return server
}

func (s *Server) Handler() http.Handler { return s.handler }

type observeRequest struct {
	ActionID  string  `json:"action_id"`
	At        float64 `json:"at"`
	Endpoint  string  `json:"endpoint"`
	AccountID string  `json:"account_id"`
	SessionID string  `json:"session_id"`
	DeviceID  string  `json:"device_id"`
	NetworkID string  `json:"network_id"`
	Kind      *string `json:"kind"`
	ItemID    string  `json:"item_id"`
	Side      string  `json:"side"`
	Price     int     `json:"price"`
	Quantity  int     `json:"quantity"`
}

type observeResponse struct {
	Decision        string   `json:"decision"`
	Score           int      `json:"score"`
	ReasonCodes     []string `json:"reason_codes"`
	DetectorVersion string   `json:"detector_version"`
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status": "ok", "detector_version": s.engine.Version(),
	})
}

func (s *Server) stats(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, statsResponse{Policy: s.engine.Config(), State: s.engine.Stats()})
}

func (s *Server) reset(w http.ResponseWriter, r *http.Request) {
	if err := decodeJSON(w, r, &struct{}{}); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.engine.Reset()
	writeJSON(w, http.StatusOK, map[string]string{
		"status": "reset", "detector_version": s.engine.Version(),
	})
}

func (s *Server) observe(w http.ResponseWriter, r *http.Request) {
	var input observeRequest
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if input.ActionID == "" || input.AccountID == "" || input.SessionID == "" || input.Endpoint == "" {
		writeError(w, http.StatusBadRequest, "action_id, account_id, session_id, and endpoint are required")
		return
	}
	decision := s.engine.Evaluate(policy.Observation{
		ObservationID: input.ActionID,
		At:            time.Unix(0, int64(input.At*float64(time.Second))).UTC(),
		AccountID:     input.AccountID,
		SessionID:     input.SessionID,
		DeviceID:      input.DeviceID,
		NetworkID:     input.NetworkID,
		Endpoint:      normalizeEndpoint(input.Endpoint),
		TargetID:      input.ItemID,
		Side:          input.Side,
	})
	reasonCodes := append([]string(nil), decision.Reasons...)
	if reasonCodes == nil {
		reasonCodes = []string{}
	}
	writeJSON(w, http.StatusOK, observeResponse{
		Decision:        mapDecision(decision.Action),
		Score:           decision.Score,
		ReasonCodes:     reasonCodes,
		DetectorVersion: s.engine.Version(),
	})
}

func normalizeEndpoint(endpoint string) string {
	switch endpoint {
	case "POST /v1/orders/buy", "POST /v1/orders/sell":
		return "POST /v1/orders"
	case "POST /v1/orders/cancel":
		return "POST /v1/orders/{orderID}/cancel"
	case "GET /v1/market/price":
		return "GET /v1/market/items"
	case "GET /v1/account/inventory":
		return "GET /v1/account"
	default:
		return endpoint
	}
}

func mapDecision(action policy.Action) string {
	switch action {
	case policy.Observe:
		return "observe"
	case policy.Throttle, policy.Challenge:
		return "challenge"
	case policy.Deny:
		return "restrict"
	default:
		return "allow"
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return fmt.Errorf("invalid JSON body: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return errors.New("request body must contain one JSON object")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
