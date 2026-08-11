package experiment

import (
	"reflect"
	"strings"
	"testing"
)

func TestRunIsDeterministic(t *testing.T) {
	left := Run(42, DefaultScenarios()[:2])
	right := Run(42, DefaultScenarios()[:2])
	if !reflect.DeepEqual(left, right) {
		t.Fatal("same seed produced different suite")
	}
}

func TestProjectedPrecisionUsesBaseRate(t *testing.T) {
	got := ProjectedPrecision(.80, .01, .001)
	want := .0008 / (.0008 + .00999)
	if got < want-.000001 || got > want+.000001 {
		t.Fatalf("ProjectedPrecision() = %f, want %f", got, want)
	}
}

func TestCandidateFindsRotatingCoordinatedScenario(t *testing.T) {
	suite := Run(42, []ScenarioSpec{DefaultScenarios()[7]})
	if len(suite.Results) != 2 {
		t.Fatalf("got %d results", len(suite.Results))
	}
	if suite.Results[1].TruePositive <= suite.Results[0].TruePositive {
		t.Fatalf("candidate TP=%d, baseline TP=%d; expected candidate improvement", suite.Results[1].TruePositive, suite.Results[0].TruePositive)
	}
}

func TestEventsDoNotContainTruthLabels(t *testing.T) {
	raw, truth := generate(42, DefaultScenarios()[0])
	evaluated := evaluateRequests(raw, policyConfigForTest())
	labels := map[string][]string{}
	for _, item := range truth {
		labels[item.AccountID] = []string{strings.ToLower(item.Class), strings.ToLower(item.Profile)}
	}
	for _, event := range evaluated {
		identifiers := strings.ToLower(event.AccountID + " " + event.DeviceID + " " + event.NetworkID)
		for _, label := range labels[event.AccountID] {
			if strings.Contains(identifiers, label) {
				t.Fatalf("truth label %q leaked into observable identifiers: %+v", label, event)
			}
		}
	}
}
