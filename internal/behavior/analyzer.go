package behavior

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/beejmaxx/http-bot-defense-lab/internal/evaluation"
	"github.com/beejmaxx/http-bot-defense-lab/internal/events"
)

const (
	ReasonOrderActionDominance     = "ORDER_ACTION_DOMINANCE"
	ReasonLongActiveSession        = "LONG_ACTIVE_SESSION"
	ReasonCoordinatedActions       = "COORDINATED_ACTIONS"
	ReasonDeviceAccountFanout      = "DEVICE_ACCOUNT_FANOUT"
	ReasonCrossNetworkCoordination = "CROSS_NETWORK_COORDINATION"
)

type Config struct {
	MinimumDominanceRequests int
	OrderDominanceRatio      float64
	MinimumLongSessionEvents int
	LongSession              time.Duration
	SynchronizedActions      int
	SynchronizationTolerance time.Duration
	DeviceAccountFanout      int
	CrossNetworkCoordination bool
	CrossNetworkMinPeers     int
}

// CandidateConfig enables a shadow-only hypothesis for highly synchronized
// accounts even when device and network identifiers rotate. Requiring two
// correlated peers prevents a single coincidental pair from contributing.
func CandidateConfig() Config {
	config := DefaultConfig()
	config.MinimumLongSessionEvents = 45
	config.LongSession = 20 * time.Minute
	config.CrossNetworkCoordination = true
	config.CrossNetworkMinPeers = 2
	return config
}

func DefaultConfig() Config {
	return Config{
		MinimumDominanceRequests: 30,
		OrderDominanceRatio:      0.70,
		MinimumLongSessionEvents: 60,
		LongSession:              25 * time.Minute,
		SynchronizedActions:      20,
		SynchronizationTolerance: 250 * time.Millisecond,
		DeviceAccountFanout:      3,
	}
}

type Assessment struct {
	AccountID       string        `json:"account_id"`
	At              time.Time     `json:"at"`
	Score           int           `json:"score"`
	Reasons         []string      `json:"reasons,omitempty"`
	RequestCount    int           `json:"request_count"`
	OrderCount      int           `json:"order_count"`
	ActiveDuration  time.Duration `json:"active_duration_ns"`
	NetworkAccounts int           `json:"network_accounts"`
	DeviceAccounts  int           `json:"device_accounts"`
}

type accountStats struct {
	first      time.Time
	last       time.Time
	requests   int
	orders     int
	networkIDs map[string]struct{}
	deviceIDs  map[string]struct{}
	orderTimes []time.Time
}

// Analyze performs truth-independent, offline correlation over HTTP events.
// Network sharing alone contributes no score: households, universities, VPNs,
// and carrier NAT make it weak evidence without synchronized behavior.
func Analyze(requests []events.Request, config Config) []Assessment {
	stats := make(map[string]*accountStats)
	networkAccounts := make(map[string]map[string]struct{})
	deviceAccounts := make(map[string]map[string]struct{})
	for _, request := range requests {
		if request.AccountID == "" {
			continue
		}
		current := stats[request.AccountID]
		if current == nil {
			current = &accountStats{
				networkIDs: make(map[string]struct{}),
				deviceIDs:  make(map[string]struct{}),
			}
			stats[request.AccountID] = current
		}
		if current.first.IsZero() || request.At.Before(current.first) {
			current.first = request.At
		}
		if current.last.IsZero() || request.At.After(current.last) {
			current.last = request.At
		}
		current.requests++
		if request.Endpoint == "POST /v1/orders" {
			current.orders++
			current.orderTimes = append(current.orderTimes, request.At)
		}
		if request.NetworkID != "" {
			current.networkIDs[request.NetworkID] = struct{}{}
			addEntityAccount(networkAccounts, request.NetworkID, request.AccountID)
		}
		if request.DeviceID != "" {
			current.deviceIDs[request.DeviceID] = struct{}{}
			addEntityAccount(deviceAccounts, request.DeviceID, request.AccountID)
		}
	}

	coordinated := coordinatedAccounts(stats, networkAccounts, config)
	crossNetwork := map[string]bool{}
	if config.CrossNetworkCoordination {
		crossNetwork = crossNetworkCoordinatedAccounts(stats, config)
	}
	result := make([]Assessment, 0, len(stats))
	for accountID, current := range stats {
		assessment := Assessment{
			AccountID:      accountID,
			At:             current.last,
			RequestCount:   current.requests,
			OrderCount:     current.orders,
			ActiveDuration: current.last.Sub(current.first),
		}
		if current.requests >= config.MinimumDominanceRequests && float64(current.orders)/float64(current.requests) >= config.OrderDominanceRatio {
			assessment.Score += 30
			assessment.Reasons = append(assessment.Reasons, ReasonOrderActionDominance)
		}
		if current.requests >= config.MinimumLongSessionEvents && assessment.ActiveDuration >= config.LongSession {
			assessment.Score += 35
			assessment.Reasons = append(assessment.Reasons, ReasonLongActiveSession)
		}
		if coordinated[accountID] {
			assessment.Score += 45
			assessment.Reasons = append(assessment.Reasons, ReasonCoordinatedActions)
		}
		if crossNetwork[accountID] && !coordinated[accountID] {
			assessment.Score += 45
			assessment.Reasons = append(assessment.Reasons, ReasonCrossNetworkCoordination)
		}
		assessment.NetworkAccounts = maximumFanout(current.networkIDs, networkAccounts)
		assessment.DeviceAccounts = maximumFanout(current.deviceIDs, deviceAccounts)
		if assessment.DeviceAccounts >= config.DeviceAccountFanout {
			assessment.Score += 30
			assessment.Reasons = append(assessment.Reasons, ReasonDeviceAccountFanout)
		}
		if assessment.Score > 100 {
			assessment.Score = 100
		}
		sort.Strings(assessment.Reasons)
		result = append(result, assessment)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].AccountID < result[j].AccountID })
	return result
}

func crossNetworkCoordinatedAccounts(stats map[string]*accountStats, config Config) map[string]bool {
	peers := make(map[string]int)
	accounts := make([]string, 0, len(stats))
	for accountID := range stats {
		accounts = append(accounts, accountID)
		sort.Slice(stats[accountID].orderTimes, func(i, j int) bool {
			return stats[accountID].orderTimes[i].Before(stats[accountID].orderTimes[j])
		})
	}
	sort.Strings(accounts)
	for i := 0; i < len(accounts); i++ {
		for j := i + 1; j < len(accounts); j++ {
			if synchronizedCount(stats[accounts[i]].orderTimes, stats[accounts[j]].orderTimes, config.SynchronizationTolerance) >= config.SynchronizedActions {
				peers[accounts[i]]++
				peers[accounts[j]]++
			}
		}
	}
	result := make(map[string]bool)
	for accountID, count := range peers {
		if count >= config.CrossNetworkMinPeers {
			result[accountID] = true
		}
	}
	return result
}

func SupplementalScores(assessments []Assessment) []evaluation.SupplementalScore {
	result := make([]evaluation.SupplementalScore, 0, len(assessments))
	for _, assessment := range assessments {
		result = append(result, evaluation.SupplementalScore{
			AccountID: assessment.AccountID,
			Score:     assessment.Score,
			At:        assessment.At,
			Source:    "asynchronous-behavior",
		})
	}
	return result
}

func WriteAssessments(path string, assessments []Assessment) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create assessment directory: %w", err)
	}
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create assessment file: %w", err)
	}
	defer file.Close()
	encoder := json.NewEncoder(file)
	for _, assessment := range assessments {
		if err := encoder.Encode(assessment); err != nil {
			return fmt.Errorf("encode assessment: %w", err)
		}
	}
	return nil
}

func ReadAssessments(reader io.Reader) ([]Assessment, error) {
	decoder := json.NewDecoder(reader)
	var result []Assessment
	for {
		var assessment Assessment
		if err := decoder.Decode(&assessment); err != nil {
			if err == io.EOF {
				return result, nil
			}
			return nil, fmt.Errorf("decode assessment: %w", err)
		}
		result = append(result, assessment)
	}
}

func addEntityAccount(index map[string]map[string]struct{}, entityID, accountID string) {
	accounts := index[entityID]
	if accounts == nil {
		accounts = make(map[string]struct{})
		index[entityID] = accounts
	}
	accounts[accountID] = struct{}{}
}

func maximumFanout(entities map[string]struct{}, index map[string]map[string]struct{}) int {
	maximum := 0
	for entityID := range entities {
		if len(index[entityID]) > maximum {
			maximum = len(index[entityID])
		}
	}
	return maximum
}

func coordinatedAccounts(stats map[string]*accountStats, networkAccounts map[string]map[string]struct{}, config Config) map[string]bool {
	result := make(map[string]bool)
	for _, accountSet := range networkAccounts {
		if len(accountSet) < 2 {
			continue
		}
		accounts := make([]string, 0, len(accountSet))
		for accountID := range accountSet {
			accounts = append(accounts, accountID)
			sort.Slice(stats[accountID].orderTimes, func(i, j int) bool {
				return stats[accountID].orderTimes[i].Before(stats[accountID].orderTimes[j])
			})
		}
		for i := 0; i < len(accounts); i++ {
			for j := i + 1; j < len(accounts); j++ {
				if synchronizedCount(stats[accounts[i]].orderTimes, stats[accounts[j]].orderTimes, config.SynchronizationTolerance) >= config.SynchronizedActions {
					result[accounts[i]] = true
					result[accounts[j]] = true
				}
			}
		}
	}
	return result
}

func synchronizedCount(left, right []time.Time, tolerance time.Duration) int {
	i, j, count := 0, 0, 0
	for i < len(left) && j < len(right) {
		difference := left[i].Sub(right[j])
		switch {
		case difference < -tolerance:
			i++
		case difference > tolerance:
			j++
		default:
			count++
			i++
			j++
		}
	}
	return count
}
