# Privacy and responsible enforcement

The prototype stores only synthetic data, but its schema is designed around
data minimization:

- no authorization secrets or raw cookies;
- no raw request bodies in the audit event;
- pseudonymous account, session, and device identifiers;
- a coarse network identifier rather than a raw address;
- normalized endpoints rather than arbitrary URL paths;
- short raw-event retention as an explicit assumption;
- reasoned, auditable, and reversible analyst actions.

Device or network sharing is not proof of abuse. Families, carrier NAT,
universities, VPNs, shared consoles, and repair or replacement flows make those
identifiers uncertain. The asynchronous analyzer therefore gives shared network
fanout zero risk weight unless synchronized behavioral evidence is also present.
Shared-device fanout is weighted as a supporting signal but cannot reach the
default intervention threshold by itself.

A real deployment would require regional retention rules, access controls,
purpose limitation, deletion workflows, model governance, accessibility review,
and an appeal path before enforcement affected users.
