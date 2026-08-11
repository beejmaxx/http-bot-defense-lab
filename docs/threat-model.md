# Threat model

## Objective

Protect a companion-app marketplace from automated activity that degrades
fairness or platform reliability while minimizing friction for legitimate
users. The prototype assumes the defender controls the HTTP service and can
observe server-side request and business-event metadata.

## In scope

- high-rate and fixed-loop marketplace automation;
- randomized or scheduled automation intended to resemble human timing;
- low-and-slow automation;
- coordinated accounts sharing device or network infrastructure;
- retries and replays that create duplicate actions;
- false-positive risks from expert users, accessibility tooling, and unreliable
  networks.

## Out of scope

- connecting to or automating a real game or companion application;
- reverse engineering proprietary clients or protocols;
- malware, credential theft, or CAPTCHA bypass;
- console memory inspection and gameplay cheat detection;
- deciding whether any real account violated a policy.

## Defender observations

The online system may use request time, authenticated account and session,
server-issued device identifier, coarse network identifier, HTTP route and
method, status, request duration, and normalized marketplace action metadata.
It does not assume access to screen contents, input devices, or client process
memory.

## Adversary adaptation

An operator can slow down, randomize intervals, rotate infrastructure, imitate
daily schedules, distribute work across accounts, and change action sequences.
Consequently, no individual signal is treated as proof. The design combines
behavior, economic activity, and entity relationships, and uses progressive
interventions rather than automatic permanent bans.

## Primary failure mode

A false positive can deny a legitimate user access to an important product
feature. Policy precision, evidence quality, reversibility, accessibility, and
appealability are therefore first-class requirements rather than cleanup work.
