package policy

import (
	"math"
	"sort"
	"sync"
	"time"
)

type Action string

const (
	Allow     Action = "allow"
	Observe   Action = "observe"
	Throttle  Action = "throttle"
	Challenge Action = "challenge"
	Deny      Action = "deny"
)

const (
	ReasonIdentityMissing       = "IDENTITY_MISSING"
	ReasonRequestRateHigh       = "REQUEST_RATE_HIGH"
	ReasonOrderRateExtreme      = "ORDER_RATE_EXTREME"
	ReasonTimingPeriodicityHigh = "TIMING_PERIODICITY_HIGH"
	ReasonContinuousOperation   = "CONTINUOUS_OPERATION"
)

type Observation struct {
	At        time.Time
	AccountID string
	SessionID string
	DeviceID  string
	NetworkID string
	Method    string
	Endpoint  string
}

type Decision struct {
	Action  Action   `json:"action"`
	Score   int      `json:"score"`
	Reasons []string `json:"reasons,omitempty"`
}

type Config struct {
	Version              string
	RateWindow           time.Duration
	HighRequestCount     int
	ExtremeOrderCount    int
	PeriodicitySamples   int
	PeriodicityMaxMean   time.Duration
	PeriodicityMaxCV     float64
	ContinuousSession    time.Duration
	ContinuousMaxIdle    time.Duration
	ObserveThreshold     int
	ThrottleThreshold    int
	ChallengeThreshold   int
	DenyThreshold        int
	MaxSamplesPerAccount int
	Shards               int
}

func DefaultConfig() Config {
	return Config{
		Version:              "policy-v1",
		RateWindow:           10 * time.Second,
		HighRequestCount:     24,
		ExtremeOrderCount:    12,
		PeriodicitySamples:   9,
		PeriodicityMaxMean:   2 * time.Second,
		PeriodicityMaxCV:     0.08,
		ContinuousSession:    2 * time.Hour,
		ContinuousMaxIdle:    10 * time.Minute,
		ObserveThreshold:     40,
		ThrottleThreshold:    60,
		ChallengeThreshold:   80,
		DenyThreshold:        100,
		MaxSamplesPerAccount: 512,
		Shards:               64,
	}
}

// CandidateConfig is a shadow-only policy proposal. It is intentionally more
// sensitive than v1 so that replay can quantify both incremental detection and
// legitimate-user impact before anyone considers enforcement.
func CandidateConfig() Config {
	config := DefaultConfig()
	config.Version = "policy-v2"
	config.HighRequestCount = 20
	config.ExtremeOrderCount = 10
	config.PeriodicityMaxCV = 0.14
	config.ContinuousSession = 45 * time.Minute
	return config
}

type sample struct {
	at       time.Time
	endpoint string
}

type accountState struct {
	samples         []sample
	continuousStart time.Time
	lastAt          time.Time
}

type accountShard struct {
	mu       sync.Mutex
	accounts map[string]*accountState
}

// Engine is an explainable request-time scorer. Its state is deliberately
// bounded; durable and cross-account features belong in the asynchronous path.
type Engine struct {
	config Config
	shards []accountShard
}

func New(config Config) *Engine {
	if config.Version == "" {
		config.Version = "unversioned"
	}
	if config.Shards <= 0 {
		config.Shards = 64
	}
	engine := &Engine{config: config, shards: make([]accountShard, config.Shards)}
	for index := range engine.shards {
		engine.shards[index].accounts = make(map[string]*accountState)
	}
	return engine
}

func (e *Engine) Version() string { return e.config.Version }

func (e *Engine) Evaluate(observation Observation) Decision {
	if observation.AccountID == "" || observation.SessionID == "" {
		return Decision{
			Action:  Deny,
			Score:   100,
			Reasons: []string{ReasonIdentityMissing},
		}
	}

	shard := e.shardFor(observation.AccountID)
	shard.mu.Lock()
	defer shard.mu.Unlock()
	state := shard.accounts[observation.AccountID]
	if state == nil {
		state = &accountState{continuousStart: observation.At}
		shard.accounts[observation.AccountID] = state
	}
	if !state.lastAt.IsZero() && observation.At.Sub(state.lastAt) > e.config.ContinuousMaxIdle {
		state.continuousStart = observation.At
	}
	state.lastAt = observation.At
	state.samples = append(state.samples, sample{at: observation.At, endpoint: observation.Endpoint})
	if len(state.samples) > e.config.MaxSamplesPerAccount {
		copy(state.samples, state.samples[len(state.samples)-e.config.MaxSamplesPerAccount:])
		state.samples = state.samples[:e.config.MaxSamplesPerAccount]
	}

	windowStart := observation.At.Add(-e.config.RateWindow)
	totalInWindow := 0
	ordersInWindow := 0
	for i := len(state.samples) - 1; i >= 0; i-- {
		current := state.samples[i]
		if current.at.Before(windowStart) {
			break
		}
		totalInWindow++
		if current.endpoint == "POST /v1/orders" {
			ordersInWindow++
		}
	}

	score := 0
	reasons := make([]string, 0, 4)
	if totalInWindow > e.config.HighRequestCount {
		score += 25
		reasons = append(reasons, ReasonRequestRateHigh)
	}
	if ordersInWindow > e.config.ExtremeOrderCount {
		score += 50
		reasons = append(reasons, ReasonOrderRateExtreme)
	}
	if periodic(state.samples, e.config.PeriodicitySamples, e.config.PeriodicityMaxMean, e.config.PeriodicityMaxCV) {
		score += 35
		reasons = append(reasons, ReasonTimingPeriodicityHigh)
	}
	if observation.At.Sub(state.continuousStart) >= e.config.ContinuousSession {
		score += 30
		reasons = append(reasons, ReasonContinuousOperation)
	}
	if score > 100 {
		score = 100
	}

	sort.Strings(reasons)
	return Decision{Action: e.action(score), Score: score, Reasons: reasons}
}

func (e *Engine) shardFor(accountID string) *accountShard {
	// FNV-1a without an allocating hash object. Account IDs need stable
	// distribution across locks, not cryptographic hashing.
	var hash uint64 = 14695981039346656037
	for index := 0; index < len(accountID); index++ {
		hash ^= uint64(accountID[index])
		hash *= 1099511628211
	}
	return &e.shards[hash%uint64(len(e.shards))]
}

func (e *Engine) action(score int) Action {
	switch {
	case score >= e.config.DenyThreshold:
		return Deny
	case score >= e.config.ChallengeThreshold:
		return Challenge
	case score >= e.config.ThrottleThreshold:
		return Throttle
	case score >= e.config.ObserveThreshold:
		return Observe
	default:
		return Allow
	}
}

func periodic(samples []sample, minimumIntervals int, maxMean time.Duration, maxCV float64) bool {
	if minimumIntervals < 2 || len(samples) < minimumIntervals+1 {
		return false
	}
	start := len(samples) - minimumIntervals - 1
	intervals := make([]float64, 0, minimumIntervals)
	for i := start + 1; i < len(samples); i++ {
		delta := samples[i].at.Sub(samples[i-1].at)
		if delta <= 0 {
			return false
		}
		intervals = append(intervals, float64(delta))
	}
	var sum float64
	for _, value := range intervals {
		sum += value
	}
	mean := sum / float64(len(intervals))
	if mean > float64(maxMean) {
		return false
	}
	var variance float64
	for _, value := range intervals {
		difference := value - mean
		variance += difference * difference
	}
	variance /= float64(len(intervals))
	coefficientOfVariation := math.Sqrt(variance) / mean
	return coefficientOfVariation <= maxCV
}
