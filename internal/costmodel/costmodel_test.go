package costmodel

import (
	"math"
	"testing"
)

func TestCalculate(t *testing.T) {
	estimate, err := Calculate(Assumptions{
		RequestsPerSecond:      10_000,
		AverageEventBytes:      400,
		RawRetentionDays:       7,
		StorageUSDPerGiBMonth:  0.10,
		PolicyMicrosPerRequest: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if estimate.RequestsPerDay != 864_000_000 {
		t.Fatalf("requests/day = %f", estimate.RequestsPerDay)
	}
	if math.Abs(estimate.PolicyEquivalentCPUCores-0.05) > 0.0001 {
		t.Fatalf("equivalent cores = %f, want 0.05", estimate.PolicyEquivalentCPUCores)
	}
}

func TestInvalidAssumptions(t *testing.T) {
	if _, err := Calculate(Assumptions{}); err == nil {
		t.Fatal("zero event bytes should fail")
	}
}
