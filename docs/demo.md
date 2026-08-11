# Five-minute demo

## 1. State the boundary

“This is a synthetic companion marketplace. The detector sees only server-side
HTTP and marketplace metadata. It never connects to a real product.”

## 2. Run the population

```sh
go run ./cmd/demo
```

Point out that the request-time layer has high precision but only 41.67% recall.
It catches obvious fixed loops and misses slower humanized and coordinated
accounts. Then show how asynchronous correlation closes those intentionally
constructed gaps without penalizing the household or power-user profiles.

## 3. Inspect evidence

```sh
go run ./cmd/console
```

Open <http://127.0.0.1:8081>. Select a high-risk account, trace its HTTP
timeline and reason codes, and record a reversible action with a written note.
Show the action audit. Emphasize that the console has no access to truth labels.

## 4. Discuss scale honestly

```sh
go test -bench=. -benchmem ./internal/policy
go run ./cmd/cost -rps 10000 -retention-days 7
```

Explain that the benchmark and storage envelope are local assumptions, not
claims about production. Use them to ask which latency, traffic, retention,
review-capacity, and false-positive constraints are real.

## 5. Stress the detector and compare a shadow policy

```sh
go run ./cmd/experiment
```

Show where both policies miss heavy jitter and cover traffic, where the
candidate detects rotating coordinated accounts, and how many request/action
disagreements it would introduce. Open `artifacts/experiment/report.md` if a
reviewer wants the reproducible table.

## 6. Turn detector metrics into an operating decision

```sh
go run ./cmd/operations
```

Open <http://127.0.0.1:8082>. Change bot prevalence, FPR, intervention coverage,
and analyst capacity. Point out how low base rates and small FPR changes can
dominate legitimate-user impact and queue demand.

## 7. Close with the production experiment

The next valuable step is shadow evaluation on reviewed historical outcomes,
not a more elaborate synthetic classifier. Production truth should determine
feature calibration, thresholds, rollout, and infrastructure.
