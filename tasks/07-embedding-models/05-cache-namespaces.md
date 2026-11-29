---
kadai: task
id: "BB-0057"
title: "Keep cached vectors for different encoder fingerprints side by side"
status: "done"
parent: BB-0052
---
Namespace persisted vectors by encoder fingerprint as well as scope, memory ID and content identity. A project search must use one fingerprint for its query, project documents and included global documents. Alternating projects with different models must preserve both sets of valid global vectors across restarts.

Verify mixed projects, edits, deletions, interrupted/resumed batches and cutoff-only changes. Bound resident models and cache memory. Exercise two distinct fingerprints on one host independently of catalog release timing.

<!-- kadai:log:start -->

## Log

### 2026-11-29T01:12:07-03:00

Added per-scope encoder namespaces to the derived bbolt cache. Each scope retains four fingerprints in creation order. A first committed batch can evict the oldest. A warm hit performs no writes. Verified single-slot entries migrate byte-for-byte in atomic batches of up to 64. LadybugDB remains authoritative for text and visibility.

Two equal-dimension word2vec fixtures produced different project and global vector matches even when the model changed mid-request. Cold queries for A and B each took two read transactions, five document encodes and ten bbolt writes. Returning to A or B, including after restart, took two reads, zero encodes and zero writes. A cutoff-only change changed the matches with all three counters at zero. Tests also covered same-ID edits, deletion and orphan cleanup, damaged rows, empty embeddings, canceled batches and retention rollback.

The Linux plugin launcher passed with the pinned multilingual bundle. Both the older Blink v2 binary and the single-slot v4 binary upgraded correctly. All 27 pinned-reference cases, the uncached Go suite, six integration checks, go vet and three race-detector runs passed. Two saved project choices were also exercised through the launcher using a temporary test build that added the repository's 256-dimensional oracle to the fixture catalog. The release and oracle returned their own project and global sources across restart with zero IP sockets.

Across 100 warm switches, the populated cache file was unchanged and the final four Go GC cycles retained 79–80 MB. Total process RSS ranged from 273.6 to 319.9 MiB, compared with 273.9 to 319.1 MiB on the parent. Repeating one project and one model also increased RSS. This run establishes the encoder and index retention bounds, while the source of the separate process-wide growth is unresolved. Native macOS execution was unavailable.


<!-- kadai:log:end -->
