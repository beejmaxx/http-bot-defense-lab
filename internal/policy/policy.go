package policy

import (
	"math"
	"sort"
	"sync"
	"sync/atomic"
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
	ReasonOrderCadenceHigh      = "ORDER_CADENCE_HIGH"
	ReasonTargetSynchronization = "TARGET_SYNCHRONIZATION_HIGH"
)

type Observation struct {
	ObservationID string
	At            time.Time
	AccountID     string
	SessionID     string
	DeviceID      string
	NetworkID     string
	Method        string
	Endpoint      string
	TargetID      string
	Side          string
}

type Decision struct {
	Action  Action   `json:"action"`
	Score   int      `json:"score"`
	Reasons []string `json:"reasons,omitempty"`
}

type Config struct {
	Version                        string
	RateWindow                     time.Duration
	HighRequestCount               int
	ExtremeOrderCount              int
	CadenceWindow                  time.Duration
	CadenceOrderCount              int
	PairWindow                     time.Duration
	PairMinimumCount               int
	CoordinationWindow             time.Duration
	CoordinationAccounts           int
	MaxCoordinationTargetsPerShard int
	MaxCoordinationEventsPerTarget int
	PeriodicitySamples             int
	PeriodicityMaxMean             time.Duration
	PeriodicityMaxCV               float64
	ContinuousSession              time.Duration
	ContinuousMaxIdle              time.Duration
	ObserveThreshold               int
	ThrottleThreshold              int
	ChallengeThreshold             int
	DenyThreshold                  int
	MaxSamplesPerAccount           int
	AccountTTL                     time.Duration
	MaxAccountsPerShard            int
	Shards                         int
}

func DefaultConfig() Config {
	return Config{
		Version:                        "policy-v1",
		RateWindow:                     10 * time.Second,
		HighRequestCount:               24,
		ExtremeOrderCount:              12,
		CadenceWindow:                  60 * time.Second,
		CadenceOrderCount:              0,
		PairWindow:                     3 * time.Second,
		PairMinimumCount:               0,
		CoordinationWindow:             20 * time.Second,
		CoordinationAccounts:           0,
		MaxCoordinationTargetsPerShard: 256,
		MaxCoordinationEventsPerTarget: 64,
		PeriodicitySamples:             9,
		PeriodicityMaxMean:             2 * time.Second,
		PeriodicityMaxCV:               0.08,
		ContinuousSession:              2 * time.Hour,
		ContinuousMaxIdle:              10 * time.Minute,
		ObserveThreshold:               40,
		ThrottleThreshold:              60,
		ChallengeThreshold:             80,
		DenyThreshold:                  100,
		MaxSamplesPerAccount:           512,
		AccountTTL:                     30 * time.Minute,
		MaxAccountsPerShard:            4096,
		Shards:                         64,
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

// CadenceCandidateConfig is the first mitigation attempted after adaptive
// replay. It remains executable because its legitimate-user impact is part of
// the experiment record; it is not an approved policy.
func CadenceCandidateConfig() Config {
	config := CandidateConfig()
	config.Version = "policy-v3-cadence"
	config.CadenceWindow = 3 * time.Minute
	config.CadenceOrderCount = 12
	config.PairMinimumCount = 4
	return config
}

// AdversarialCandidateConfig adds one auditable cross-account hypothesis learned
// from adaptive replay. It is a local experiment, not an approved policy.
func AdversarialCandidateConfig() Config {
	config := CandidateConfig()
	config.Version = "policy-v4-coordination"
	config.CoordinationAccounts = 4
	config.CoordinationWindow = 20 * time.Second
	return config
}

type sample struct {
	id       string
	at       time.Time
	endpoint string
}

type accountState struct {
	samples         []sample
	decisions       map[string]Decision
	continuousStart time.Time
	lastAt          time.Time
}

type accountShard struct {
	mu         sync.Mutex
	accounts   map[string]*accountState
	admissions uint64
}

type targetState struct {
	accounts map[string]time.Time
	lastAt   time.Time
}

type coordinationShard struct {
	mu      sync.Mutex
	targets map[string]*targetState
}

// Engine is an explainable request-time scorer. Samples and account cardinality
// are bounded independently; durable and cross-account features belong in the
// asynchronous path.
type Engine struct {
	config                Config
	resetMu               sync.RWMutex
	shards                []accountShard
	coordination          []coordinationShard
	expiredAccounts       atomic.Uint64
	capacityEvictions     atomic.Uint64
	duplicateObservations atomic.Uint64
	normalizedLateEvents  atomic.Uint64
	coordinationEvictions atomic.Uint64
	normalizedLateTargets atomic.Uint64
}

// Stats is a point-in-time view of bounded scorer state and lifecycle events.
// Counters reset when Reset is called.
type Stats struct {
	ActiveAccounts             int    `json:"active_accounts"`
	ActiveSamples              int    `json:"active_samples"`
	MaximumAccounts            int    `json:"maximum_accounts"`
	ExpiredAccounts            uint64 `json:"expired_accounts"`
	CapacityEvictions          uint64 `json:"capacity_evictions"`
	DuplicateObservations      uint64 `json:"duplicate_observations"`
	NormalizedLateObservations uint64 `json:"normalized_late_observations"`
	ActiveCoordinationTargets  int    `json:"active_coordination_targets"`
	ActiveCoordinationEvents   int    `json:"active_coordination_events"`
	MaximumCoordinationTargets int    `json:"maximum_coordination_targets"`
	CoordinationEvictions      uint64 `json:"coordination_evictions"`
	NormalizedLateTargets      uint64 `json:"normalized_late_targets"`
}

// ConfigSnapshot exposes non-secret bounds for operational inspection and
// evidence capture without allowing callers to mutate a live engine.
type ConfigSnapshot struct {
	Version                        string        `json:"version"`
	Shards                         int           `json:"shards"`
	MaxSamplesPerAccount           int           `json:"max_samples_per_account"`
	AccountTTL                     time.Duration `json:"account_ttl"`
	MaxAccountsPerShard            int           `json:"max_accounts_per_shard"`
	CoordinationWindow             time.Duration `json:"coordination_window"`
	CoordinationAccounts           int           `json:"coordination_accounts"`
	MaxCoordinationTargetsPerShard int           `json:"max_coordination_targets_per_shard"`
	MaxCoordinationEventsPerTarget int           `json:"max_coordination_events_per_target"`
}

func New(config Config) *Engine {
	if config.Version == "" {
		config.Version = "unversioned"
	}
	if config.Shards <= 0 {
		config.Shards = 64
	}
	if config.MaxSamplesPerAccount <= 0 {
		config.MaxSamplesPerAccount = 512
	}
	if config.AccountTTL <= 0 {
		config.AccountTTL = 30 * time.Minute
	}
	if config.MaxAccountsPerShard <= 0 {
		config.MaxAccountsPerShard = 4096
	}
	if config.CoordinationWindow <= 0 {
		config.CoordinationWindow = 20 * time.Second
	}
	if config.MaxCoordinationTargetsPerShard <= 0 {
		config.MaxCoordinationTargetsPerShard = 256
	}
	if config.MaxCoordinationEventsPerTarget <= 0 {
		config.MaxCoordinationEventsPerTarget = 64
	}
	if config.CoordinationAccounts > config.MaxCoordinationEventsPerTarget {
		config.CoordinationAccounts = config.MaxCoordinationEventsPerTarget
	}
	engine := &Engine{
		config:       config,
		shards:       make([]accountShard, config.Shards),
		coordination: make([]coordinationShard, config.Shards),
	}
	for index := range engine.shards {
		engine.shards[index].accounts = make(map[string]*accountState)
		engine.coordination[index].targets = make(map[string]*targetState)
	}
	return engine
}

func (e *Engine) Version() string { return e.config.Version }

func (e *Engine) Config() ConfigSnapshot {
	return ConfigSnapshot{
		Version:                        e.config.Version,
		Shards:                         e.config.Shards,
		MaxSamplesPerAccount:           e.config.MaxSamplesPerAccount,
		AccountTTL:                     e.config.AccountTTL,
		MaxAccountsPerShard:            e.config.MaxAccountsPerShard,
		CoordinationWindow:             e.config.CoordinationWindow,
		CoordinationAccounts:           e.config.CoordinationAccounts,
		MaxCoordinationTargetsPerShard: e.config.MaxCoordinationTargetsPerShard,
		MaxCoordinationEventsPerTarget: e.config.MaxCoordinationEventsPerTarget,
	}
}

// Reset discards all online state. It exists for deterministic local replay and
// test isolation; production policy changes should use versioned engine swaps.
func (e *Engine) Reset() {
	e.resetMu.Lock()
	defer e.resetMu.Unlock()
	for index := range e.shards {
		shard := &e.shards[index]
		shard.mu.Lock()
		shard.accounts = make(map[string]*accountState)
		shard.admissions = 0
		shard.mu.Unlock()
	}
	for index := range e.coordination {
		shard := &e.coordination[index]
		shard.mu.Lock()
		shard.targets = make(map[string]*targetState)
		shard.mu.Unlock()
	}
	e.expiredAccounts.Store(0)
	e.capacityEvictions.Store(0)
	e.duplicateObservations.Store(0)
	e.normalizedLateEvents.Store(0)
	e.coordinationEvictions.Store(0)
	e.normalizedLateTargets.Store(0)
}

func (e *Engine) Stats() Stats {
	e.resetMu.RLock()
	defer e.resetMu.RUnlock()
	stats := Stats{
		MaximumAccounts:            len(e.shards) * e.config.MaxAccountsPerShard,
		MaximumCoordinationTargets: len(e.coordination) * e.config.MaxCoordinationTargetsPerShard,
	}
	for index := range e.shards {
		shard := &e.shards[index]
		shard.mu.Lock()
		stats.ActiveAccounts += len(shard.accounts)
		for _, state := range shard.accounts {
			stats.ActiveSamples += len(state.samples)
		}
		shard.mu.Unlock()
	}
	for index := range e.coordination {
		shard := &e.coordination[index]
		shard.mu.Lock()
		stats.ActiveCoordinationTargets += len(shard.targets)
		for _, target := range shard.targets {
			stats.ActiveCoordinationEvents += len(target.accounts)
		}
		shard.mu.Unlock()
	}
	stats.ExpiredAccounts = e.expiredAccounts.Load()
	stats.CapacityEvictions = e.capacityEvictions.Load()
	stats.DuplicateObservations = e.duplicateObservations.Load()
	stats.NormalizedLateObservations = e.normalizedLateEvents.Load()
	stats.CoordinationEvictions = e.coordinationEvictions.Load()
	stats.NormalizedLateTargets = e.normalizedLateTargets.Load()
	return stats
}

func (e *Engine) Evaluate(observation Observation) Decision {
	if observation.AccountID == "" || observation.SessionID == "" {
		return Decision{
			Action:  Deny,
			Score:   100,
			Reasons: []string{ReasonIdentityMissing},
		}
	}
	e.resetMu.RLock()
	defer e.resetMu.RUnlock()
	shard := e.shardFor(observation.AccountID)
	shard.mu.Lock()
	defer shard.mu.Unlock()
	state := shard.accounts[observation.AccountID]
	if state != nil && !state.lastAt.IsZero() && observation.At.After(state.lastAt) &&
		observation.At.Sub(state.lastAt) > e.config.AccountTTL {
		delete(shard.accounts, observation.AccountID)
		e.expiredAccounts.Add(1)
		state = nil
	}
	if state == nil {
		shard.admissions++
		if len(shard.accounts) >= e.config.MaxAccountsPerShard || shard.admissions%64 == 0 {
			e.expireIdleAccounts(shard, observation.At)
		}
		if len(shard.accounts) >= e.config.MaxAccountsPerShard {
			e.evictOldestAccount(shard)
		}
		state = &accountState{
			continuousStart: observation.At,
			decisions:       make(map[string]Decision),
		}
		shard.accounts[observation.AccountID] = state
	}
	if observation.ObservationID != "" {
		if decision, ok := state.decisions[observation.ObservationID]; ok {
			e.duplicateObservations.Add(1)
			return cloneDecision(decision)
		}
	}

	effectiveAt := observation.At
	if !state.lastAt.IsZero() && effectiveAt.Before(state.lastAt) {
		// Server timestamps can be captured before a same-account request obtains
		// its shard lock. Preserve arrival-order state and rate counts without
		// letting negative intervals corrupt windows or periodicity.
		effectiveAt = state.lastAt
		e.normalizedLateEvents.Add(1)
	}
	if !state.lastAt.IsZero() && effectiveAt.Sub(state.lastAt) > e.config.ContinuousMaxIdle {
		state.continuousStart = effectiveAt
	}
	coordinationTriggered := e.observeCoordination(observation, effectiveAt)
	state.lastAt = effectiveAt
	state.samples = append(state.samples, sample{
		id: observation.ObservationID, at: effectiveAt, endpoint: observation.Endpoint,
	})
	if len(state.samples) > e.config.MaxSamplesPerAccount {
		removed := state.samples[:len(state.samples)-e.config.MaxSamplesPerAccount]
		for _, old := range removed {
			if old.id != "" {
				delete(state.decisions, old.id)
			}
		}
		copy(state.samples, state.samples[len(state.samples)-e.config.MaxSamplesPerAccount:])
		state.samples = state.samples[:e.config.MaxSamplesPerAccount]
	}

	windowStart := effectiveAt.Add(-e.config.RateWindow)
	cadenceWindowStart := effectiveAt.Add(-e.config.CadenceWindow)
	totalInWindow := 0
	ordersInWindow := 0
	ordersInCadenceWindow := 0
	pairedIntervals := 0
	for i := len(state.samples) - 1; i >= 0; i-- {
		current := state.samples[i]
		if current.at.Before(cadenceWindowStart) {
			break
		}
		if current.endpoint == "POST /v1/orders" {
			ordersInCadenceWindow++
		}
		if !current.at.Before(windowStart) {
			totalInWindow++
			if current.endpoint == "POST /v1/orders" {
				ordersInWindow++
			}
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
	cadenceTriggered := e.config.CadenceOrderCount > 0 && ordersInCadenceWindow >= e.config.CadenceOrderCount
	if e.config.PairMinimumCount > 0 {
		var previousOrder time.Time
		for _, current := range state.samples {
			if current.endpoint != "POST /v1/orders" {
				continue
			}
			if !previousOrder.IsZero() && current.at.Sub(previousOrder) <= e.config.PairWindow {
				pairedIntervals++
			}
			previousOrder = current.at
		}
		if pairedIntervals >= e.config.PairMinimumCount {
			cadenceTriggered = true
		}
	}
	if cadenceTriggered {
		score += 65
		reasons = append(reasons, ReasonOrderCadenceHigh)
	}
	if coordinationTriggered {
		score += 100
		reasons = append(reasons, ReasonTargetSynchronization)
	}
	if periodic(state.samples, e.config.PeriodicitySamples, e.config.PeriodicityMaxMean, e.config.PeriodicityMaxCV) {
		score += 35
		reasons = append(reasons, ReasonTimingPeriodicityHigh)
	}
	if effectiveAt.Sub(state.continuousStart) >= e.config.ContinuousSession {
		score += 30
		reasons = append(reasons, ReasonContinuousOperation)
	}
	if score > 100 {
		score = 100
	}

	sort.Strings(reasons)
	decision := Decision{Action: e.action(score), Score: score, Reasons: reasons}
	if observation.ObservationID != "" {
		state.decisions[observation.ObservationID] = cloneDecision(decision)
	}
	return decision
}

func (e *Engine) observeCoordination(observation Observation, at time.Time) bool {
	if e.config.CoordinationAccounts <= 0 || observation.TargetID == "" ||
		(observation.Side != "buy" && observation.Side != "sell") ||
		observation.Endpoint != "POST /v1/orders" {
		return false
	}
	key := observation.TargetID + "\x00" + observation.Side
	shard := e.coordinationShardFor(key)
	shard.mu.Lock()
	defer shard.mu.Unlock()
	target := shard.targets[key]
	if target == nil {
		if len(shard.targets) >= e.config.MaxCoordinationTargetsPerShard {
			e.evictOldestCoordinationTarget(shard)
		}
		target = &targetState{accounts: make(map[string]time.Time)}
		shard.targets[key] = target
	}
	if !target.lastAt.IsZero() && at.Before(target.lastAt) {
		// Requests for different accounts can also reach this keyed lock in a
		// different order than their timestamps. Apply the same explicit
		// arrival-order normalization used for per-account state.
		at = target.lastAt
		e.normalizedLateTargets.Add(1)
	}
	target.lastAt = at
	cutoff := at.Add(-e.config.CoordinationWindow)
	for accountID, seenAt := range target.accounts {
		if seenAt.Before(cutoff) {
			delete(target.accounts, accountID)
		}
	}
	if _, exists := target.accounts[observation.AccountID]; !exists &&
		len(target.accounts) >= e.config.MaxCoordinationEventsPerTarget {
		e.evictOldestCoordinationAccount(target)
	}
	target.accounts[observation.AccountID] = at
	return len(target.accounts) >= e.config.CoordinationAccounts
}

func (e *Engine) evictOldestCoordinationAccount(target *targetState) {
	oldestID := ""
	var oldestAt time.Time
	for accountID, seenAt := range target.accounts {
		if oldestID == "" || seenAt.Before(oldestAt) ||
			(seenAt.Equal(oldestAt) && accountID < oldestID) {
			oldestID = accountID
			oldestAt = seenAt
		}
	}
	delete(target.accounts, oldestID)
}

func (e *Engine) evictOldestCoordinationTarget(shard *coordinationShard) {
	oldestKey := ""
	var oldestAt time.Time
	for key, target := range shard.targets {
		if oldestKey == "" || target.lastAt.Before(oldestAt) ||
			(target.lastAt.Equal(oldestAt) && key < oldestKey) {
			oldestKey = key
			oldestAt = target.lastAt
		}
	}
	if oldestKey != "" {
		delete(shard.targets, oldestKey)
		e.coordinationEvictions.Add(1)
	}
}

func (e *Engine) expireIdleAccounts(shard *accountShard, at time.Time) {
	for accountID, state := range shard.accounts {
		if !state.lastAt.IsZero() && at.After(state.lastAt) && at.Sub(state.lastAt) > e.config.AccountTTL {
			delete(shard.accounts, accountID)
			e.expiredAccounts.Add(1)
		}
	}
}

func (e *Engine) evictOldestAccount(shard *accountShard) {
	oldestID := ""
	var oldestAt time.Time
	for accountID, state := range shard.accounts {
		if oldestID == "" || state.lastAt.Before(oldestAt) ||
			(state.lastAt.Equal(oldestAt) && accountID < oldestID) {
			oldestID = accountID
			oldestAt = state.lastAt
		}
	}
	if oldestID != "" {
		delete(shard.accounts, oldestID)
		e.capacityEvictions.Add(1)
	}
}

func cloneDecision(decision Decision) Decision {
	decision.Reasons = append([]string(nil), decision.Reasons...)
	return decision
}

func (e *Engine) shardFor(accountID string) *accountShard {
	// FNV-1a without an allocating hash object. Account IDs need stable
	// distribution across locks, not cryptographic hashing.
	return &e.shards[stableHash(accountID)%uint64(len(e.shards))]
}

func (e *Engine) coordinationShardFor(key string) *coordinationShard {
	return &e.coordination[stableHash(key)%uint64(len(e.coordination))]
}

func stableHash(value string) uint64 {
	var hash uint64 = 14695981039346656037
	for index := 0; index < len(value); index++ {
		hash ^= uint64(value[index])
		hash *= 1099511628211
	}
	return hash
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
