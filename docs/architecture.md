# Architecture

## Two detection paths

The request-time path is intentionally small and deterministic. HTTP middleware
normalizes the route, updates bounded online state in 64 account-keyed shards,
produces a score and
reason codes, applies a progressive policy, and appends an audit event. The
current prototype fails open for ordinary internal recording errors and does
not let storage availability determine the HTTP response.

Online state has two independent bounds: each account retains at most 512
samples and each shard admits at most 4,096 accounts. Idle state expires after
30 minutes when a shard next admits an account. At capacity, the shard
deterministically evicts its oldest account. Duplicate observation IDs return a
cached decision without incrementing counters; a late same-account timestamp is
normalized to the last accepted timestamp so negative intervals cannot corrupt
the backward rate-window scan. `/stats` on the local scoring adapter exposes
the policy bounds plus active state, expiry, eviction, duplicate, and late-event
counters.

The production-style API places audit JSONL behind a fixed-capacity,
single-worker queue. Request handling never waits for file I/O; when the queue is
full it drops the newest audit event and exposes admitted, written, dropped,
failed, depth, and capacity metrics. Shutdown stops admission and drains the
queue within a separate deadline. This is an observable in-process buffer, not
crash durability or a substitute for a transactional outbox.

The asynchronous path consumes the same privacy-minimized events. It measures
longer behavioral windows and correlates accounts through pseudonymous device
and coarse network entities. A shared network alone never increases risk;
coordinated action timing or other behavioral evidence must accompany it.

The API can also evaluate a candidate policy against the identical observation.
Only the baseline response is enforced; the candidate decision is attached to
the audit event as a counterfactual `shadow_decision`. Offline experiments
compare both request-time and asynchronous versions without using truth during
scoring.

```text
synthetic client
      |
      v
marketplace HTTP API
      |
      +--> bounded request-time state --> policy-v1 --> response
      |                              \--> policy-v2 shadow decision
      |
      +--> bounded audit admission --> append-mode JSONL
                    |
                    v
          asynchronous analyzer
                    |
          account assessments
                    |
            analyst console
```

## Prototype boundaries

The mock marketplace and request-time state are in memory. Audit artifacts are
JSONL to maximize inspectability. A production evolution would place
authoritative marketplace state in an existing transactional datastore and use
a durable outbox or event stream. Request-time counters would need distributed
state or stable account routing across multiple service instances, with explicit
consistency and degradation semantics.

Kafka, Kubernetes, Redis, and a model-serving framework are not included merely
to decorate the architecture. Their value depends on measured traffic,
ownership boundaries, recovery requirements, and the surrounding platform.

The operations simulator is deliberately separate from detection. It converts
assumed recall/FPR and product-operating inputs into user, harm, queue, appeal,
and cost outcomes. This prevents a classifier score from being mistaken for a
complete abuse program.

## Local adversarial adapter

`cmd/scorer` exposes the reference `policy-v1`, rejected
`policy-v3-cadence`, or experimental `policy-v4-coordination` engine through a
resettable `POST /reset` and `POST /observe` contract used by Red Queen Lab. It refuses to
bind to a non-loopback address and translates the synthetic neutral action
contract into normalized HTTP routes. This closes a test boundary between two
separate repositories without creating a remotely usable traffic tool or
transmitting simulator truth.

V4 consumes minimal item and side metadata and keeps a sharded, bounded map of
distinct accounts recently acting on each target/side pair. It exists to test
one hypothesis learned from a frozen failure. It is not part of the default
enforced v1 policy.

## Data separation

Simulator truth is stored in `truth.jsonl`. Neither the API, online engine,
asynchronous analyzer, nor analyst console reads that file. Only the evaluation
command joins truth to assessments. Neutral synthetic identifiers prevent the
profile name from leaking through an account ID.
