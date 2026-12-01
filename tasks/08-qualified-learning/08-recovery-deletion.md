---
kadai: task
id: "BB-0079"
title: "Verify crash recovery, tombstones and scoped deletion"
status: "todo"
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
