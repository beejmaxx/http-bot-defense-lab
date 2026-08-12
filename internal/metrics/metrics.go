package metrics

import (
	"fmt"
	"net/http"
	"sort"
	"sync"

	"github.com/beejmaxx/http-bot-defense-lab/internal/events"
)

// Registry is a deliberately small Prometheus text exporter. It avoids a
// runtime dependency while preserving bounded label cardinality: endpoint and
// action values are normalized enums created by the service, never raw paths.
type Registry struct {
	mu             sync.RWMutex
	requests       map[string]uint64
	decisions      map[string]uint64
	latencyCount   uint64
	latencyMicros  uint64
	latencyBuckets map[int64]uint64
	auditStats     events.RecorderStatsProvider
}

func New() *Registry {
	return newRegistry(nil)
}

func NewWithAuditStats(provider events.RecorderStatsProvider) *Registry {
	return newRegistry(provider)
}

func newRegistry(provider events.RecorderStatsProvider) *Registry {
	return &Registry{
		requests:  make(map[string]uint64),
		decisions: make(map[string]uint64),
		latencyBuckets: map[int64]uint64{
			100: 0, 500: 0, 1_000: 0, 5_000: 0, 10_000: 0, 50_000: 0,
		},
		auditStats: provider,
	}
}

func (r *Registry) Record(event events.Request) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.requests[event.Endpoint]++
	r.decisions[event.Decision.Action]++
	r.latencyCount++
	if event.LatencyMicros > 0 {
		r.latencyMicros += uint64(event.LatencyMicros)
	}
	for boundary := range r.latencyBuckets {
		if event.LatencyMicros <= boundary {
			r.latencyBuckets[boundary]++
		}
	}
	return nil
}

func (r *Registry) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	snapshot := r.snapshot()
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")

	_, _ = fmt.Fprintln(w, "# HELP botdefense_http_requests_total Evaluated HTTP requests by normalized endpoint.")
	_, _ = fmt.Fprintln(w, "# TYPE botdefense_http_requests_total counter")
	endpoints := sortedKeys(snapshot.requests)
	for _, endpoint := range endpoints {
		_, _ = fmt.Fprintf(w, "botdefense_http_requests_total{endpoint=%q} %d\n", endpoint, snapshot.requests[endpoint])
	}

	_, _ = fmt.Fprintln(w, "# HELP botdefense_policy_decisions_total Request-time policy decisions.")
	_, _ = fmt.Fprintln(w, "# TYPE botdefense_policy_decisions_total counter")
	actions := sortedKeys(snapshot.decisions)
	for _, action := range actions {
		_, _ = fmt.Fprintf(w, "botdefense_policy_decisions_total{action=%q} %d\n", action, snapshot.decisions[action])
	}

	_, _ = fmt.Fprintln(w, "# HELP botdefense_request_latency_microseconds Request handling latency in microseconds.")
	_, _ = fmt.Fprintln(w, "# TYPE botdefense_request_latency_microseconds histogram")
	boundaries := make([]int64, 0, len(snapshot.latencyBuckets))
	for boundary := range snapshot.latencyBuckets {
		boundaries = append(boundaries, boundary)
	}
	sort.Slice(boundaries, func(i, j int) bool { return boundaries[i] < boundaries[j] })
	for _, boundary := range boundaries {
		_, _ = fmt.Fprintf(w, "botdefense_request_latency_microseconds_bucket{le=%q} %d\n", fmt.Sprint(boundary), snapshot.latencyBuckets[boundary])
	}
	_, _ = fmt.Fprintf(w, "botdefense_request_latency_microseconds_bucket{le=\"+Inf\"} %d\n", snapshot.latencyCount)
	_, _ = fmt.Fprintf(w, "botdefense_request_latency_microseconds_sum %d\n", snapshot.latencyMicros)
	_, _ = fmt.Fprintf(w, "botdefense_request_latency_microseconds_count %d\n", snapshot.latencyCount)

	if snapshot.auditStats != nil {
		stats := snapshot.auditStats.Stats()
		_, _ = fmt.Fprintln(w, "# HELP botdefense_audit_events_enqueued_total Audit events admitted to the bounded recorder queue.")
		_, _ = fmt.Fprintln(w, "# TYPE botdefense_audit_events_enqueued_total counter")
		_, _ = fmt.Fprintf(w, "botdefense_audit_events_enqueued_total %d\n", stats.Enqueued)
		_, _ = fmt.Fprintln(w, "# HELP botdefense_audit_events_written_total Audit events accepted by the configured sink.")
		_, _ = fmt.Fprintln(w, "# TYPE botdefense_audit_events_written_total counter")
		_, _ = fmt.Fprintf(w, "botdefense_audit_events_written_total %d\n", stats.Written)
		_, _ = fmt.Fprintln(w, "# HELP botdefense_audit_events_dropped_total Audit events rejected at the bounded recorder boundary.")
		_, _ = fmt.Fprintln(w, "# TYPE botdefense_audit_events_dropped_total counter")
		_, _ = fmt.Fprintf(w, "botdefense_audit_events_dropped_total{reason=\"queue_full\"} %d\n", stats.DroppedQueueFull)
		_, _ = fmt.Fprintf(w, "botdefense_audit_events_dropped_total{reason=\"closed\"} %d\n", stats.RejectedClosed)
		_, _ = fmt.Fprintln(w, "# HELP botdefense_audit_write_failures_total Audit events rejected by the configured sink after admission.")
		_, _ = fmt.Fprintln(w, "# TYPE botdefense_audit_write_failures_total counter")
		_, _ = fmt.Fprintf(w, "botdefense_audit_write_failures_total %d\n", stats.WriteFailures)
		_, _ = fmt.Fprintln(w, "# HELP botdefense_audit_queue_depth Audit events currently awaiting sink delivery.")
		_, _ = fmt.Fprintln(w, "# TYPE botdefense_audit_queue_depth gauge")
		_, _ = fmt.Fprintf(w, "botdefense_audit_queue_depth %d\n", stats.QueueDepth)
		_, _ = fmt.Fprintln(w, "# HELP botdefense_audit_queue_capacity Configured audit-event queue capacity.")
		_, _ = fmt.Fprintln(w, "# TYPE botdefense_audit_queue_capacity gauge")
		_, _ = fmt.Fprintf(w, "botdefense_audit_queue_capacity %d\n", stats.QueueCapacity)
	}
}

type registrySnapshot struct {
	requests       map[string]uint64
	decisions      map[string]uint64
	latencyCount   uint64
	latencyMicros  uint64
	latencyBuckets map[int64]uint64
	auditStats     events.RecorderStatsProvider
}

func (r *Registry) snapshot() registrySnapshot {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return registrySnapshot{
		requests:       copyMap(r.requests),
		decisions:      copyMap(r.decisions),
		latencyCount:   r.latencyCount,
		latencyMicros:  r.latencyMicros,
		latencyBuckets: copyMap(r.latencyBuckets),
		auditStats:     r.auditStats,
	}
}

func copyMap[K comparable](values map[K]uint64) map[K]uint64 {
	result := make(map[K]uint64, len(values))
	for key, value := range values {
		result[key] = value
	}
	return result
}

func sortedKeys(values map[string]uint64) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
