package experiment

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/beejmaxx/http-bot-defense-lab/internal/behavior"
	"github.com/beejmaxx/http-bot-defense-lab/internal/evaluation"
	"github.com/beejmaxx/http-bot-defense-lab/internal/events"
	"github.com/beejmaxx/http-bot-defense-lab/internal/policy"
	"github.com/beejmaxx/http-bot-defense-lab/internal/simulator"
)

const DefaultThreshold = 60

type ScenarioSpec struct {
	Name                 string        `json:"name"`
	Description          string        `json:"description"`
	BotInterval          time.Duration `json:"bot_interval_ns"`
	TimingJitter         float64       `json:"timing_jitter"`
	BotRequests          int           `json:"bot_requests"`
	CoverTraffic         float64       `json:"cover_traffic"`
	DeviceRotationEvery  int           `json:"device_rotation_every"`
	NetworkRotationEvery int           `json:"network_rotation_every"`
	ClusterSize          int           `json:"cluster_size"`
	PowerUserIntensity   float64       `json:"power_user_intensity"`
}

type Projection struct {
	BotPrevalence      float64 `json:"bot_prevalence"`
	ProjectedPrecision float64 `json:"projected_precision"`
	ReviewCasesPer100K float64 `json:"review_cases_per_100k"`
}

type ThresholdResult struct {
	Threshold         int     `json:"threshold"`
	TruePositive      int     `json:"true_positive"`
	FalsePositive     int     `json:"false_positive"`
	TrueNegative      int     `json:"true_negative"`
	FalseNegative     int     `json:"false_negative"`
	Recall            float64 `json:"recall"`
	FalsePositiveRate float64 `json:"false_positive_rate"`
}

type Result struct {
	Scenario                     string            `json:"scenario"`
	Policy                       string            `json:"policy"`
	Accounts                     int               `json:"accounts"`
	Requests                     int               `json:"requests"`
	TruePositive                 int               `json:"true_positive"`
	FalsePositive                int               `json:"false_positive"`
	TrueNegative                 int               `json:"true_negative"`
	FalseNegative                int               `json:"false_negative"`
	Recall                       float64           `json:"recall"`
	FalsePositiveRate            float64           `json:"false_positive_rate"`
	AverageDetectionDelay        time.Duration     `json:"average_detection_delay_ns"`
	BotOrdersBeforeDetection     int               `json:"bot_orders_before_detection"`
	AverageOrdersBeforeDetection float64           `json:"average_orders_before_detection"`
	Thresholds                   []ThresholdResult `json:"thresholds"`
	Projections                  []Projection      `json:"projections"`
	FlaggedAccounts              []string          `json:"flagged_accounts"`
}

type Comparison struct {
	Scenario             string `json:"scenario"`
	ScoreDisagreements   int    `json:"score_disagreements"`
	ActionDisagreements  int    `json:"action_disagreements"`
	AccountDisagreements int    `json:"account_disagreements"`
}

type Suite struct {
	Seed        int64          `json:"seed"`
	GeneratedAt time.Time      `json:"generated_at"`
	Assumption  string         `json:"assumption"`
	Scenarios   []ScenarioSpec `json:"scenarios"`
	Results     []Result       `json:"results"`
	Comparisons []Comparison   `json:"comparisons"`
}

func DefaultScenarios() []ScenarioSpec {
	return []ScenarioSpec{
		{Name: "fixed-loop", Description: "Fast fixed timing", BotInterval: 500 * time.Millisecond, BotRequests: 60, ClusterSize: 1, PowerUserIntensity: 1},
		{Name: "moderate-jitter", Description: "Moderate timing randomization", BotInterval: 900 * time.Millisecond, TimingJitter: .35, BotRequests: 70, ClusterSize: 1, PowerUserIntensity: 1},
		{Name: "heavy-jitter", Description: "Wide jitter at reduced velocity", BotInterval: 3 * time.Second, TimingJitter: .80, BotRequests: 80, ClusterSize: 1, PowerUserIntensity: 1},
		{Name: "low-and-slow", Description: "Long low-rate automated session", BotInterval: 22 * time.Second, TimingJitter: .55, BotRequests: 100, ClusterSize: 1, PowerUserIntensity: 1},
		{Name: "cover-traffic", Description: "Automated orders mixed with reads", BotInterval: 4 * time.Second, TimingJitter: .60, BotRequests: 100, CoverTraffic: .45, ClusterSize: 1, PowerUserIntensity: 1},
		{Name: "rotating-identifiers", Description: "Device and network rotation", BotInterval: 4 * time.Second, TimingJitter: .60, BotRequests: 100, DeviceRotationEvery: 5, NetworkRotationEvery: 5, ClusterSize: 1, PowerUserIntensity: 1},
		{Name: "coordinated-cluster", Description: "Three accounts share a synchronized schedule", BotInterval: 12 * time.Second, TimingJitter: .35, BotRequests: 80, ClusterSize: 3, PowerUserIntensity: 1},
		{Name: "coordinated-rotating", Description: "Four synchronized accounts rotate weak identifiers", BotInterval: 12 * time.Second, TimingJitter: .35, BotRequests: 80, DeviceRotationEvery: 1, NetworkRotationEvery: 1, ClusterSize: 4, PowerUserIntensity: 1},
		{Name: "legitimate-surge", Description: "Power-user traffic is four times more intense", BotInterval: 3 * time.Second, TimingJitter: .65, BotRequests: 80, ClusterSize: 1, PowerUserIntensity: 4},
		{Name: "short-burst", Description: "Automation stops before long-window evidence matures", BotInterval: 450 * time.Millisecond, TimingJitter: .25, BotRequests: 20, ClusterSize: 1, PowerUserIntensity: 1},
	}
}

func Run(seed int64, specs []ScenarioSpec) Suite {
	if len(specs) == 0 {
		specs = DefaultScenarios()
	}
	suite := Suite{
		Seed:        seed,
		GeneratedAt: time.Date(2026, 8, 11, 0, 0, 0, 0, time.UTC),
		Assumption:  "Synthetic HTTP behavior tests policy mechanics; it does not estimate production efficacy.",
		Scenarios:   append([]ScenarioSpec(nil), specs...),
	}
	for index, spec := range specs {
		raw, truth := generate(seed+int64(index)*997, spec)
		baselineEvents := evaluateRequests(raw, policy.DefaultConfig())
		candidateEvents := evaluateRequests(raw, policy.CandidateConfig())
		baseline := summarize(spec.Name, baselineEvents, truth, behavior.DefaultConfig())
		candidate := summarize(spec.Name, candidateEvents, truth, behavior.CandidateConfig())
		suite.Results = append(suite.Results, baseline, candidate)
		suite.Comparisons = append(suite.Comparisons, compare(spec.Name, baselineEvents, candidateEvents, baseline, candidate))
	}
	return suite
}

func ProjectedPrecision(recall, falsePositiveRate, prevalence float64) float64 {
	denominator := recall*prevalence + falsePositiveRate*(1-prevalence)
	if denominator == 0 {
		return 0
	}
	return recall * prevalence / denominator
}

func summarize(name string, requests []events.Request, truth []events.Truth, behaviorConfig behavior.Config) Result {
	assessments := behavior.Analyze(requests, behaviorConfig)
	supplemental := behavior.SupplementalScores(assessments)
	report := evaluation.EvaluateWithScores(requests, truth, DefaultThreshold, supplemental)
	result := Result{
		Scenario:              name,
		Policy:                requests[0].Decision.Version,
		Accounts:              len(truth),
		Requests:              len(requests),
		TruePositive:          report.TruePositive,
		FalsePositive:         report.FalsePositive,
		TrueNegative:          report.TrueNegative,
		FalseNegative:         report.FalseNegative,
		Recall:                report.Recall,
		FalsePositiveRate:     report.FalsePositiveRate,
		AverageDetectionDelay: report.AverageDetectionDelay,
	}
	truthClass := make(map[string]string, len(truth))
	firstFlagged := make(map[string]time.Time)
	botCount := 0
	for _, item := range truth {
		truthClass[item.AccountID] = item.Class
		if item.Class == "bot" {
			botCount++
		}
	}
	for _, account := range report.Accounts {
		if account.Flagged {
			firstFlagged[account.AccountID] = account.FirstFlagged
			result.FlaggedAccounts = append(result.FlaggedAccounts, account.AccountID)
		}
	}
	for _, request := range requests {
		if truthClass[request.AccountID] != "bot" || request.Endpoint != "POST /v1/orders" {
			continue
		}
		flaggedAt, detected := firstFlagged[request.AccountID]
		if !detected || request.At.Before(flaggedAt) {
			result.BotOrdersBeforeDetection++
		}
	}
	if botCount > 0 {
		result.AverageOrdersBeforeDetection = float64(result.BotOrdersBeforeDetection) / float64(botCount)
	}
	for _, threshold := range []int{30, 40, 60, 80} {
		current := evaluation.EvaluateWithScores(requests, truth, threshold, supplemental)
		result.Thresholds = append(result.Thresholds, ThresholdResult{
			Threshold:         threshold,
			TruePositive:      current.TruePositive,
			FalsePositive:     current.FalsePositive,
			TrueNegative:      current.TrueNegative,
			FalseNegative:     current.FalseNegative,
			Recall:            current.Recall,
			FalsePositiveRate: current.FalsePositiveRate,
		})
	}
	for _, prevalence := range []float64{.001, .01, .05} {
		result.Projections = append(result.Projections, Projection{
			BotPrevalence:      prevalence,
			ProjectedPrecision: ProjectedPrecision(report.Recall, report.FalsePositiveRate, prevalence),
			ReviewCasesPer100K: 100000 * (prevalence*report.Recall + (1-prevalence)*report.FalsePositiveRate),
		})
	}
	return result
}

func compare(name string, baseline, candidate []events.Request, left, right Result) Comparison {
	comparison := Comparison{Scenario: name}
	for i := range baseline {
		if baseline[i].Decision.Score != candidate[i].Decision.Score {
			comparison.ScoreDisagreements++
		}
		if baseline[i].Decision.Action != candidate[i].Decision.Action {
			comparison.ActionDisagreements++
		}
	}
	leftFlagged := make(map[string]bool, len(left.FlaggedAccounts))
	for _, accountID := range left.FlaggedAccounts {
		leftFlagged[accountID] = true
	}
	for _, accountID := range right.FlaggedAccounts {
		if leftFlagged[accountID] {
			delete(leftFlagged, accountID)
		} else {
			comparison.AccountDisagreements++
		}
	}
	comparison.AccountDisagreements += len(leftFlagged)
	return comparison
}

func evaluateRequests(raw []simulator.ScheduledRequest, config policy.Config) []events.Request {
	engine := policy.New(config)
	result := make([]events.Request, 0, len(raw))
	for index, request := range raw {
		decision := engine.Evaluate(policy.Observation{
			At: request.At, AccountID: request.Identity.AccountID, SessionID: request.Identity.SessionID,
			DeviceID: request.Identity.DeviceID, NetworkID: request.Identity.NetworkID,
			Method: request.Method, Endpoint: request.Method + " " + request.Path,
		})
		result = append(result, events.Request{
			RequestID: fmt.Sprintf("experiment-%08d", index+1), At: request.At,
			AccountID: request.Identity.AccountID, SessionID: request.Identity.SessionID,
			DeviceID: request.Identity.DeviceID, NetworkID: request.Identity.NetworkID,
			Method: request.Method, Endpoint: request.Method + " " + request.Path, Status: 200,
			Decision: events.Decision{Version: engine.Version(), Action: string(decision.Action), Score: decision.Score, Reasons: decision.Reasons},
		})
	}
	return result
}

func generate(seed int64, spec ScenarioSpec) ([]simulator.ScheduledRequest, []events.Truth) {
	rng := rand.New(rand.NewSource(seed))
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	requests := make([]simulator.ScheduledRequest, 0)
	truth := make([]events.Truth, 0, 48)
	for account := 0; account < 24; account++ {
		identity := experimentIdentity(account)
		truth = append(truth, events.Truth{AccountID: identity.AccountID, Class: "legitimate", Profile: "casual-human"})
		at := start.Add(time.Duration(rng.Intn(30)) * time.Second)
		for sequence := 0; sequence < 24; sequence++ {
			method, path := http.MethodGet, "/v1/market/items"
			if sequence%9 == 5 {
				method, path = http.MethodPost, "/v1/orders"
			}
			requests = append(requests, simulator.ScheduledRequest{At: at, Identity: identity, Method: method, Path: path})
			at = at.Add(time.Duration(20+rng.Intn(51)) * time.Second)
		}
	}
	intensity := spec.PowerUserIntensity
	if intensity <= 0 {
		intensity = 1
	}
	for account := 0; account < 12; account++ {
		identity := experimentIdentity(24 + account)
		truth = append(truth, events.Truth{AccountID: identity.AccountID, Class: "legitimate", Profile: "power-human"})
		at := start.Add(time.Duration(rng.Intn(15)) * time.Second)
		for sequence := 0; sequence < 80; sequence++ {
			method, path := http.MethodGet, "/v1/market/items"
			if sequence%7 == 3 {
				method, path = http.MethodPost, "/v1/orders"
			} else if sequence%5 == 2 {
				path = "/v1/orders"
			}
			requests = append(requests, simulator.ScheduledRequest{At: at, Identity: identity, Method: method, Path: path})
			delta := time.Duration(float64(time.Duration(2_000+rng.Intn(10_000))*time.Millisecond) / intensity)
			at = at.Add(max(delta, 150*time.Millisecond))
		}
	}
	clusterSize := max(spec.ClusterSize, 1)
	for clusterStart := 0; clusterStart < 12; clusterStart += clusterSize {
		groupSize := min(clusterSize, 12-clusterStart)
		at := start.Add(time.Duration(rng.Intn(20)) * time.Second)
		for sequence := 0; sequence < spec.BotRequests; sequence++ {
			for member := 0; member < groupSize; member++ {
				account := clusterStart + member
				identity := experimentIdentity(36 + account)
				if clusterSize > 1 {
					identity.NetworkID = fmt.Sprintf("cluster-network-%02d", clusterStart/clusterSize)
				}
				if spec.DeviceRotationEvery > 0 {
					identity.DeviceID = fmt.Sprintf("rotating-device-%02d-%03d", account, sequence/spec.DeviceRotationEvery)
				}
				if spec.NetworkRotationEvery > 0 {
					identity.NetworkID = fmt.Sprintf("rotating-network-%02d-%03d", account, sequence/spec.NetworkRotationEvery)
				}
				method, path := http.MethodPost, "/v1/orders"
				if rng.Float64() < spec.CoverTraffic {
					method, path = http.MethodGet, "/v1/market/items"
				}
				requests = append(requests, simulator.ScheduledRequest{At: at.Add(time.Duration(member) * 40 * time.Millisecond), Identity: identity, Method: method, Path: path})
			}
			jitter := (rng.Float64()*2 - 1) * spec.TimingJitter
			delta := time.Duration(float64(spec.BotInterval) * (1 + jitter))
			at = at.Add(max(delta, 50*time.Millisecond))
		}
	}
	for account := 0; account < 12; account++ {
		identity := experimentIdentity(36 + account)
		truth = append(truth, events.Truth{AccountID: identity.AccountID, Class: "bot", Profile: spec.Name})
	}
	sort.SliceStable(requests, func(i, j int) bool {
		if requests[i].At.Equal(requests[j].At) {
			return requests[i].Identity.AccountID < requests[j].Identity.AccountID
		}
		return requests[i].At.Before(requests[j].At)
	})
	sort.Slice(truth, func(i, j int) bool { return truth[i].AccountID < truth[j].AccountID })
	return requests, truth
}

func experimentIdentity(index int) simulator.Identity {
	suffix := fmt.Sprintf("%04d", index)
	return simulator.Identity{AccountID: "account-" + suffix, SessionID: "session-" + suffix, DeviceID: "device-" + suffix, NetworkID: "network-" + suffix}
}

func Write(outputDirectory string, suite Suite) error {
	if err := os.MkdirAll(outputDirectory, 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	if err := writeJSON(filepath.Join(outputDirectory, "suite.json"), suite); err != nil {
		return err
	}
	if err := writeCSV(filepath.Join(outputDirectory, "results.csv"), suite.Results); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(outputDirectory, "report.md"), []byte(markdown(suite)), 0o644)
}

func writeJSON(path string, value any) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func writeCSV(path string, results []Result) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	writer := csv.NewWriter(file)
	defer writer.Flush()
	_ = writer.Write([]string{"scenario", "policy", "tp", "fp", "tn", "fn", "recall", "false_positive_rate", "average_detection_delay_seconds", "bot_orders_before_detection"})
	for _, result := range results {
		_ = writer.Write([]string{result.Scenario, result.Policy, strconv.Itoa(result.TruePositive), strconv.Itoa(result.FalsePositive), strconv.Itoa(result.TrueNegative), strconv.Itoa(result.FalseNegative), fmt.Sprintf("%.6f", result.Recall), fmt.Sprintf("%.6f", result.FalsePositiveRate), fmt.Sprintf("%.3f", result.AverageDetectionDelay.Seconds()), strconv.Itoa(result.BotOrdersBeforeDetection)})
	}
	return writer.Error()
}

func markdown(suite Suite) string {
	var builder strings.Builder
	builder.WriteString("# Adversarial experiment report\n\n")
	fmt.Fprintf(&builder, "Seed: `%d`. %s\n\n", suite.Seed, suite.Assumption)
	builder.WriteString("| Scenario | Policy | TP | FP | FN | Recall | FPR | Avg bot orders before detection |\n| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |\n")
	for _, result := range suite.Results {
		fmt.Fprintf(&builder, "| %s | %s | %d | %d | %d | %.1f%% | %.3f%% | %.1f |\n", result.Scenario, result.Policy, result.TruePositive, result.FalsePositive, result.FalseNegative, result.Recall*100, result.FalsePositiveRate*100, result.AverageOrdersBeforeDetection)
	}
	builder.WriteString("\n## Shadow-policy disagreements\n\n| Scenario | Score | Action | Account outcomes |\n| --- | ---: | ---: | ---: |\n")
	for _, comparison := range suite.Comparisons {
		fmt.Fprintf(&builder, "| %s | %d | %d | %d |\n", comparison.Scenario, comparison.ScoreDisagreements, comparison.ActionDisagreements, comparison.AccountDisagreements)
	}
	builder.WriteString("\nProjected precision is included in `suite.json` at 0.1%, 1%, and 5% bot prevalence. A zero observed FPR in this small synthetic population must not be read as a production zero.\n")
	return builder.String()
}
