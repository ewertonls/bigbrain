---
kadai: task
id: "BB-0079"
title: "Verify crash recovery, tombstones and scoped deletion"
status: "done"
parent: BB-0061
depends_on: [BB-0077, BB-0068, BB-0022]
---
Learning must not weaken existing durability, visibility or retry guarantees. Extend deletion/tombstone operation lists for new records and dependent references.

Package INT-009 · F01, F09 · core track.

## Implementation boundary

tombstoneCreationReceipts has explicit operation lists. Store.write checks deleted fingerprints before mutating and has before/after commit fault points. Index invalidation is also operation-specific.

[internal/store/lifecycle.go](../../internal/store/lifecycle.go) · [internal/store/store.go](../../internal/store/store.go) · [internal/store/history.go](../../internal/store/history.go) · [internal/daemon/fault_acceptance.go](../../internal/daemon/fault_acceptance.go) · [tests/acceptance/checks.go](../../tests/acceptance/checks.go)

Extend the explicit deletion/receipt lists for each new object. Document copied derivatives and exported files separately. Rebuild derives eligibility from the graph even after a failed cache cleanup.

Outside this slice — changing independent global publication survival.

## Prerequisites

- BB-0077 · Record exact-revision applications and their assessed usefulness.
- BB-0068 · Freeze evaluation partitions and build invariant fixtures.
- BB-0022 · Implement invalidation, history, and transactional deletion.

## Acceptance criteria

- Atomic multi-record writes are all committed or all absent after restart.
- A retried create for a deleted record returns the intended tombstone behavior.
- No deleted text survives in a derived response that promises deletion.

## Verification

Kill a fixture daemon before commit and after commit before reply. After restart, replay the frozen request and inspect IDs, links, history, effective assessments, counts and warmed indexes. After deletion, retry returns RESOURCE_DELETED. An independently published copy and another project’s statistics survive.

Existing checks to extend · [checks.go](../../tests/acceptance/checks.go) · [lifecycle_test.go](../../internal/store/lifecycle_test.go).

[Design scenarios E20, E21, E22, E23](../../docs/intelligence/evals/SCENARIOS.json). [Retraction and durability](../../docs/intelligence/implementation/MIGRATION-AND-COMPATIBILITY.md#5-history-invalidation-deletion-and-privacy) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

<!-- kadai:log:start -->

## Log

### 2026-11-30T22:57:41-03:00

Existing episode deletion already tombstones attempt, outcome and application writers. The frozen knowledge-delete-v1 contract exists only in the spike, leaving no production path to erase a qualified family and tombstone its acceptance. Wire the scoped family operation and verify real crash barriers, delayed retries, retained independent copies and graph-first cache recovery.

### 2026-11-30T22:59:52-03:00

Real qualification and family erasure passed SIGKILL on both commit boundaries. Exact replays yielded original IDs or RESOURCE_DELETED, with historical applications and B feedback preserved. Native race x3 passed scoped/public receipt checks and a deliberately failed bbolt cleanup with a stale on-disk embedding. Extended the final gate to inspect physical row/edge/receipt counts and scan scoped derived responses for removed proof.

### 2026-11-30T23:00:38-03:00

Final macOS arm64 gate: make test test-experience test-learning test-integration, go vet, targeted go test -race -count=3 and the complete 31-check native acceptance runner passed. Verified physical zero/one counts for review, head, revision, support and receipt after real kills; source ID and private check path disappeared from episode, preparation and candidate history; other-project history bytes and its activation count survived.

<!-- kadai:log:end -->
