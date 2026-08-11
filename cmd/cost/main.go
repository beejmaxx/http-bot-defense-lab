package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/beejmaxx/http-bot-defense-lab/internal/costmodel"
)

func main() {
	eventPath := flag.String("events", "artifacts/demo/requests.jsonl", "representative JSONL event artifact")
	requestsPerSecond := flag.Float64("rps", 10_000, "assumed average evaluated requests per second")
	retentionDays := flag.Float64("retention-days", 7, "raw event retention days")
	storagePrice := flag.Float64("storage-usd-gib-month", 0.10, "illustrative storage price per GiB-month")
	policyMicros := flag.Float64("policy-micros", 5.3, "measured request-time policy microseconds per request")
	flag.Parse()

	eventBytes, eventCount, err := measureJSONL(*eventPath)
	if err != nil {
		log.Fatal(err)
	}
	if eventCount == 0 {
		log.Fatal("event artifact contains no records")
	}
	averageEventBytes := float64(eventBytes) / float64(eventCount)
	estimate, err := costmodel.Calculate(costmodel.Assumptions{
		RequestsPerSecond:      *requestsPerSecond,
		AverageEventBytes:      averageEventBytes,
		RawRetentionDays:       *retentionDays,
		StorageUSDPerGiBMonth:  *storagePrice,
		PolicyMicrosPerRequest: *policyMicros,
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("Illustrative HTTP telemetry cost envelope")
	fmt.Printf("Measured JSONL events: %d (average %.1f bytes/event)\n", eventCount, averageEventBytes)
	fmt.Printf("Assumed traffic: %.0f requests/second (%.0f requests/day)\n", *requestsPerSecond, estimate.RequestsPerDay)
	fmt.Printf("Uncompressed ingest: %.1f GiB/day\n", estimate.IngestGiBPerDay)
	fmt.Printf("Raw retention: %.1f GiB for %.1f days\n", estimate.RetainedRawGiB, *retentionDays)
	fmt.Printf("Illustrative raw storage: $%.2f/month at $%.2f/GiB-month\n", estimate.MonthlyRawStorageUSD, *storagePrice)
	fmt.Printf("Policy CPU: %.2f seconds/million requests; %.3f equivalent cores at average traffic\n", estimate.PolicyCPUSecondsPerMillion, estimate.PolicyEquivalentCPUCores)
	fmt.Println("Caveats: JSONL is verbose and uncompressed; production replication, indexing, aggregation, egress, and burst headroom are not included.")
}

func measureJSONL(path string) (bytes int64, lines int64, err error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return 0, 0, err
	}
	scanner := bufio.NewScanner(file)
	buffer := make([]byte, 64*1024)
	scanner.Buffer(buffer, 1024*1024)
	for scanner.Scan() {
		lines++
	}
	if err := scanner.Err(); err != nil {
		return 0, 0, err
	}
	return info.Size(), lines, nil
}
