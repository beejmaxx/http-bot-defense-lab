package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/beejmaxx/http-bot-defense-lab/internal/behavior"
	"github.com/beejmaxx/http-bot-defense-lab/internal/evaluation"
	"github.com/beejmaxx/http-bot-defense-lab/internal/events"
)

func main() {
	eventPath := flag.String("events", "artifacts/demo/requests.jsonl", "request-event JSONL path")
	truthPath := flag.String("truth", "artifacts/demo/truth.jsonl", "separate ground-truth JSONL path")
	assessmentPath := flag.String("assessments", "artifacts/demo/assessments.jsonl", "asynchronous assessment JSONL path; empty for request-time only")
	threshold := flag.Int("threshold", 60, "account flagging score")
	flag.Parse()

	eventFile, err := os.Open(*eventPath)
	if err != nil {
		log.Fatal(err)
	}
	defer eventFile.Close()
	requests, err := events.ReadRequests(eventFile)
	if err != nil {
		log.Fatal(err)
	}

	truthFile, err := os.Open(*truthPath)
	if err != nil {
		log.Fatal(err)
	}
	defer truthFile.Close()
	truth, err := events.ReadTruth(truthFile)
	if err != nil {
		log.Fatal(err)
	}

	var supplemental []evaluation.SupplementalScore
	if *assessmentPath != "" {
		assessmentFile, err := os.Open(*assessmentPath)
		if err != nil {
			log.Fatal(err)
		}
		defer assessmentFile.Close()
		assessments, err := behavior.ReadAssessments(assessmentFile)
		if err != nil {
			log.Fatal(err)
		}
		supplemental = behavior.SupplementalScores(assessments)
	}
	report := evaluation.EvaluateWithScores(requests, truth, *threshold, supplemental)
	fmt.Print(report.String())
}
