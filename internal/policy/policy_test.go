package policy

import (
	"fmt"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

func TestFixedLoopBotIsThrottledWithReasons(t *testing.T) {
	engine := New(DefaultConfig())
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	var decision Decision
	for i := range 30 {
		decision = engine.Evaluate(Observation{
			At:        start.Add(time.Duration(i) * 500 * time.Millisecond),
			AccountID: "bot-1",
			SessionID: "session-bot-1",
			Endpoint:  "POST /v1/orders",
		})
	}
	if decision.Action != Challenge {
		t.Fatalf("action = %q, want %q (score=%d, reasons=%v)", decision.Action, Challenge, decision.Score, decision.Reasons)
	}
	for _, reason := range []string{ReasonOrderRateExtreme, ReasonTimingPeriodicityHigh} {
		if !slices.Contains(decision.Reasons, reason) {
			t.Errorf("missing reason %q in %v", reason, decision.Reasons)
		}
	}
}

func TestIrregularPowerUserIsAllowed(t *testing.T) {
	engine := New(DefaultConfig())
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	offsets := []time.Duration{
		0,
		900 * time.Millisecond,
		2700 * time.Millisecond,
		6100 * time.Millisecond,
		9200 * time.Millisecond,
		14 * time.Second,
		21 * time.Second,
		25 * time.Second,
		34 * time.Second,
		47 * time.Second,
	}
	for i, offset := range offsets {
		decision := engine.Evaluate(Observation{
			At:        start.Add(offset),
			AccountID: "power-1",
			SessionID: "session-power-1",
			Endpoint:  "POST /v1/orders",
		})
		if decision.Action != Allow {
			t.Fatalf("request %d action = %q, want allow (score=%d, reasons=%v)", i, decision.Action, decision.Score, decision.Reasons)
		}
	}
}

func TestMissingIdentityIsDenied(t *testing.T) {
	decision := New(DefaultConfig()).Evaluate(Observation{At: time.Now(), Endpoint: "GET /v1/market/items"})
	if decision.Action != Deny || !slices.Contains(decision.Reasons, ReasonIdentityMissing) {
		t.Fatalf("unexpected decision: %+v", decision)
	}
}

func BenchmarkEvaluate(b *testing.B) {
	engine := New(DefaultConfig())
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	b.ReportAllocs()
	for i := range b.N {
		engine.Evaluate(Observation{
			At:        start.Add(time.Duration(i) * 137 * time.Millisecond),
			AccountID: "benchmark-account",
			SessionID: "benchmark-session",
			Endpoint:  "GET /v1/market/items",
		})
	}
}

func BenchmarkEvaluateParallelAccounts(b *testing.B) {
	engine := New(DefaultConfig())
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	var sequence atomic.Uint64
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		workerID := sequence.Add(1)
		accountID := fmt.Sprintf("benchmark-account-%d", workerID)
		requestIndex := 0
		for pb.Next() {
			engine.Evaluate(Observation{
				At:        start.Add(time.Duration(requestIndex) * 137 * time.Millisecond),
				AccountID: accountID,
				SessionID: "benchmark-session",
				Endpoint:  "GET /v1/market/items",
			})
			requestIndex++
		}
	})
}

func FuzzEvaluateMaintainsDecisionInvariants(f *testing.F) {
	f.Add(int64(0), uint8(1), uint8(1))
	f.Add(int64(500), uint8(30), uint8(2))
	f.Fuzz(func(t *testing.T, intervalMillis int64, requestCount uint8, endpointChoice uint8) {
		if intervalMillis <= 0 || intervalMillis > 3_600_000 || requestCount == 0 {
			t.Skip()
		}
		endpoints := []string{"GET /v1/market/items", "GET /v1/orders", "POST /v1/orders"}
		engine := New(DefaultConfig())
		start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
		for i := 0; i < int(requestCount); i++ {
			decision := engine.Evaluate(Observation{
				At:        start.Add(time.Duration(i) * time.Duration(intervalMillis) * time.Millisecond),
				AccountID: "fuzz-account",
				SessionID: "fuzz-session",
				Endpoint:  endpoints[int(endpointChoice)%len(endpoints)],
			})
			if decision.Score < 0 || decision.Score > 100 {
				t.Fatalf("score outside [0,100]: %+v", decision)
			}
			switch decision.Action {
			case Allow, Observe, Throttle, Challenge, Deny:
			default:
				t.Fatalf("unknown action: %q", decision.Action)
			}
		}
	})
}
