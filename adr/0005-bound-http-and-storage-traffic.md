# ADR-0005: Bound HTTP and storage traffic

- Status: Accepted
- Date: 2026-12-12

## Context

Unbounded HTTP lifetimes and request bodies can consume connections and memory.
Large blob pulls can also unnecessarily pass through registry processes when
object storage can serve them directly.

## Decision

Configure `ReadTimeout`, `WriteTimeout`, and `IdleTimeout`; enforce endpoint-
specific request body limits with `MaxBytesReader`; and support redirecting blob
pulls through `storage.redirect`.

## Consequences

Abusive or stalled requests are bounded, and redirected pulls reduce registry
bandwidth. Operators must set body limits and redirect trust policy for their
storage provider and clients.


