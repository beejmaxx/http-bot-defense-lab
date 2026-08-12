.PHONY: test race vet benchmark demo experiment replay cost console operations scorer check

test:
	go test ./...

race:
	go test -race ./...

vet:
	go vet ./...

benchmark:
	go test -bench=. -benchmem ./internal/policy

demo:
	go run ./cmd/demo

experiment:
	go run ./cmd/experiment

replay:
	go run ./cmd/replay

cost:
	go run ./cmd/cost

console:
	go run ./cmd/console

operations:
	go run ./cmd/operations

scorer:
	go run ./cmd/scorer

check: vet test race
