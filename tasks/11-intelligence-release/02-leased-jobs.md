---
kadai: task
id: "BB-0093"
title: "Fence resumable external synthesis jobs"
status: "blocked"
parent: BB-0064
depends_on: [BB-0088, BB-0082]
---
Deferred synthesis must survive worker loss without stale proposals or duplicate accepted changes. Implement a bounded local job queue with lease expiry, fencing tokens and saved input snapshots.

Package INT-031 · F01, F05, F09 · optional track.

## Implementation boundary

A handoff retry has a frozen manifest and releases its file lock before daemon RPC. It is not a leased job, and a writer currently serializes store work.

[cmd/bigbrain/automation.go](../../cmd/bigbrain/automation.go) · [cmd/bigbrain/handoff_save.go](../../cmd/bigbrain/handoff_save.go) · [internal/daemon/server.go](../../internal/daemon/server.go) · [internal/store/store.go](../../internal/store/store.go)

Deferred until measured foreground demand or repeated interrupted submissions justify a queue and an external worker is configured. Begin with one worker, bounded local jobs, fencing token, material source snapshot and a finite retry policy.

Use one transaction for the domain change and receipt. Check replay, altered-body key reuse and scoped reads after restart. Cover relevant old/unknown data, deletion/tombstones and derived-index effects. [Write, migration and deletion contract](../../docs/intelligence/implementation/MIGRATION-AND-COMPATIBILITY.md#4-idempotency-and-retry-details)

Outside this slice — Redis or external queue service, exactly-once network promises.

## Prerequisites

- BB-0088 · Deduplicate supported intent and outcome triggers.
- BB-0082 · Invalidate local dependent advice when material evidence changes.

## Acceptance criteria

- A reclaimed lease rejects a stale worker's later submission.
- Restart and redelivery preserve idempotent committed outcomes.
- No available worker means visible pending work, not an implicit API call.

## Verification

Crash and reclaim a lease, submit from the obsolete worker, then replay the accepted submission. Check bounded retries, backpressure, cancellation, pending-without-worker and concurrent foreground requests. No model call may hold a store or helper lock.

Existing checks to extend · [server_test.go](../../internal/daemon/server_test.go) · [checks.go](../../tests/acceptance/checks.go).

[Design scenarios E08, E12, E22, E23](../../docs/intelligence/evals/SCENARIOS.json). [Worker leases](../../docs/intelligence/implementation/LEARNING-LOOP.md#10-optional-resumable-learning-jobs) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).
