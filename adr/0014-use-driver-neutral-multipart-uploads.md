# ADR-0014: Use driver-neutral multipart uploads

- Status: Accepted
- Date: 2026-12-12

## Context

Large OCI blobs require resumable, bounded-memory upload behavior, while
filesystem and object-storage backends expose different multipart APIs.

## Decision

Expose `CreateUploadID`, `UploadPart`, `CommitUpload`, and `AbortUpload` through
the storage-driver interface. Implement part tracking for filesystem, S3, COS,
and OSS drivers and use chunking and bounded concurrency for large multipart
copies.

## Consequences

Distribution upload services are independent of storage-specific multipart
mechanisms. Drivers must preserve part numbering and cleanup semantics across
abort and retry paths.

## References

- `pkg/storage/storage.go`
- `pkg/service/distribution/upload/upload.go`

