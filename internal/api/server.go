package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	clockpkg "github.com/beejmaxx/http-bot-defense-lab/internal/clock"
	"github.com/beejmaxx/http-bot-defense-lab/internal/events"
	"github.com/beejmaxx/http-bot-defense-lab/internal/market"
	"github.com/beejmaxx/http-bot-defense-lab/internal/policy"
)

const maxRequestBody = 16 << 10

type Server struct {
	clock        clockpkg.Clock
	market       *market.Service
	policy       *policy.Engine
	shadowPolicy *policy.Engine
	recorder     events.Recorder
	logger       *slog.Logger
	handler      http.Handler
	sequence     atomic.Uint64
}

type Options struct {
	Clock          clockpkg.Clock
	Market         *market.Service
	Policy         *policy.Engine
	ShadowPolicy   *policy.Engine
	Recorder       events.Recorder
	Logger         *slog.Logger
	MetricsHandler http.Handler
}

func New(options Options) *Server {
	server := &Server{
		clock:        options.Clock,
		market:       options.Market,
		policy:       options.Policy,
		shadowPolicy: options.ShadowPolicy,
		recorder:     options.Recorder,
		logger:       options.Logger,
	}
	if server.clock == nil {
		server.clock = clockpkg.Real{}
	}
	if server.market == nil {
		server.market = market.New()
	}
	if server.policy == nil {
		server.policy = policy.New(policy.DefaultConfig())
	}
	if server.recorder == nil {
		server.recorder = events.DiscardRecorder{}
	}
	if server.logger == nil {
		server.logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", server.health)
	if options.MetricsHandler != nil {
		mux.Handle("GET /metrics", options.MetricsHandler)
	}
	mux.HandleFunc("GET /v1/market/items", server.listItems)
	mux.HandleFunc("GET /v1/account", server.getAccount)
	mux.HandleFunc("GET /v1/orders", server.listOrders)
	mux.HandleFunc("POST /v1/orders", server.createOrder)
	mux.HandleFunc("POST /v1/orders/{orderID}/cancel", server.cancelOrder)
	server.handler = server.auditAndEnforce(mux)
	return server
}

func (s *Server) Handler() http.Handler { return s.handler }

type responseCapture struct {
	http.ResponseWriter
	status int
}

func (w *responseCapture) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseCapture) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(body)
}

func (s *Server) auditAndEnforce(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" || r.URL.Path == "/metrics" {
			next.ServeHTTP(w, r)
			return
		}

		started := time.Now()
		at := s.clock.Now()
		requestID := fmt.Sprintf("request-%012d", s.sequence.Add(1))
		observationID := requestID
		endpoint := normalizeEndpoint(r.Method, r.URL.Path)
		targetID, side := s.normalizedMarketTarget(r)
		observation := policy.Observation{
			ObservationID: observationID,
			At:            at,
			AccountID:     r.Header.Get("X-Account-ID"),
			SessionID:     r.Header.Get("X-Session-ID"),
			DeviceID:      r.Header.Get("X-Device-ID"),
			NetworkID:     r.Header.Get("X-Network-ID"),
			Method:        r.Method,
			Endpoint:      endpoint,
			TargetID:      targetID,
			Side:          side,
		}
		decision := s.policy.Evaluate(observation)
		var shadowDecision *policy.Decision
		if s.shadowPolicy != nil {
			candidate := s.shadowPolicy.Evaluate(observation)
			shadowDecision = &candidate
		}

		w.Header().Set("X-Request-ID", requestID)
		w.Header().Set("X-Policy-Action", string(decision.Action))
		captured := &responseCapture{ResponseWriter: w}
		switch decision.Action {
		case policy.Throttle:
			captured.Header().Set("Retry-After", "2")
			writeError(captured, http.StatusTooManyRequests, "request throttled")
		case policy.Challenge:
			writeError(captured, http.StatusForbidden, "step-up verification required")
		case policy.Deny:
			status := http.StatusForbidden
			if decision.Score == 100 && contains(decision.Reasons, policy.ReasonIdentityMissing) {
				status = http.StatusUnauthorized
			}
			writeError(captured, status, "request denied")
		default:
			next.ServeHTTP(captured, r)
		}
		if captured.status == 0 {
			captured.status = http.StatusOK
		}

		event := events.Request{
			RequestID:     requestID,
			ObservationID: observationID,
			At:            at,
			AccountID:     r.Header.Get("X-Account-ID"),
			SessionID:     r.Header.Get("X-Session-ID"),
			DeviceID:      r.Header.Get("X-Device-ID"),
			NetworkID:     r.Header.Get("X-Network-ID"),
			Method:        r.Method,
			Endpoint:      endpoint,
			TargetID:      targetID,
			Side:          side,
			Status:        captured.status,
			LatencyMicros: time.Since(started).Microseconds(),
			Decision: events.Decision{
				Version: s.policy.Version(),
				Action:  string(decision.Action),
				Score:   decision.Score,
				Reasons: append([]string(nil), decision.Reasons...),
			},
		}
		if shadowDecision != nil {
			event.ShadowDecision = &events.Decision{
				Version: s.shadowPolicy.Version(),
				Action:  string(shadowDecision.Action),
				Score:   shadowDecision.Score,
				Reasons: append([]string(nil), shadowDecision.Reasons...),
			}
		}
		if err := s.recorder.Record(event); err != nil {
			if !events.IsExpectedRecorderRejection(err) {
				s.logger.Error("record request audit", "request_id", requestID, "error", err)
			}
		}
	})
}

func (s *Server) normalizedMarketTarget(r *http.Request) (string, string) {
	if r.Method != http.MethodPost || r.URL.Path != "/v1/orders" || r.Body == nil {
		return "", ""
	}
	const maxMetadataBody = 16 << 10
	body, err := io.ReadAll(io.LimitReader(r.Body, maxMetadataBody+1))
	if err != nil {
		return "", ""
	}
	r.Body = io.NopCloser(strings.NewReader(string(body)))
	if len(body) > maxMetadataBody {
		return "", ""
	}
	var input createOrderRequest
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || decoder.Decode(&struct{}{}) != io.EOF ||
		input.Price <= 0 || input.Quantity <= 0 ||
		(input.Side != "buy" && input.Side != "sell") || !s.market.HasItem(input.ItemID) {
		return "", ""
	}
	return input.ItemID, input.Side
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) listItems(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"items": s.market.Items()})
}

func (s *Server) getAccount(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.market.Account(r.Header.Get("X-Account-ID")))
}

func (s *Server) listOrders(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"orders": s.market.Orders(r.Header.Get("X-Account-ID"))})
}

type createOrderRequest struct {
	ItemID   string `json:"item_id"`
	Side     string `json:"side"`
	Price    int64  `json:"price"`
	Quantity int    `json:"quantity"`
}

func (s *Server) createOrder(w http.ResponseWriter, r *http.Request) {
	var input createOrderRequest
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	order, err := s.market.CreateOrder(
		r.Header.Get("X-Account-ID"),
		input.ItemID,
		input.Side,
		input.Price,
		input.Quantity,
		s.clock.Now(),
	)
	if err != nil {
		switch {
		case errors.Is(err, market.ErrInsufficientFunds):
			writeError(w, http.StatusConflict, err.Error())
		default:
			writeError(w, http.StatusBadRequest, err.Error())
		}
		return
	}
	writeJSON(w, http.StatusCreated, order)
}

func (s *Server) cancelOrder(w http.ResponseWriter, r *http.Request) {
	order, err := s.market.CancelOrder(
		r.Header.Get("X-Account-ID"),
		r.PathValue("orderID"),
		s.clock.Now(),
	)
	if err != nil {
		switch {
		case errors.Is(err, market.ErrOrderNotFound):
			writeError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, market.ErrOrderNotOwned):
			writeError(w, http.StatusForbidden, err.Error())
		default:
			writeError(w, http.StatusBadRequest, err.Error())
		}
		return
	}
	writeJSON(w, http.StatusOK, order)
}

func normalizeEndpoint(method, path string) string {
	switch method + " " + path {
	case "GET /v1/market/items", "GET /v1/account", "GET /v1/orders", "POST /v1/orders":
		return method + " " + path
	}
	if method == http.MethodPost && strings.HasPrefix(path, "/v1/orders/") && strings.HasSuffix(path, "/cancel") {
		return "POST /v1/orders/{orderID}/cancel"
	}
	return "OTHER"
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)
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

func contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}
