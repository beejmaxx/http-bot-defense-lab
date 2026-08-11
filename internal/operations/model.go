package operations

import "math"

type Inputs struct {
	DailyAccounts            float64
	BotPrevalence            float64
	DetectorRecall           float64
	FalsePositiveRate        float64
	InterventionCoverage     float64
	BotStopRate              float64
	LegitChallengeCompletion float64
	ReviewReferralRate       float64
	AnalystCapacity          float64
	MinutesPerCase           float64
	StartingBacklog          float64
	AppealRate               float64
	AppealOverturnRate       float64
	HarmPerBotAccount        float64
	FalsePositiveUnitCost    float64
	AnalystHourlyCost        float64
}

type Outputs struct {
	BotAccounts                float64
	LegitimateAccounts         float64
	DetectedBots               float64
	MissedBots                 float64
	FlaggedLegitimate          float64
	TotalFlagged               float64
	BotsStopped                float64
	BotsNotStopped             float64
	LegitimateUsersAffected    float64
	LegitimateUnableToComplete float64
	IncomingReviewCases        float64
	ReviewedCases              float64
	DailyQueueDelta            float64
	EndingBacklog              float64
	BacklogDays                float64
	CapacityUtilization        float64
	AnalystHours               float64
	Appeals                    float64
	AppealsOverturned          float64
	PotentialHarm              float64
	HarmPrevented              float64
	ResidualHarm               float64
	FalsePositiveCost          float64
	ReviewCost                 float64
	NetValue                   float64
	HarmPreventedRate          float64
	LegitimateFrictionPer10K   float64
}

type Preset struct {
	Name        string
	Description string
	Inputs      Inputs
}

func DefaultInputs() Inputs {
	return Inputs{
		DailyAccounts:            1_000_000,
		BotPrevalence:            .01,
		DetectorRecall:           .75,
		FalsePositiveRate:        .001,
		InterventionCoverage:     .80,
		BotStopRate:              .85,
		LegitChallengeCompletion: .94,
		ReviewReferralRate:       .20,
		AnalystCapacity:          1_800,
		MinutesPerCase:           6,
		StartingBacklog:          0,
		AppealRate:               .12,
		AppealOverturnRate:       .35,
		HarmPerBotAccount:        15,
		FalsePositiveUnitCost:    25,
		AnalystHourlyCost:        55,
	}
}

func Presets() []Preset {
	balanced := DefaultInputs()
	conservative := balanced
	conservative.DetectorRecall = .58
	conservative.FalsePositiveRate = .00025
	conservative.InterventionCoverage = .60
	conservative.ReviewReferralRate = .35
	aggressive := balanced
	aggressive.DetectorRecall = .88
	aggressive.FalsePositiveRate = .004
	aggressive.InterventionCoverage = .95
	aggressive.ReviewReferralRate = .10
	return []Preset{
		{Name: "conservative", Description: "Lower friction, more missed abuse", Inputs: conservative},
		{Name: "balanced", Description: "Illustrative middle scenario", Inputs: balanced},
		{Name: "aggressive", Description: "More coverage, materially more friction", Inputs: aggressive},
	}
}

func Calculate(input Inputs) Outputs {
	input = Normalize(input)
	result := Outputs{}
	result.BotAccounts = input.DailyAccounts * input.BotPrevalence
	result.LegitimateAccounts = input.DailyAccounts - result.BotAccounts
	result.DetectedBots = result.BotAccounts * input.DetectorRecall
	result.MissedBots = result.BotAccounts - result.DetectedBots
	result.FlaggedLegitimate = result.LegitimateAccounts * input.FalsePositiveRate
	result.TotalFlagged = result.DetectedBots + result.FlaggedLegitimate
	result.BotsStopped = result.DetectedBots * input.InterventionCoverage * input.BotStopRate
	result.BotsNotStopped = result.BotAccounts - result.BotsStopped
	result.LegitimateUsersAffected = result.FlaggedLegitimate * input.InterventionCoverage
	result.LegitimateUnableToComplete = result.LegitimateUsersAffected * (1 - input.LegitChallengeCompletion)
	result.IncomingReviewCases = result.TotalFlagged * input.ReviewReferralRate
	result.ReviewedCases = math.Min(result.IncomingReviewCases+input.StartingBacklog, input.AnalystCapacity)
	result.EndingBacklog = math.Max(input.StartingBacklog+result.IncomingReviewCases-result.ReviewedCases, 0)
	result.DailyQueueDelta = result.EndingBacklog - input.StartingBacklog
	if input.AnalystCapacity > 0 {
		result.BacklogDays = result.EndingBacklog / input.AnalystCapacity
		result.CapacityUtilization = result.IncomingReviewCases / input.AnalystCapacity
	}
	result.AnalystHours = result.ReviewedCases * input.MinutesPerCase / 60
	result.Appeals = result.LegitimateUsersAffected * input.AppealRate
	result.AppealsOverturned = result.Appeals * input.AppealOverturnRate
	result.PotentialHarm = result.BotAccounts * input.HarmPerBotAccount
	result.HarmPrevented = result.BotsStopped * input.HarmPerBotAccount
	result.ResidualHarm = result.PotentialHarm - result.HarmPrevented
	result.FalsePositiveCost = result.LegitimateUsersAffected * input.FalsePositiveUnitCost
	result.ReviewCost = result.AnalystHours * input.AnalystHourlyCost
	result.NetValue = result.HarmPrevented - result.FalsePositiveCost - result.ReviewCost
	if result.PotentialHarm > 0 {
		result.HarmPreventedRate = result.HarmPrevented / result.PotentialHarm
	}
	if result.LegitimateAccounts > 0 {
		result.LegitimateFrictionPer10K = result.LegitimateUsersAffected / result.LegitimateAccounts * 10_000
	}
	return result
}

func Normalize(input Inputs) Inputs {
	input.DailyAccounts = nonNegative(input.DailyAccounts)
	input.BotPrevalence = proportion(input.BotPrevalence)
	input.DetectorRecall = proportion(input.DetectorRecall)
	input.FalsePositiveRate = proportion(input.FalsePositiveRate)
	input.InterventionCoverage = proportion(input.InterventionCoverage)
	input.BotStopRate = proportion(input.BotStopRate)
	input.LegitChallengeCompletion = proportion(input.LegitChallengeCompletion)
	input.ReviewReferralRate = proportion(input.ReviewReferralRate)
	input.AnalystCapacity = nonNegative(input.AnalystCapacity)
	input.MinutesPerCase = nonNegative(input.MinutesPerCase)
	input.StartingBacklog = nonNegative(input.StartingBacklog)
	input.AppealRate = proportion(input.AppealRate)
	input.AppealOverturnRate = proportion(input.AppealOverturnRate)
	input.HarmPerBotAccount = nonNegative(input.HarmPerBotAccount)
	input.FalsePositiveUnitCost = nonNegative(input.FalsePositiveUnitCost)
	input.AnalystHourlyCost = nonNegative(input.AnalystHourlyCost)
	return input
}

func proportion(value float64) float64  { return math.Max(0, math.Min(value, 1)) }
func nonNegative(value float64) float64 { return math.Max(value, 0) }

type SensitivityPoint struct {
	Label                    string
	Recall                   float64
	FalsePositiveRate        float64
	HarmPreventedRate        float64
	LegitimateFrictionPer10K float64
	DailyQueueDelta          float64
}

// Sensitivity creates an explicitly illustrative threshold frontier around
// the supplied point. It is not fitted to detector data.
func Sensitivity(input Inputs) []SensitivityPoint {
	variants := []struct {
		label                   string
		recallDelta             float64
		falsePositiveMultiplier float64
		falsePositiveFloor      float64
	}{
		{"30 · broad", .20, 4, .002},
		{"45", .10, 2, 0},
		{"60 · input", 0, 1, 0},
		{"75", -.12, .5, 0},
		{"90 · strict", -.28, .2, 0},
	}
	result := make([]SensitivityPoint, 0, len(variants))
	for _, variant := range variants {
		current := input
		current.DetectorRecall = proportion(input.DetectorRecall + variant.recallDelta)
		current.FalsePositiveRate = proportion(math.Max(input.FalsePositiveRate*variant.falsePositiveMultiplier, variant.falsePositiveFloor))
		output := Calculate(current)
		result = append(result, SensitivityPoint{
			Label: variant.label, Recall: current.DetectorRecall, FalsePositiveRate: current.FalsePositiveRate,
			HarmPreventedRate: output.HarmPreventedRate, LegitimateFrictionPer10K: output.LegitimateFrictionPer10K,
			DailyQueueDelta: output.DailyQueueDelta,
		})
	}
	return result
}
