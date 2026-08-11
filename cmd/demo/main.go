package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"

	"github.com/beejmaxx/http-bot-defense-lab/internal/api"
	"github.com/beejmaxx/http-bot-defense-lab/internal/behavior"
	clockpkg "github.com/beejmaxx/http-bot-defense-lab/internal/clock"
	"github.com/beejmaxx/http-bot-defense-lab/internal/evaluation"
	"github.com/beejmaxx/http-bot-defense-lab/internal/events"
	"github.com/beejmaxx/http-bot-defense-lab/internal/policy"
	"github.com/beejmaxx/http-bot-defense-lab/internal/simulator"
)

func main() {
	seed := flag.Int64("seed", 42, "deterministic scenario seed")
	outputDirectory := flag.String("out", "artifacts/demo", "generated artifact directory")
	flag.Parse()

	if err := run(*seed, *outputDirectory); err != nil {
		log.Fatal(err)
	}
}

func run(seed int64, outputDirectory string) error {
	scenario := simulator.DemoScenario(seed, simulator.DefaultDemoOptions())
	manualClock := clockpkg.NewManual(scenario.Start)
	memoryRecorder := &events.MemoryRecorder{}
	eventPath := filepath.Join(outputDirectory, "requests.jsonl")
	truthPath := filepath.Join(outputDirectory, "truth.jsonl")
	assessmentPath := filepath.Join(outputDirectory, "assessments.jsonl")
	jsonRecorder, err := events.NewJSONLRecorder(eventPath)
	if err != nil {
		return err
	}
	server := api.New(api.Options{
		Clock:        manualClock,
		Recorder:     events.NewMultiRecorder(memoryRecorder, jsonRecorder),
		Policy:       policy.New(policy.DefaultConfig()),
		ShadowPolicy: policy.New(policy.CandidateConfig()),
	})
	httpServer := httptest.NewServer(server.Handler())
	defer httpServer.Close()

	runner := simulator.Runner{
		BaseURL: httpServer.URL,
		Client:  httpServer.Client(),
		Clock:   manualClock,
	}
	results, err := runner.Run(context.Background(), scenario)
	if err != nil {
		_ = jsonRecorder.Close()
		return err
	}
	if err := jsonRecorder.Close(); err != nil {
		return err
	}
	if err := events.WriteTruth(truthPath, scenario.Truth); err != nil {
		return err
	}

	recorded := memoryRecorder.Events()
	baselineReport := evaluation.Evaluate(recorded, scenario.Truth, 60)
	assessments := behavior.Analyze(recorded, behavior.DefaultConfig())
	if err := behavior.WriteAssessments(assessmentPath, assessments); err != nil {
		return err
	}
	combinedReport := evaluation.EvaluateWithScores(
		recorded,
		scenario.Truth,
		60,
		behavior.SupplementalScores(assessments),
	)
	fmt.Printf("HTTP Bot Defense Lab — deterministic vertical slice\n")
	fmt.Printf("Scenario: %s (seed=%d)\n", scenario.Name, scenario.Seed)
	fmt.Printf("HTTP requests: %d\n", len(results))
	fmt.Printf("Artifacts: %s\n\n", outputDirectory)
	fmt.Println("Request-time policy only:")
	fmt.Print(baselineReport.String())
	fmt.Println()
	fmt.Println("Request-time + asynchronous behavioral analysis:")
	fmt.Print(combinedReport.String())
	fmt.Println()
	printProfileSummary(combinedReport)
	printThresholdSensitivity(recorded, scenario.Truth, assessments)
	printActionSummary(recorded)
	printShadowSummary(recorded)

	if combinedReport.FalsePositive != 0 || combinedReport.FalseNegative != 0 {
		return fmt.Errorf("vertical-slice acceptance gate failed: FP=%d FN=%d", combinedReport.FalsePositive, combinedReport.FalseNegative)
	}
	if _, err := os.Stat(eventPath); err != nil {
		return fmt.Errorf("verify event artifact: %w", err)
	}
	return nil
}

func printShadowSummary(recorded []events.Request) {
	disagreements := 0
	actionChanges := 0
	for _, event := range recorded {
		if event.ShadowDecision == nil {
			continue
		}
		if event.Decision.Score != event.ShadowDecision.Score {
			disagreements++
		}
		if event.Decision.Action != event.ShadowDecision.Action {
			actionChanges++
		}
	}
	fmt.Printf("\nShadow policy comparison:\n  score disagreements=%d action disagreements=%d\n", disagreements, actionChanges)
}

func printThresholdSensitivity(recorded []events.Request, truth []events.Truth, assessments []behavior.Assessment) {
	fmt.Println("Threshold sensitivity:")
	for _, threshold := range []int{30, 40, 60, 80} {
		report := evaluation.EvaluateWithScores(recorded, truth, threshold, behavior.SupplementalScores(assessments))
		fmt.Printf("  score >= %-2d  TP=%-2d FP=%-2d TN=%-2d FN=%-2d\n", threshold, report.TruePositive, report.FalsePositive, report.TrueNegative, report.FalseNegative)
	}
	fmt.Println()
}

func printProfileSummary(report evaluation.Report) {
	type summary struct {
		accounts int
		flagged  int
		maxScore int
	}
	profiles := make(map[string]summary)
	for _, account := range report.Accounts {
		current := profiles[account.Profile]
		current.accounts++
		if account.Flagged {
			current.flagged++
		}
		if account.MaxScore > current.maxScore {
			current.maxScore = account.MaxScore
		}
		profiles[account.Profile] = current
	}
	keys := make([]string, 0, len(profiles))
	for profile := range profiles {
		keys = append(keys, profile)
	}
	sort.Strings(keys)
	fmt.Println("Profile summary:")
	for _, profile := range keys {
		value := profiles[profile]
		fmt.Printf("  %-18s accounts=%-3d flagged=%-3d max_score=%d\n", profile, value.accounts, value.flagged, value.maxScore)
	}
	fmt.Println()
}

func printActionSummary(recorded []events.Request) {
	counts := make(map[string]int)
	for _, event := range recorded {
		counts[event.Decision.Action]++
	}
	keys := make([]string, 0, len(counts))
	for action := range counts {
		keys = append(keys, action)
	}
	sort.Strings(keys)
	fmt.Println("Request decisions:")
	for _, action := range keys {
		fmt.Printf("  %-10s %d\n", action, counts[action])
	}
}
