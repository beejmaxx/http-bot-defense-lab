package simulator

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestDemoScenarioIsReproducible(t *testing.T) {
	options := DefaultDemoOptions()
	first := DemoScenario(42, options)
	second := DemoScenario(42, options)
	if !reflect.DeepEqual(first, second) {
		t.Fatal("same seed produced different scenarios")
	}
}

func TestTruthNeverAppearsOnScheduledRequests(t *testing.T) {
	scenario := DemoScenario(42, DemoOptions{CasualAccounts: 1, PowerAccounts: 1, FixedBotAccounts: 1})
	if len(scenario.Truth) != 3 || len(scenario.Requests) == 0 {
		t.Fatalf("unexpected scenario sizes: truth=%d requests=%d", len(scenario.Truth), len(scenario.Requests))
	}
	requestType := reflect.TypeOf(scenario.Requests[0])
	for _, forbidden := range []string{"Class", "Profile", "Label", "Truth"} {
		if _, exists := requestType.FieldByName(forbidden); exists {
			t.Fatalf("scheduled request leaks evaluation field %q", forbidden)
		}
	}
	encoded, err := json.Marshal(scenario.Requests)
	if err != nil {
		t.Fatal(err)
	}
	for _, profileName := range []string{"casual", "power", "fixed", "humanized", "coordinated", "bot"} {
		if strings.Contains(string(encoded), profileName) {
			t.Fatalf("serialized requests leak profile name %q", profileName)
		}
	}
}
