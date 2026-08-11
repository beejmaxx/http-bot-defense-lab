package evaluation

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/beejmaxx/http-bot-defense-lab/internal/events"
)

type AccountResult struct {
	AccountID      string
	Class          string
	Profile        string
	MaxScore       int
	ScoreSource    string
	Flagged        bool
	FirstSeen      time.Time
	FirstFlagged   time.Time
	DetectionDelay time.Duration
}

// SupplementalScore represents a truth-independent asynchronous assessment.
// At is when enough evidence existed to make the score available.
type SupplementalScore struct {
	AccountID string
	Score     int
	At        time.Time
	Source    string
}

type Report struct {
	ThresholdScore        int
	Accounts              []AccountResult
	TruePositive          int
	FalsePositive         int
	TrueNegative          int
	FalseNegative         int
	Precision             float64
	Recall                float64
	FalsePositiveRate     float64
	AverageDetectionDelay time.Duration
}

func Evaluate(requests []events.Request, truth []events.Truth, thresholdScore int) Report {
	return EvaluateWithScores(requests, truth, thresholdScore, nil)
}

func EvaluateWithScores(requests []events.Request, truth []events.Truth, thresholdScore int, supplemental []SupplementalScore) Report {
	byAccount := make(map[string]*AccountResult, len(truth))
	for _, item := range truth {
		byAccount[item.AccountID] = &AccountResult{
			AccountID: item.AccountID,
			Class:     item.Class,
			Profile:   item.Profile,
		}
	}
	for _, request := range requests {
		result := byAccount[request.AccountID]
		if result == nil {
			continue
		}
		if result.FirstSeen.IsZero() || request.At.Before(result.FirstSeen) {
			result.FirstSeen = request.At
		}
		if request.Decision.Score > result.MaxScore {
			result.MaxScore = request.Decision.Score
			result.ScoreSource = "request-time"
		}
		if request.Decision.Score >= thresholdScore && (result.FirstFlagged.IsZero() || request.At.Before(result.FirstFlagged)) {
			result.FirstFlagged = request.At
			result.Flagged = true
		}
	}
	for _, score := range supplemental {
		result := byAccount[score.AccountID]
		if result == nil {
			continue
		}
		if score.Score > result.MaxScore {
			result.MaxScore = score.Score
			result.ScoreSource = score.Source
		}
		if score.Score >= thresholdScore && (result.FirstFlagged.IsZero() || score.At.Before(result.FirstFlagged)) {
			result.FirstFlagged = score.At
			result.Flagged = true
		}
	}

	report := Report{ThresholdScore: thresholdScore}
	var totalDelay time.Duration
	var detectedBots int
	for _, result := range byAccount {
		if result.Flagged && !result.FirstSeen.IsZero() {
			result.DetectionDelay = result.FirstFlagged.Sub(result.FirstSeen)
		}
		switch {
		case result.Class == "bot" && result.Flagged:
			report.TruePositive++
			totalDelay += result.DetectionDelay
			detectedBots++
		case result.Class == "bot" && !result.Flagged:
			report.FalseNegative++
		case result.Class == "legitimate" && result.Flagged:
			report.FalsePositive++
		case result.Class == "legitimate" && !result.Flagged:
			report.TrueNegative++
		}
		report.Accounts = append(report.Accounts, *result)
	}
	sort.Slice(report.Accounts, func(i, j int) bool { return report.Accounts[i].AccountID < report.Accounts[j].AccountID })
	if denominator := report.TruePositive + report.FalsePositive; denominator > 0 {
		report.Precision = float64(report.TruePositive) / float64(denominator)
	}
	if denominator := report.TruePositive + report.FalseNegative; denominator > 0 {
		report.Recall = float64(report.TruePositive) / float64(denominator)
	}
	if denominator := report.FalsePositive + report.TrueNegative; denominator > 0 {
		report.FalsePositiveRate = float64(report.FalsePositive) / float64(denominator)
	}
	if detectedBots > 0 {
		report.AverageDetectionDelay = totalDelay / time.Duration(detectedBots)
	}
	return report
}

func (r Report) String() string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "Detection threshold: score >= %d\n", r.ThresholdScore)
	fmt.Fprintf(&builder, "Accounts evaluated: %d\n", len(r.Accounts))
	fmt.Fprintf(&builder, "Confusion matrix: TP=%d FP=%d TN=%d FN=%d\n", r.TruePositive, r.FalsePositive, r.TrueNegative, r.FalseNegative)
	fmt.Fprintf(&builder, "Precision: %.2f%%\n", r.Precision*100)
	fmt.Fprintf(&builder, "Recall: %.2f%%\n", r.Recall*100)
	fmt.Fprintf(&builder, "False-positive rate: %.4f%%\n", r.FalsePositiveRate*100)
	fmt.Fprintf(&builder, "Average bot detection delay: %s\n", r.AverageDetectionDelay)
	fmt.Fprintf(&builder, "Caveat: synthetic results validate mechanics, not production effectiveness.\n")
	return builder.String()
}
