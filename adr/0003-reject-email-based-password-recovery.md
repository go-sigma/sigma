# ADR-0003: Reject email-based password recovery

- Status: Rejected
- Date: 2026-12-12

## Context

Anonymous password-recovery codes were generated and persisted, but Sigma had
no email delivery, recovery UI, or validated code-lifecycle policy. Exposing an
unreachable recovery flow created incomplete security-sensitive API surface.

## Decision

Do not implement SMTP-based self-service password recovery. Keep administrator
password reset and authenticated password changes, and remove anonymous
recovery endpoints, services, queries, models, and schema objects.

## Consequences

Password recovery is operationally managed by administrators, avoiding an
unowned mail-delivery dependency. A future self-service flow needs delivery,
rate limiting, expiry, abuse protection, UI, and a replacement ADR.

## References

- Removal PR: #501

