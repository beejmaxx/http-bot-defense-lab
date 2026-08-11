# Evaluation

## Deterministic acceptance population

Seed 42 currently produces 74 accounts and 2,680 HTTP requests:

- 30 casual legitimate accounts, including three sharing a household network
  and device;
- 20 high-volume legitimate traders;
- 10 fixed-loop bots;
- 5 slower bots with randomized timing;
- 9 low-rate bots coordinated in three infrastructure clusters.

At score 60, the request-time layer detects the 10 fixed-loop accounts and
misses all 14 slower or coordinated accounts. The asynchronous layer adds
long-session and synchronized-activity evidence. The combined deterministic
acceptance result is TP=24, FP=0, TN=50, FN=0.

The shared household accounts receive a weak device-fanout signal but remain
below the intervention threshold. Lowering the threshold to 30 flags them,
making the false-positive tradeoff visible in the demo rather than merely
describing it.

These figures prove that the implementation, label separation, replay, and
policy plumbing behave as designed. They do not estimate production accuracy.
The population was constructed around known hypotheses and is far too small and
clean to support such a claim.

## Production validation requirements

1. Define a reviewable outcome label and quantify label delay and disagreement.
2. Split evaluation by account and time to prevent identity and incident
   leakage.
3. Measure precision at the real abuse base rate and at analyst capacity.
4. Slice false positives by accessibility use, geography, network type, account
   age, client version, and engagement level.
5. Backtest interventions in shadow mode before adding user friction.
6. Use holdouts and staged rollout with rollback criteria.
7. Monitor feature drift, calibration, appeal overturns, and bot adaptation.

Average detection delay is reported because a precise detector that acts after
the economic damage is complete may still be ineffective.

## Adversarial and shadow-policy suite

`go run ./cmd/experiment` runs ten deterministic populations through
`policy-v1` and `policy-v2` on the same observations. The scenarios vary timing
jitter, velocity, duration, cover traffic, device/network rotation, coordinated
cluster size, short bursts, and legitimate power-user intensity.

The generated report includes threshold sensitivity, policy disagreements,
detection delay, bot orders completed before detection, and projected precision
at 0.1%, 1%, and 5% assumed bot prevalence. JSON, CSV, and Markdown artifacts
are written beneath `artifacts/experiment/`.

`policy-v2` is a hypothesis, not an upgrade. It deliberately increases online
sensitivity and tests cross-network schedule correlation. Some scenarios improve,
some remain undetected, and every new disagreement would require reviewed
outcomes before enforcement.
