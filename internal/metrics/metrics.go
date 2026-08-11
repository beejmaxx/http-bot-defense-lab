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
}

func New() *Registry {
	return &Registry{
		requests:  make(map[string]uint64),
		decisions: make(map[string]uint64),
		latencyBuckets: map[int64]uint64{
			100: 0, 500: 0, 1_000: 0, 5_000: 0, 10_000: 0, 50_000: 0,
		},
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
	r.mu.RLock()
	defer r.mu.RUnlock()
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")

	_, _ = fmt.Fprintln(w, "# HELP botdefense_http_requests_total Evaluated HTTP requests by normalized endpoint.")
	_, _ = fmt.Fprintln(w, "# TYPE botdefense_http_requests_total counter")
	endpoints := sortedKeys(r.requests)
	for _, endpoint := range endpoints {
		_, _ = fmt.Fprintf(w, "botdefense_http_requests_total{endpoint=%q} %d\n", endpoint, r.requests[endpoint])
	}

	_, _ = fmt.Fprintln(w, "# HELP botdefense_policy_decisions_total Request-time policy decisions.")
	_, _ = fmt.Fprintln(w, "# TYPE botdefense_policy_decisions_total counter")
	actions := sortedKeys(r.decisions)
	for _, action := range actions {
		_, _ = fmt.Fprintf(w, "botdefense_policy_decisions_total{action=%q} %d\n", action, r.decisions[action])
	}

	_, _ = fmt.Fprintln(w, "# HELP botdefense_request_latency_microseconds Request handling latency in microseconds.")
	_, _ = fmt.Fprintln(w, "# TYPE botdefense_request_latency_microseconds histogram")
	boundaries := make([]int64, 0, len(r.latencyBuckets))
	for boundary := range r.latencyBuckets {
		boundaries = append(boundaries, boundary)
	}
	sort.Slice(boundaries, func(i, j int) bool { return boundaries[i] < boundaries[j] })
	for _, boundary := range boundaries {
		_, _ = fmt.Fprintf(w, "botdefense_request_latency_microseconds_bucket{le=%q} %d\n", fmt.Sprint(boundary), r.latencyBuckets[boundary])
	}
	_, _ = fmt.Fprintf(w, "botdefense_request_latency_microseconds_bucket{le=\"+Inf\"} %d\n", r.latencyCount)
	_, _ = fmt.Fprintf(w, "botdefense_request_latency_microseconds_sum %d\n", r.latencyMicros)
	_, _ = fmt.Fprintf(w, "botdefense_request_latency_microseconds_count %d\n", r.latencyCount)
}

func sortedKeys(values map[string]uint64) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
