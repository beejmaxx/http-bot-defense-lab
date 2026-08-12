package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/beejmaxx/http-bot-defense-lab/internal/events"
	"github.com/beejmaxx/http-bot-defense-lab/internal/metrics"
)

type blockingAuditSink struct {
	started chan events.Request
	release chan struct{}
	mu      sync.Mutex
	events  []events.Request
}

func newBlockingAuditSink() *blockingAuditSink {
	return &blockingAuditSink{
		started: make(chan events.Request, 4),
		release: make(chan struct{}, 4),
	}
}

func (s *blockingAuditSink) Record(event events.Request) error {
	s.started <- event
	<-s.release
	s.mu.Lock()
	s.events = append(s.events, event)
	s.mu.Unlock()
	return nil
}

func (s *blockingAuditSink) Events() []events.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]events.Request(nil), s.events...)
}

func TestBoundedAuditOverloadIsObservableAndFailsOpen(t *testing.T) {
	sink := newBlockingAuditSink()
	audit, err := events.NewAsyncRecorder(sink, 1)
	if err != nil {
		t.Fatal(err)
	}
	registry := metrics.NewWithAuditStats(audit)
	server := New(Options{
		Recorder:       events.NewMultiRecorder(registry, audit),
		MetricsHandler: registry,
	})

	serve := func() *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		server.Handler().ServeHTTP(
			response,
			authorizedRequest(http.MethodGet, "/v1/market/items", nil),
		)
		if response.Code != http.StatusOK {
			t.Fatalf("audit pressure changed product status to %d", response.Code)
		}
		return response
	}
	serve()
	select {
	case <-sink.started:
	case <-time.After(time.Second):
		t.Fatal("audit worker did not begin first write")
	}
	serve()
	serve()

	metricsResponse := httptest.NewRecorder()
	server.Handler().ServeHTTP(
		metricsResponse,
		httptest.NewRequest(http.MethodGet, "/metrics", nil),
	)
	body := metricsResponse.Body.String()
	for _, wanted := range []string{
		`botdefense_http_requests_total{endpoint="GET /v1/market/items"} 3`,
		"botdefense_audit_events_enqueued_total 2",
		`botdefense_audit_events_dropped_total{reason="queue_full"} 1`,
		"botdefense_audit_queue_depth 1",
	} {
		if !strings.Contains(body, wanted) {
			t.Errorf("metrics missing %q:\n%s", wanted, body)
		}
	}

	sink.release <- struct{}{}
	select {
	case <-sink.started:
	case <-time.After(time.Second):
		t.Fatal("audit worker did not begin queued write")
	}
	sink.release <- struct{}{}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := audit.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	stats := audit.Stats()
	if stats.Enqueued != 2 || stats.Written != 2 || stats.DroppedQueueFull != 1 {
		t.Fatalf("audit accounting did not reconcile: %+v", stats)
	}
	if got := len(sink.Events()); got != 2 {
		t.Fatalf("persisted %d events, want 2", got)
	}
}
