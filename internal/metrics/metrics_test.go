package metrics

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/beejmaxx/http-bot-defense-lab/internal/events"
)

type staticAuditStats struct {
	stats events.RecorderStats
}

func (s staticAuditStats) Stats() events.RecorderStats { return s.stats }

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

func TestPrometheusOutputExposesBoundedAuditStats(t *testing.T) {
	registry := NewWithAuditStats(staticAuditStats{stats: events.RecorderStats{
		Enqueued: 11, Written: 7, DroppedQueueFull: 2, RejectedClosed: 1,
		WriteFailures: 2, QueueDepth: 2, QueueCapacity: 16,
	}})
	response := httptest.NewRecorder()
	registry.ServeHTTP(response, httptest.NewRequest("GET", "/metrics", nil))
	body := response.Body.String()
	for _, wanted := range []string{
		"botdefense_audit_events_enqueued_total 11",
		"botdefense_audit_events_written_total 7",
		`botdefense_audit_events_dropped_total{reason="queue_full"} 2`,
		`botdefense_audit_events_dropped_total{reason="closed"} 1`,
		"botdefense_audit_write_failures_total 2",
		"botdefense_audit_queue_depth 2",
		"botdefense_audit_queue_capacity 16",
	} {
		if !strings.Contains(body, wanted) {
			t.Errorf("metrics missing %q:\n%s", wanted, body)
		}
	}
}

type blockingResponseWriter struct {
	header       http.Header
	writeStarted chan struct{}
	release      chan struct{}
	once         sync.Once
}

func (w *blockingResponseWriter) Header() http.Header { return w.header }
func (w *blockingResponseWriter) WriteHeader(int)     {}
func (w *blockingResponseWriter) Write(body []byte) (int, error) {
	w.once.Do(func() { close(w.writeStarted) })
	<-w.release
	return len(body), nil
}

func TestSlowMetricsClientDoesNotBlockRecord(t *testing.T) {
	registry := New()
	writer := &blockingResponseWriter{
		header: make(http.Header), writeStarted: make(chan struct{}), release: make(chan struct{}),
	}
	served := make(chan struct{})
	go func() {
		registry.ServeHTTP(writer, httptest.NewRequest("GET", "/metrics", nil))
		close(served)
	}()
	select {
	case <-writer.writeStarted:
	case <-time.After(time.Second):
		t.Fatal("metrics response did not begin")
	}
	recorded := make(chan struct{})
	go func() {
		_ = registry.Record(events.Request{
			Endpoint: "GET /v1/account", Decision: events.Decision{Action: "allow"},
		})
		close(recorded)
	}()
	select {
	case <-recorded:
	case <-time.After(100 * time.Millisecond):
		t.Fatal("slow metrics client blocked Registry.Record")
	}
	close(writer.release)
	<-served
}
