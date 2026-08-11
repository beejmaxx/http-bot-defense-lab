package operations

import "testing"

func TestCalculateReconcilesPopulation(t *testing.T) {
	input := DefaultInputs()
	output := Calculate(input)
	closeEnough(t, output.BotAccounts+output.LegitimateAccounts, input.DailyAccounts)
	closeEnough(t, output.DetectedBots+output.MissedBots, output.BotAccounts)
	closeEnough(t, output.BotsStopped+output.BotsNotStopped, output.BotAccounts)
	closeEnough(t, output.HarmPrevented+output.ResidualHarm, output.PotentialHarm)
}

func TestQueueGrowsWhenDemandExceedsCapacity(t *testing.T) {
	input := DefaultInputs()
	input.AnalystCapacity = 100
	output := Calculate(input)
	if output.DailyQueueDelta <= 0 || output.EndingBacklog <= 0 {
		t.Fatalf("expected growing queue, got delta=%f ending=%f", output.DailyQueueDelta, output.EndingBacklog)
	}
}

func TestQueueDeltaIsZeroWhenThereIsNoBacklogAndCapacityIsSpare(t *testing.T) {
	input := DefaultInputs()
	output := Calculate(input)
	closeEnough(t, output.DailyQueueDelta, 0)
	closeEnough(t, output.EndingBacklog, 0)
}

func TestNormalizeClampsRates(t *testing.T) {
	input := DefaultInputs()
	input.DetectorRecall = 2
	input.FalsePositiveRate = -1
	output := Calculate(input)
	closeEnough(t, output.DetectedBots, output.BotAccounts)
	closeEnough(t, output.FlaggedLegitimate, 0)
}

func closeEnough(t *testing.T, got, want float64) {
	t.Helper()
	difference := got - want
	if difference < 0 {
		difference = -difference
	}
	if difference > .000001 {
		t.Fatalf("got %f, want %f", got, want)
	}
}
