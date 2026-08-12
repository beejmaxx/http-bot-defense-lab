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

func TestCandidateLongWindowCadenceDetectsHumanizedOrderBurst(t *testing.T) {
	engine := New(CadenceCandidateConfig())
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	offsets := []time.Duration{0, 6, 13, 19, 26, 32, 39, 45, 52, 58, 65, 71}
	var decision Decision
	for index, seconds := range offsets {
		decision = engine.Evaluate(Observation{
			ObservationID: fmt.Sprintf("order-%d", index),
			At:            start.Add(seconds * time.Second),
			AccountID:     "humanized-bot",
			SessionID:     "session",
			Endpoint:      "POST /v1/orders",
		})
	}
	if decision.Action != Throttle || !slices.Contains(decision.Reasons, ReasonOrderCadenceHigh) {
		t.Fatalf("candidate missed long-window cadence: %+v", decision)
	}
}

func TestCandidateDetectsRepeatedBuySellPairsAcrossLongSession(t *testing.T) {
	engine := New(CadenceCandidateConfig())
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	offsets := []time.Duration{0, 1800, 24_000, 25_800, 48_000, 49_800, 72_000, 73_800, 96_000, 97_800}
	var decision Decision
	for index, millis := range offsets {
		decision = engine.Evaluate(Observation{
			ObservationID: fmt.Sprintf("pair-order-%d", index),
			At:            start.Add(millis * time.Millisecond),
			AccountID:     "paired-actor",
			SessionID:     "session",
			Endpoint:      "POST /v1/orders",
		})
	}
	if decision.Action != Throttle || !slices.Contains(decision.Reasons, ReasonOrderCadenceHigh) {
		t.Fatalf("candidate missed repeated paired motif: %+v", decision)
	}
}

func TestCandidateDoesNotChallengeIrregularPowerUserAtLowerCadence(t *testing.T) {
	engine := New(CadenceCandidateConfig())
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	offsets := []time.Duration{0, 9, 21, 35, 54, 78, 105, 139, 181}
	for index, seconds := range offsets {
		decision := engine.Evaluate(Observation{
			ObservationID: fmt.Sprintf("power-order-%d", index),
			At:            start.Add(seconds * time.Second),
			AccountID:     "power-user",
			SessionID:     "session",
			Endpoint:      "POST /v1/orders",
		})
		if decision.Action != Allow {
			t.Fatalf("candidate added friction at order %d: %+v", index, decision)
		}
	}
}

func TestCoordinationCandidateRestrictsFourAccountsOnSameTargetAndSide(t *testing.T) {
	engine := New(CoordinationCandidateConfig())
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	var decision Decision
	for index := range 4 {
		decision = engine.Evaluate(Observation{
			ObservationID: fmt.Sprintf("coordinated-%d", index),
			At:            start.Add(time.Duration(index) * 5 * time.Second),
			AccountID:     fmt.Sprintf("account-%d", index),
			SessionID:     fmt.Sprintf("session-%d", index),
			Endpoint:      "POST /v1/orders",
			TargetID:      "item-rare",
			Side:          "buy",
		})
	}
	if decision.Action != Deny || decision.Score != 100 ||
		!slices.Contains(decision.Reasons, ReasonTargetSynchronization) {
		t.Fatalf("coordination candidate missed four-account motif: %+v", decision)
	}
}

func TestCoordinationCandidateDoesNotFlagThreeAccountHousehold(t *testing.T) {
	engine := New(CoordinationCandidateConfig())
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	for index := range 3 {
		decision := engine.Evaluate(Observation{
			ObservationID: fmt.Sprintf("household-%d", index),
			At:            start.Add(time.Duration(index) * time.Second),
			AccountID:     fmt.Sprintf("household-account-%d", index),
			SessionID:     fmt.Sprintf("session-%d", index),
			Endpoint:      "POST /v1/orders",
			TargetID:      "item-popular",
			Side:          "buy",
		})
		if decision.Action != Allow {
			t.Fatalf("three-account household flagged at %d: %+v", index, decision)
		}
	}
}

func TestCoordinationRequiresSameTargetAndSide(t *testing.T) {
	engine := New(CoordinationCandidateConfig())
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	observations := []Observation{
		{TargetID: "item-a", Side: "buy"},
		{TargetID: "item-a", Side: "sell"},
		{TargetID: "item-b", Side: "buy"},
		{TargetID: "item-b", Side: "sell"},
	}
	for index := range observations {
		observation := observations[index]
		observation.ObservationID = fmt.Sprintf("split-%d", index)
		observation.At = start.Add(time.Duration(index) * time.Second)
		observation.AccountID = fmt.Sprintf("account-%d", index)
		observation.SessionID = fmt.Sprintf("session-%d", index)
		observation.Endpoint = "POST /v1/orders"
		decision := engine.Evaluate(observation)
		if decision.Action != Allow {
			t.Fatalf("different target/side evidence was combined: %+v", decision)
		}
	}
}

func TestDuplicateDoesNotContributeCoordinationEvidence(t *testing.T) {
	engine := New(CoordinationCandidateConfig())
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	first := Observation{
		ObservationID: "duplicate", At: start, AccountID: "account-1", SessionID: "session-1",
		Endpoint: "POST /v1/orders", TargetID: "item", Side: "buy",
	}
	engine.Evaluate(first)
	engine.Evaluate(first)
	for index := 2; index <= 3; index++ {
		decision := engine.Evaluate(Observation{
			ObservationID: fmt.Sprintf("unique-%d", index), At: start.Add(time.Duration(index) * time.Second),
			AccountID: fmt.Sprintf("account-%d", index), SessionID: fmt.Sprintf("session-%d", index),
			Endpoint: "POST /v1/orders", TargetID: "item", Side: "buy",
		})
		if decision.Action != Allow {
			t.Fatalf("duplicate created a fourth account: %+v", decision)
		}
	}
	stats := engine.Stats()
	if stats.ActiveCoordinationEvents != 3 || stats.DuplicateObservations != 1 {
		t.Fatalf("duplicate mutated coordination state: %+v", stats)
	}
}

func TestRepeatedAccountCannotCrowdOutDistinctCoordinationEvidence(t *testing.T) {
	config := CoordinationCandidateConfig()
	config.Shards = 1
	config.MaxCoordinationEventsPerTarget = 4
	engine := New(config)
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	for index := range 20 {
		engine.Evaluate(Observation{
			ObservationID: fmt.Sprintf("flood-%d", index), At: start.Add(time.Duration(index) * time.Millisecond),
			AccountID: "flooder", SessionID: "flooder-session", Endpoint: "POST /v1/orders",
			TargetID: "item", Side: "buy",
		})
	}
	var decision Decision
	for index := 2; index <= 4; index++ {
		decision = engine.Evaluate(Observation{
			ObservationID: fmt.Sprintf("distinct-%d", index), At: start.Add(time.Duration(index) * time.Second),
			AccountID: fmt.Sprintf("account-%d", index), SessionID: fmt.Sprintf("session-%d", index),
			Endpoint: "POST /v1/orders", TargetID: "item", Side: "buy",
		})
	}
	if decision.Action != Deny {
		t.Fatalf("one-account flood crowded out distinct evidence: %+v", decision)
	}
	if stats := engine.Stats(); stats.ActiveCoordinationEvents != 4 {
		t.Fatalf("coordination state should retain four unique accounts: %+v", stats)
	}
}

func TestCoordinationStateIsBoundedUnderTargetChurn(t *testing.T) {
	config := CoordinationCandidateConfig()
	config.Shards = 1
	config.MaxCoordinationTargetsPerShard = 2
	config.MaxCoordinationEventsPerTarget = 3
	engine := New(config)
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	for index := range 20 {
		engine.Evaluate(Observation{
			ObservationID: fmt.Sprintf("target-event-%d", index), At: start.Add(time.Duration(index) * time.Second),
			AccountID: fmt.Sprintf("account-%d", index), SessionID: "session",
			Endpoint: "POST /v1/orders", TargetID: fmt.Sprintf("item-%d", index), Side: "buy",
		})
	}
	stats := engine.Stats()
	if stats.ActiveCoordinationTargets != 2 || stats.ActiveCoordinationEvents > 6 ||
		stats.MaximumCoordinationTargets != 2 || stats.CoordinationEvictions == 0 {
		t.Fatalf("coordination state exceeded its bounds: %+v", stats)
	}
}

func TestLateTargetObservationIsNormalized(t *testing.T) {
	engine := New(CoordinationCandidateConfig())
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	offsets := []time.Duration{10 * time.Second, 5 * time.Second, 11 * time.Second, 12 * time.Second}
	var decision Decision
	for index, offset := range offsets {
		decision = engine.Evaluate(Observation{
			ObservationID: fmt.Sprintf("late-target-%d", index), At: start.Add(offset),
			AccountID: fmt.Sprintf("account-%d", index), SessionID: fmt.Sprintf("session-%d", index),
			Endpoint: "POST /v1/orders", TargetID: "item", Side: "sell",
		})
	}
	stats := engine.Stats()
	if decision.Action != Deny || stats.NormalizedLateTargets != 1 {
		t.Fatalf("late target event corrupted coordination: decision=%+v stats=%+v", decision, stats)
	}
}

func TestMissingIdentityIsDenied(t *testing.T) {
	decision := New(DefaultConfig()).Evaluate(Observation{At: time.Now(), Endpoint: "GET /v1/market/items"})
	if decision.Action != Deny || !slices.Contains(decision.Reasons, ReasonIdentityMissing) {
		t.Fatalf("unexpected decision: %+v", decision)
	}
}

func TestAccountStateIsBoundedUnderIdentityChurn(t *testing.T) {
	config := DefaultConfig()
	config.Shards = 2
	config.MaxAccountsPerShard = 3
	config.AccountTTL = time.Hour
	engine := New(config)
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	for index := range 200 {
		engine.Evaluate(Observation{
			ObservationID: fmt.Sprintf("event-%d", index),
			At:            start.Add(time.Duration(index) * time.Millisecond),
			AccountID:     fmt.Sprintf("account-%d", index),
			SessionID:     "session",
			Endpoint:      "GET /v1/market/items",
		})
	}
	stats := engine.Stats()
	if stats.ActiveAccounts > stats.MaximumAccounts || stats.MaximumAccounts != 6 {
		t.Fatalf("account bound not enforced: %+v", stats)
	}
	if stats.CapacityEvictions == 0 {
		t.Fatalf("expected capacity evictions: %+v", stats)
	}
}

func TestIdleAccountExpiresBeforeNewAdmission(t *testing.T) {
	config := DefaultConfig()
	config.Shards = 1
	config.AccountTTL = time.Minute
	config.MaxAccountsPerShard = 1
	engine := New(config)
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	engine.Evaluate(Observation{At: start, AccountID: "old", SessionID: "session", Endpoint: "GET /v1/account"})
	engine.Evaluate(Observation{At: start.Add(2 * time.Minute), AccountID: "new", SessionID: "session", Endpoint: "GET /v1/account"})
	stats := engine.Stats()
	if stats.ActiveAccounts != 1 || stats.ExpiredAccounts != 1 {
		t.Fatalf("idle state not expired: %+v", stats)
	}
}

func TestDuplicateObservationReturnsCachedDecisionWithoutMutatingState(t *testing.T) {
	engine := New(DefaultConfig())
	observation := Observation{
		ObservationID: "request-1",
		At:            time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC),
		AccountID:     "account",
		SessionID:     "session",
		Endpoint:      "POST /v1/orders",
	}
	first := engine.Evaluate(observation)
	second := engine.Evaluate(observation)
	stats := engine.Stats()
	if first.Action != second.Action || first.Score != second.Score {
		t.Fatalf("duplicate decision changed: first=%+v second=%+v", first, second)
	}
	if stats.ActiveSamples != 1 || stats.DuplicateObservations != 1 {
		t.Fatalf("duplicate mutated state: %+v", stats)
	}
}

func TestLateObservationIsNormalizedWithoutCorruptingState(t *testing.T) {
	engine := New(DefaultConfig())
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	for index, offset := range []time.Duration{10 * time.Second, 5 * time.Second, 11 * time.Second} {
		decision := engine.Evaluate(Observation{
			ObservationID: fmt.Sprintf("request-%d", index),
			At:            start.Add(offset),
			AccountID:     "account",
			SessionID:     "session",
			Endpoint:      "POST /v1/orders",
		})
		if decision.Score < 0 || decision.Score > 100 {
			t.Fatalf("invalid decision after late event: %+v", decision)
		}
	}
	stats := engine.Stats()
	if stats.NormalizedLateObservations != 1 || stats.ActiveSamples != 3 {
		t.Fatalf("late-event policy not applied: %+v", stats)
	}
}

func TestResetClearsStateAndLifecycleCounters(t *testing.T) {
	engine := New(DefaultConfig())
	at := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	observation := Observation{ObservationID: "event", At: at, AccountID: "account", SessionID: "session", Endpoint: "GET /v1/account"}
	engine.Evaluate(observation)
	engine.Evaluate(observation)
	engine.Reset()
	stats := engine.Stats()
	if stats.ActiveAccounts != 0 || stats.ActiveSamples != 0 || stats.DuplicateObservations != 0 {
		t.Fatalf("reset left state behind: %+v", stats)
	}
}

func TestExpiredSameAccountStartsFresh(t *testing.T) {
	config := DefaultConfig()
	config.Shards = 1
	config.AccountTTL = time.Minute
	engine := New(config)
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	for index := range 20 {
		engine.Evaluate(Observation{
			ObservationID: fmt.Sprintf("old-%d", index),
			At:            start.Add(time.Duration(index) * 100 * time.Millisecond),
			AccountID:     "same",
			SessionID:     "session",
			Endpoint:      "POST /v1/orders",
		})
	}
	decision := engine.Evaluate(Observation{
		ObservationID: "fresh",
		At:            start.Add(2 * time.Minute),
		AccountID:     "same",
		SessionID:     "session",
		Endpoint:      "POST /v1/orders",
	})
	stats := engine.Stats()
	if decision.Action != Allow || stats.ExpiredAccounts != 1 || stats.ActiveSamples != 1 {
		t.Fatalf("expired account did not restart cleanly: decision=%+v stats=%+v", decision, stats)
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

func BenchmarkEvaluateHighCardinalityChurn(b *testing.B) {
	config := DefaultConfig()
	config.Shards = 64
	config.MaxAccountsPerShard = 256
	config.AccountTTL = time.Hour
	engine := New(config)
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	b.ReportAllocs()
	for index := range b.N {
		engine.Evaluate(Observation{
			At:        start.Add(time.Duration(index) * time.Millisecond),
			AccountID: fmt.Sprintf("churn-%d", index),
			SessionID: "session",
			Endpoint:  "GET /v1/market/items",
		})
	}
	stats := engine.Stats()
	if stats.ActiveAccounts > stats.MaximumAccounts {
		b.Fatalf("active state exceeded bound: %+v", stats)
	}
}

func BenchmarkEvaluateCoordinationCandidate(b *testing.B) {
	engine := New(CoordinationCandidateConfig())
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	b.ReportAllocs()
	for index := range b.N {
		engine.Evaluate(Observation{
			At:        start.Add(time.Duration(index) * time.Millisecond),
			AccountID: fmt.Sprintf("coordination-%d", index%64),
			SessionID: "benchmark-session",
			Endpoint:  "POST /v1/orders",
			TargetID:  fmt.Sprintf("item-%d", index%128),
			Side:      "buy",
		})
	}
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
