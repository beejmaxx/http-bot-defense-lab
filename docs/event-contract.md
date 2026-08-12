# HTTP event contract

Every evaluated request attempts to enqueue one audit event. The local JSONL
sink appends across restarts, but its bounded fail-open queue can deliberately
drop newest events under pressure; counters make that loss visible. Simulator
truth is written to a different file and is never supplied to the policy engine.

Required fields:

- unique request identifier and timestamp;
- authenticated account, session, and pseudonymous device identifiers;
- coarse synthetic network identifier;
- normalized endpoint and HTTP method;
- response status and measured service latency;
- policy action, numeric score, and stable reason codes.

The prototype intentionally omits raw authorization values and full request
bodies. Marketplace actions are normalized into minimal fields in a later
phase, allowing economic features without retaining unrelated payload data.

Compatibility rules:

1. New fields must be optional or have a safe zero value.
2. Existing reason-code meanings must not change silently.
3. Event timestamps are UTC.
4. Ground-truth labels never appear in request events.
5. Consumers must tolerate unknown fields and reason codes.

The public mock API assigns a fresh request and observation ID to every HTTP
attempt; it does not trust a client-supplied idempotency key. The engine and
authorized loopback adapter support explicit observation IDs so a real upstream
gateway can apply its own authenticated retry semantics. If the same account
repeats an observation identifier while it remains in the bounded sample window,
the engine returns the cached decision and does not count the observation
twice. Same-account events are applied in lock-arrival order. A timestamp older
than the last accepted timestamp is normalized to that last timestamp and
counted in scorer lifecycle metrics; it is not inserted out of order.

For order creation, the scorer may additionally consume the minimal normalized
`item_id` and `side` fields needed for an experimental coordination feature.
The main HTTP middleware restores the body before normal handler validation.
Only structurally valid, known-item submissions contribute. A later business
rejection such as insufficient balance intentionally remains an attempted
market action; its outcome is available in the audit status. The audit contract
still omits full request bodies.
