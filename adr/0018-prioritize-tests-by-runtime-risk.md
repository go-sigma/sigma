# ADR-0018: Prioritize tests by runtime risk

- Status: Accepted
- Date: 2026-12-12

## Context

Testing every path uniformly delays coverage of distribution, quota,
authorization, and asynchronous state transitions that carry the greatest
runtime and data-integrity risk.

## Decision

Prioritize regression coverage by operational risk: distribution push/pull,
uploads, quotas, permissions, background state transitions, complex repository
queries, and queue adapters first; maintain lower-priority adapter coverage as
those modules change.

## Consequences

The test suite concentrates on destructive and protocol-sensitive behavior.
Coverage priorities require periodic review when new runtime-critical
components or storage drivers are added.


