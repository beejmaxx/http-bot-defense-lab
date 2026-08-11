# Operational model

## Progressive response

The available interventions are observe, throttle, challenge, temporarily
restrict, and close. The console intentionally cannot permanently suspend an
account. Every simulated analyst action requires a note and is added to an
audit view.

## Degradation

- Audit write failure: serve the product request according to the already-made
  policy decision and alert on telemetry loss.
- Asynchronous analyzer delay: retain the last known risk state, expose lag,
  and avoid escalating solely because data is missing.
- Request-time state loss: begin from a neutral score and monitor the reset.
- Policy configuration error: retain a last-known-good version and support an
  immediate rollback.

Endpoint-specific failure behavior must be decided with product owners. A
blanket fail-open or fail-closed rule is not responsible for every operation.

## Initial service indicators

- request-time policy latency and error rate;
- event collection success and consumer lag;
- decisions by action and reason code;
- analyst queue age and capacity;
- precision from reviewed outcomes;
- appeal and overturn rate;
- legitimate requests challenged or throttled;
- harmful transactions completed before intervention.

The interactive model at `cmd/operations` makes the relationship between these
metrics explicit. Its formulas and source contract are documented in the
[KPI framework](kpi-framework.md). The [30/60/90-day plan](30-60-90-plan.md)
turns the prototype into a staged discovery, shadow, pilot, and operating plan.
