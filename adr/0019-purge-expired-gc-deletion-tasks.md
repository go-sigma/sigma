# ADR-0019: Purge expired GC deletion tasks

- Status: Accepted
- Date: 2026-12-12

## Context

Terminal storage-deletion task records remain after their retry purpose ends.
Without cleanup, the table and its indexes grow indefinitely.

## Decision

Run a dedicated `gcstorage` cronjob to hard-delete expired terminal deletion
tasks and maintain indexes for status, deletion time, and update time.

## Consequences

GC task history remains bounded while active and retryable tasks are retained.
The retention period must be long enough to support operations and incident
investigation.

## References

- `pkg/background/cronjob/gcstorage/`

