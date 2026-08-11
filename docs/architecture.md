# Architecture

## Two detection paths

The request-time path is intentionally small and deterministic. HTTP middleware
normalizes the route, updates bounded per-account state in 64 account-keyed
shards, produces a score and
reason codes, applies a progressive policy, and appends an audit event. The
current prototype fails open for ordinary internal recording errors and does
not let storage availability determine the HTTP response.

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
      +--> append-only audit event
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

## Data separation

Simulator truth is stored in `truth.jsonl`. Neither the API, online engine,
asynchronous analyzer, nor analyst console reads that file. Only the evaluation
command joins truth to assessments. Neutral synthetic identifiers prevent the
profile name from leaking through an account ID.
