package main

import (
	"flag"
	"fmt"
	"log"

	"github.com/beejmaxx/http-bot-defense-lab/internal/experiment"
)

func main() {
	seed := flag.Int64("seed", 42, "deterministic experiment seed")
	output := flag.String("out", "artifacts/experiment", "generated artifact directory")
	flag.Parse()

	suite := experiment.Run(*seed, experiment.DefaultScenarios())
	if err := experiment.Write(*output, suite); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Adversarial suite: %d scenarios, %d policy results\n", len(suite.Scenarios), len(suite.Results))
	fmt.Printf("Artifacts: %s/{report.md,results.csv,suite.json}\n\n", *output)
	fmt.Println("scenario               v1 recall  v2 recall  v1 FP  v2 FP  action disagreements")
	for index, comparison := range suite.Comparisons {
		baseline := suite.Results[index*2]
		candidate := suite.Results[index*2+1]
		fmt.Printf("%-22s %8.1f%% %8.1f%% %6d %6d %21d\n", comparison.Scenario, baseline.Recall*100, candidate.Recall*100, baseline.FalsePositive, candidate.FalsePositive, comparison.ActionDisagreements)
	}
	fmt.Println("\nSynthetic outputs test known hypotheses; they are not production efficacy estimates.")
}
