package costmodel

import "fmt"

const bytesPerGiB = 1024 * 1024 * 1024

type Assumptions struct {
	RequestsPerSecond      float64
	AverageEventBytes      float64
	RawRetentionDays       float64
	StorageUSDPerGiBMonth  float64
	PolicyMicrosPerRequest float64
}

type Estimate struct {
	RequestsPerDay             float64
	IngestGiBPerDay            float64
	RetainedRawGiB             float64
	MonthlyRawStorageUSD       float64
	PolicyCPUSecondsPerMillion float64
	PolicyEquivalentCPUCores   float64
}

func Calculate(assumptions Assumptions) (Estimate, error) {
	if assumptions.RequestsPerSecond < 0 || assumptions.AverageEventBytes <= 0 || assumptions.RawRetentionDays < 0 || assumptions.StorageUSDPerGiBMonth < 0 || assumptions.PolicyMicrosPerRequest < 0 {
		return Estimate{}, fmt.Errorf("cost assumptions must be non-negative and event bytes must be positive")
	}
	requestsPerDay := assumptions.RequestsPerSecond * 86_400
	ingestGiBPerDay := requestsPerDay * assumptions.AverageEventBytes / bytesPerGiB
	return Estimate{
		RequestsPerDay:             requestsPerDay,
		IngestGiBPerDay:            ingestGiBPerDay,
		RetainedRawGiB:             ingestGiBPerDay * assumptions.RawRetentionDays,
		MonthlyRawStorageUSD:       ingestGiBPerDay * assumptions.RawRetentionDays * assumptions.StorageUSDPerGiBMonth,
		PolicyCPUSecondsPerMillion: assumptions.PolicyMicrosPerRequest,
		PolicyEquivalentCPUCores:   assumptions.RequestsPerSecond * assumptions.PolicyMicrosPerRequest / 1_000_000,
	}, nil
}
