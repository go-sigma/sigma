# ADR-0020: Reclaim orphaned artifact referrers

- Status: Accepted
- Date: 2026-12-12

## Context

OCI referrers depend on a live subject. Treating a referrer's tags as sufficient
protection can retain unreachable graphs after the subject is collected.

## Decision

Require every retained referrer to point to a live subject. When a subject is
deleted, reclaim its referrers and tags in the same transaction and update tag
counters atomically. Remove the incomplete subject-level cascade query.

## Consequences

Deleted subjects do not leave orphaned referrer graphs or stale tag counts.
Subject and referrer reachability must be revalidated under the same GC
transactional protections.


