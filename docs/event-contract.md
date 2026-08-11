# HTTP event contract

Every evaluated request produces one append-only audit event. Simulator truth
is written to a different file and is never supplied to the policy engine.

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
