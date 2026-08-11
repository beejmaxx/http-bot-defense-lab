# Anti-abuse KPI framework

This framework connects detector output to user, harm, and operational outcomes.
It is an account-level, one-day scenario model. Every target is provisional
until platform owners supply observed definitions, volumes, and costs.

## Primary outcomes

| KPI | Formula | Decision use | Caveat |
| --- | --- | --- | --- |
| Harm prevented rate | `bots stopped / assumed bot accounts` | Is the program changing the harmful outcome, not merely generating flags? | Assumes the configured harm per bot account is uniform. Segment by abuse type in production. |
| Legitimate friction per 10K | `legitimate accounts challenged / legitimate accounts × 10,000` | Is intervention proportionate to benefit? | A challenge is not equivalent to a lockout. Track completion, latency, accessibility, and abandonment separately. |
| Review capacity utilization | `incoming referrals / analyst capacity` | Can the operating model keep up without an aging queue? | Average cases hide priority and complexity. A production queue needs age and severity distributions. |

No production green/red targets are asserted. The dashboard uses illustrative
bands only to make scenarios visually legible; Sony/product, support, legal,
accessibility, and trust owners would set launch guardrails.

## Drivers and guardrails

| Metric | Formula or definition | Why it matters |
| --- | --- | --- |
| Detector recall | `detected bot accounts / labeled bot accounts` | Primary driver of reachable harm prevention. |
| False-positive rate | `flagged legitimate accounts / legitimate accounts` | At a low bot base rate, even a small FPR can dominate the review queue and user impact. |
| Intervention coverage | Share of flagged accounts receiving the modeled challenge or restriction. | Separates detector performance from product action. |
| Bot stop rate | Share of challenged detected bots prevented from continuing. | Measures whether the intervention actually works. |
| Legitimate completion | Share of challenged legitimate accounts that complete the step-up. | Accessibility and user-friction guardrail. |
| Review queue delta | `incoming referrals − analyst capacity` | Positive values imply compounding operational debt. |
| Appeal overturn rate | `overturned appeals / resolved appeals` | Lagging signal for policy or review error; interpret alongside appeal eligibility and take-up. |
| Harm before detection | Harmful actions completed before the first threshold crossing. | A detector can be accurate and still arrive too late. |

## Model equations

Let `A` be daily active accounts, `p` bot prevalence, `r` recall, and `f` false-positive rate.

```text
bot accounts              = A × p
legitimate accounts       = A × (1 − p)
detected bots             = bot accounts × r
flagged legitimate        = legitimate accounts × f
total flagged             = detected bots + flagged legitimate
bots stopped              = detected bots × intervention coverage × bot stop rate
legitimate users affected = flagged legitimate × intervention coverage
incoming review cases     = total flagged × review referral rate
reviewed cases            = min(incoming cases + starting backlog, analyst capacity)
ending backlog            = starting backlog + incoming cases − reviewed cases
daily queue delta         = ending backlog − starting backlog
```

The illustrative value ledger is:

```text
harm prevented = bots stopped × harm per bot account
friction cost  = legitimate users affected × cost per affected user
review cost    = reviewed cases × minutes per case / 60 × analyst hourly cost
net value      = harm prevented − friction cost − review cost
```

These monetary units are placeholders for comparing scenarios. They are not an
ROI estimate.

## Base-rate-aware precision

The adversarial runner projects precision at multiple assumed prevalence rates:

```text
projected precision = (recall × prevalence)
                      / ((recall × prevalence) + (FPR × (1 − prevalence)))
```

A zero FPR in a small synthetic sample is not evidence of zero production FPR.
Confidence intervals, larger reviewed holdouts, and uncertainty around labels
must accompany any real precision claim.

## Source and refresh contract

| Element | POC source | Production owner/source to establish | Refresh |
| --- | --- | --- | --- |
| Detector threshold pairs | Synthetic replay in `cmd/experiment` | Versioned shadow decisions joined to reviewed outcomes | Daily during pilot; weekly steady state |
| Prevalence | User-entered assumption | Sampled investigation outcomes with label-delay correction | Weekly/monthly by abuse type |
| User friction | User-entered challenge behavior | Challenge telemetry, abandonment, accessibility and support events | Daily |
| Review operations | User-entered capacity | Case system timestamps, priority, disposition, reviewer effort | Intraday/daily |
| Appeals | User-entered rates | Appeals and reinstatement system | Weekly with maturity window |
| Harm | User-entered unit value | Product-specific prevented/completed harmful outcomes | Daily/weekly |

## Required slices

Before enforcement, report outcomes by endpoint/action, abuse type, account age,
region, client version, network type, accessibility cohort where lawfully
available, and intervention type. Use temporal and account holdouts; do not let
the same incident or identity leak between calibration and evaluation.
