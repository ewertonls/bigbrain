---
kadai: task
id: "BB-0066"
title: "Revise qualified knowledge and restore prior content safely"
status: "todo"
parent: BB-0062
depends_on: [BB-0061]
---
Mutable lessons make results impossible to attribute and allow concurrent semantic overwrites. Persist immutable revisions and a monotonically advanced active head. Deliver the operation through the canonical CLI and daemon so the next slice can exercise it.

Package INT-017 · F05, F07 · extended track.

## Implementation boundary

Frozen handoffs guard a reviewed revision. Store.write provides atomic replay by key. Neither mechanism is currently a monotonic knowledge head.

[internal/store/store.go](../../internal/store/store.go) · [internal/store/history.go](../../internal/store/history.go) · [cmd/bigbrain/handoff_save.go](../../cmd/bigbrain/handoff_save.go) · [internal/store/reconciliation.go](../../internal/store/reconciliation.go)

Require expected current revision and material source fingerprint for every semantic change. A counterexample opens a narrowly scoped change proposal for review. Preserve history when a review narrows or retires advice.

Use one transaction for the domain change and receipt. Check replay, altered-body key reuse and scoped reads after restart. Cover relevant old/unknown data, deletion/tombstones and derived-index effects. [Write, migration and deletion contract](../../docs/intelligence/implementation/MIGRATION-AND-COMPATIBILITY.md#4-idempotency-and-retry-details)

Outside this slice — whole-collection LLM rewrites, reusing old revision numbers.

Research basis · Use small attributable edits and retain the result history of each exact revision. [ACE on guarded revisions](../../docs/intelligence/research/ACE.md#44-revision-discipline-protects-accumulated-expertise) · [MemP on reversible revisions](../../docs/intelligence/research/MEMP.md#53-revision-should-be-reversible)

## Prerequisites

- BB-0061 · 08 · Qualified learning across sessions.

## Acceptance criteria

- Two edits of the same base cannot silently overwrite one another.
- Rollback cannot trigger an ABA compare-and-set mistake.
- Prior outcomes do not become direct validation of changed revision text.
- In the same-topic guidance fixture, only the qualified, current, compatible revision with all required facts can be recommended. Exercise an unreviewed candidate, a dispute, a superseded revision, incompatible context and a missing prerequisite. Preserve conditional or withheld status through this surface.

## Verification

Race two edits of rev 1. Only one advances the head; both a stale edit and a stale rollback fail. Restore the old content as rev 3 with revert provenance and rechecked support. Keep an application of rev 1 and its result distinct from rev 3.

Existing checks to extend · [store_test.go](../../internal/store/store_test.go) · [lifecycle_test.go](../../internal/store/lifecycle_test.go).

[Design scenarios E11, E12, E23](../../docs/intelligence/evals/SCENARIOS.json). [Revision policy](../../docs/intelligence/implementation/LEARNING-LOOP.md#8-revise-from-outcomes) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).
