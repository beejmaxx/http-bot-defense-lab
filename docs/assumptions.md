# Assumptions register

These are hypotheses for a portfolio prototype, not claims about any production
environment. Each is configurable or paired with a validation plan.

| Area | Initial hypothesis | How to validate in a real environment |
| --- | --- | --- |
| Transport | Relevant companion activity reaches an HTTP service | Inventory routes, protocols, and service ownership |
| Identity | Authenticated account and session identifiers exist | Review authentication and privacy boundaries |
| Device | A server-issued pseudonymous device ID may be available | Measure stability and spoof resistance; never use alone |
| Network | A coarse network identifier can be derived | Confirm retention, privacy, VPN, carrier NAT, and IPv6 handling |
| Latency | Request-time policy should add less than 10 ms p95 | Benchmark at the actual gateway and workload |
| Failure | Most detector failures should fail open and alert | Classify endpoints where fraud or integrity risk changes this |
| Enforcement | Observe, throttle, challenge, restrict, then review | Align with product policy, support, accessibility, and legal teams |
| Precision | False-positive cost is substantially higher than a missed request | Quantify user harm and abuse loss by intervention |
| Retention | Raw request metadata should have a short lifetime | Establish purpose, regional policy, and aggregate requirements |
| Scale | Unknown | Replay at measured traffic distributions and burst factors |
| Online state | 512 samples per account, 4,096 accounts per shard, and a 30-minute idle TTL are safe demonstration defaults | Size from observed active-cardinality, retry, and late-arrival distributions; alert before eviction affects evidence |
| Event order | Same-account lock-arrival order is the online ordering authority; late timestamps are normalized and counted | Define upstream timestamp and retry semantics, then measure duplicates and disorder |
| Coordination experiment | Four distinct accounts targeting the same item and side within 20 seconds is sufficient for a synthetic restriction test | Shadow on reviewed traffic; add legitimate multi-account surge cases; calibrate window, threshold, and action authority |
| Audit delivery | A 1,024-event drop-newest buffer is a useful fail-open prototype default | Set endpoint-specific loss semantics, byte budgets, durability, alerting, and transactional-outbox requirements |
| Shadow semantics | A candidate can receive the same observation without affecting the response | Verify assignment, exposure logging, state isolation, and counterfactual integrity |
| Adversarial suite | A bounded synthetic matrix exposes implementation blind spots, not unknown production efficacy | Derive tests from reviewed incidents and repeat as behavior adapts |
| Operations unit | One account is counted once in a one-day modeled population | Define identity/window deduplication and repeat-intervention semantics |
| Review flow | A configurable share of flags enters review independently of automated intervention | Map actual prioritization, routing, service levels, and case complexity |
| Challenge | Legitimate completion and bot stop rates can be modeled separately | Measure completion, abandonment, accessibility, support contact, and bypass by intervention |
| Economics | Constant per-account harm and friction values support relative comparisons | Replace with abuse- and segment-specific observed outcome distributions |

Unknown production costs are modeled rather than guessed. Later phases will
report CPU time, allocated bytes, event size, and derived cost per million
requests across configurable traffic and retention assumptions.
