.PHONY: test race vet benchmark demo replay cost console check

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

replay:
	go run ./cmd/replay

cost:
	go run ./cmd/cost

console:
	go run ./cmd/console

check: vet test race
