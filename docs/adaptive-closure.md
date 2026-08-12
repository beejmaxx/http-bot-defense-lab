# Adaptive detector closure

The HTTP scorer now participates in a real cross-process robustness loop with
the separate Red Queen Lab: adaptive search finds a failure, transaction-aware
minimization freezes it, a versioned mitigation replays it, legitimate hard
negatives gate the change, and adaptive search restarts.

## Synthetic experiment

The run used two search seeds, three disjoint holdout seeds, 32 random and 32
evolutionary candidates per policy, 300 simulated seconds, and market-enriched
observable events. Profit, persona identity, and truth labels never crossed the
loopback HTTP boundary.

| Result | policy-v1 | policy-v3-cadence | policy-v4-coordination |
|---|---:|---:|---:|
| Fresh adaptive holdout detection | 0% | 0% | 0% |
| Fresh adaptive retained harm | 100% | 100% | 100% |
| Macro hard-negative action friction | 0% | 35.27% | 0% |
| Power-trader seed detection | 0% | 100% | 0% |
| Household seed detection | 0% | 100% | 0% |

The cadence version is rejected: it catches the scripted control but creates
unacceptable synthetic hard-negative friction. The coordination version is a
narrower hypothesis, not an approved policy.

## Exact replay

The v1 failure was minimized from 495 to 94 actions while preserving 2,819
synthetic credits and a maximum score of zero. On the exact same trace, v4:

- detected the coordinated pattern with score 100;
- blocked 54 later marketplace actions; and
- reduced realized profit from 2,819 to 1,200 credits.

V4 requires four distinct accounts to submit the same target and side within a
20-second event-time window. Its target/account state is sharded and bounded,
duplicate action IDs are idempotent while retained, and late target timestamps
are normalized and counted. Minimal order metadata is parsed before the product
handler and the request body is restored for normal validation.

V3 and v4 are isolated feature arms built from the same v1 thresholds. They do
not inherit v2's separate sensitivity changes, so the experiment attributes the
additional behavior to cadence and coordination respectively.

Fresh search then selected only three accounts and again retained 100% of its
profit, producing a new minimized 34-action failure. That is the desired end of
the exercise: one known gap closed, an unsafe mitigation rejected, and the next
frontier made reproducible.

A local Apple M1 microbenchmark of the v4 enriched scoring path measured 1.98
microseconds per observation, 397 allocated bytes, and five allocations over a
fixed 10,000-iteration run. This is an implementation smoke measurement, not an
HTTP p95/p99 or production capacity claim.

All results are deterministic synthetic outcomes from an authored arena. They
do not estimate production accuracy, prevalence, or financial impact. The
complete method and metric caveats are in the Red Queen Lab's
[experiment report](https://github.com/beejmaxx/bot-defense-red-team-lab/blob/main/docs/GO_DETECTOR_EXPERIMENT.md).
