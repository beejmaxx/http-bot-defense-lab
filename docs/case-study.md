# Case study: designing an HTTP bot-defense system without production data

## Context

The starting point was deliberately incomplete: automated clients were believed
to interact through HTTP, but there was no production schema, traffic estimate,
label set, latency budget, review capacity, or known enforcement policy.

Inventing precise infrastructure around imaginary constraints would have made
the result look confident while reducing its value. The project instead treats
unknowns as hypotheses, builds the smallest system that can test them, and
separates claims about implementation from claims about effectiveness.

## Framing the problem

The system boundary is a server-controlled companion marketplace. The defender
can observe authenticated account and session identifiers, pseudonymous device
and coarse network identifiers, normalized HTTP routes, timestamps, response
outcomes, and marketplace actions.

The objective is not “identify bots” in the abstract. It is to reduce harmful
automation while controlling latency, analyst load, privacy exposure, and
legitimate-user friction.

Three design constraints follow:

1. Request-time work must be bounded and predictable.
2. A device, network, timing pattern, or model score is evidence—not proof.
3. Any user-facing intervention needs an explanation, audit trail, and safe
   rollback path.

## System design

The request-time layer maintains bounded state across 64 account-keyed shards.
It evaluates endpoint velocity, order velocity, timing periodicity, continuous
operation, and identity completeness. Each response is paired with a structured
decision containing an action, score, and stable reason codes.

The asynchronous layer consumes the same privacy-minimized events and adds
features that require longer windows or relationships: action dominance, active
duration, device fanout, and synchronization among accounts sharing network
infrastructure.

Simulator labels live in a different artifact. Neither detection layer nor the
analyst console can read them. The evaluator is the only component allowed to
join predictions with truth.

## Adversarial population

The deterministic scenario contains:

- casual users with slow, varied sessions;
- high-volume expert users who should survive naive rate rules;
- three legitimate household accounts sharing a network and device;
- fast fixed-loop automation;
- randomized, long-running automation that stays below online velocity limits;
- clusters of low-rate accounts acting on synchronized schedules.

The online baseline catches the fixed loops and intentionally misses the slower
profiles. The offline layer finds the latter through active-duration and
correlation evidence. This demonstrates why a low-latency gateway rule is not a
complete abuse program.

## Result and threshold tradeoff

For seed 42 at score 60:

| Evaluation | TP | FP | TN | FN | Recall |
| --- | ---: | ---: | ---: | ---: | ---: |
| Request-time only | 10 | 0 | 50 | 14 | 41.67% |
| Layered | 24 | 0 | 50 | 0 | 100% |

At score 30, the layered evaluation still detects all constructed bots but also
flags the three legitimate household accounts. At score 80, false positives
return to zero while the 14 slower bots are missed. The correct threshold is
therefore an operating decision tied to base rate, intervention severity,
review capacity, and the cost of errors—not a property of the score itself.

The 100% layered acceptance result is not evidence of real-world accuracy. The
scenarios were built around known features and lack the diversity, ambiguity,
drift, and label uncertainty of production traffic.

## Operational design

The analyst experience presents a prioritized queue, behavioral reason codes,
activity facts, and an HTTP timeline. Available actions are observe, throttle,
challenge, temporarily restrict, and close. Every action requires a written
note and appears in an audit view. Permanent suspension is deliberately absent.

This encodes an important separation of responsibilities: detection produces
evidence; policy determines proportional action; operations handle review,
exceptions, and appeals.

## Cost and scale

The project measures its serialized event size and accepts configurable request
rate, retention, storage price, and policy CPU assumptions. At an illustrative
10,000 requests/second, the current verbose JSONL representation produces about
248 GiB/day before compression, replication, indexing, or aggregation.

That number is not a budget. It exposes the decisions a real design must make:
which events remain hot, which features can be aggregated early, what sampling
is safe, and how long raw evidence is actually needed.

## What I would validate first in production

1. Inventory relevant routes, protocols, identities, and policy ownership.
2. Define harmful outcomes and measure label delay and reviewer disagreement.
3. Establish latency, availability, privacy, retention, and analyst-capacity
   constraints.
4. Backfill candidate features and evaluate with account- and time-separated
   holdouts at the observed abuse base rate.
5. Launch in shadow mode and examine false positives by accessibility use,
   geography, client version, network type, and engagement level.
6. Stage reversible interventions with explicit rollback criteria.
7. Monitor detection delay, completed harm, user friction, appeal overturns,
   calibration, drift, and adaptation.

## What the prototype intentionally does not do

It does not connect to a real service, claim production efficacy, use device or
network identity as proof, introduce a black-box model before evaluation is
trustworthy, or add distributed infrastructure without measured requirements.
