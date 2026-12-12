# ADR-0002: Keep upload progress client-side

- Status: Rejected
- Date: 2026-12-12

## Context

A server-side `StreamingWriter` or progress callback can observe bytes read by
the current process, but an OCI `PATCH` response is returned only after that
request completes. Docker clients already track bytes sent and use the response
`Range` as server-confirmed progress.

## Decision

Do not add a public upload-progress callback API. Keep client-side byte
counting and OCI response headers as the upload progress contract.

## Consequences

The storage interface avoids observer callbacks and asynchronous notification
cost. Server-side live upload telemetry, if needed for a separate operator use
case, requires its own metrics design rather than pretending to be client
confirmation.


