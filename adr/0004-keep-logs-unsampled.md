# ADR-0004: Keep logs unsampled

- Status: Rejected
- Date: 2026-12-12

## Context

Sampling could reduce log volume, but dropping records also removes evidence
needed to investigate infrequent failures and cross-request behavior.

## Decision

Do not add `slog` log sampling. Continue emitting complete logs and apply
retention or aggregation policy at the logging platform when operational data
justifies it.

## Consequences

Incident diagnosis retains full local context at the cost of potentially higher
log storage and transport volume. Any future sampling decision must preserve
errors and define measurable sampling criteria.


