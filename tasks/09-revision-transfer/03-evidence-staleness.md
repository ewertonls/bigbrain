---
kadai: task
id: "BB-0082"
title: "Invalidate local dependent advice when material evidence changes"
status: "todo"
parent: BB-0062
depends_on: [BB-0066, BB-0079]
---
Derived guidance can outlive invalid evidence or remain in stale retrieval caches. Track exact material dependencies and mark local dependent revisions stale on relevant source changes.

Package INT-019 · F01, F05, F07, F09 · extended track.

## Implementation boundary

Store.write evicts scope indexes for a fixed set of operations. removeVector and persisted encoder namespaces concern derived data; graph records and visible effective assessments remain authoritative.

[internal/store/lifecycle.go](../../internal/store/lifecycle.go) · [internal/store/store.go](../../internal/store/store.go) · [internal/store/vector_cache.go](../../internal/store/vector_cache.go) · [internal/store/history.go](../../internal/store/history.go)

Track only material dependencies. Recheck support at read time even if proactive marking or cleanup lags. Re-encode changed searchable text, reuse vectors on metadata/cutoff changes, and post local review notices for independently published material. Test independence with existing publish now and repeat against the structured projection in the target-results task.

Use one transaction for the domain change and receipt. Check replay, altered-body key reuse and scoped reads after restart. Cover relevant old/unknown data, deletion/tombstones and derived-index effects. [Write, migration and deletion contract](../../docs/intelligence/implementation/MIGRATION-AND-COMPATIBILITY.md#4-idempotency-and-retry-details)

Outside this slice — silent revocation of independent global publications.

Research basis · Keep a material dependency from a local claim to its support so a retraction can be traced and reviewed. [Hindsight on derived knowledge](../../docs/intelligence/research/HINDSIGHT.md#2-treat-derived-knowledge-as-dependent-data)

## Prerequisites

- BB-0066 · Revise qualified knowledge and restore prior content safely.
- BB-0079 · Verify crash recovery, tombstones and scoped deletion.

## Acceptance criteria

- Advice after source invalidation cannot recommend locally unsupported knowledge as fresh.
- Immediate and restarted reads agree on eligibility and revisions.
- Private origin changes do not alter target-project global packet bytes/order/reasons.
- In the same-topic guidance fixture, only the qualified, current, compatible revision with all required facts can be recommended. Exercise an unreviewed candidate, a dispute, a superseded revision, incompatible context and a missing prerequisite. Preserve conditional or withheld status through this surface.

## Verification

Warm more than one scoped namespace, invalidate/delete or correct local support, repeat the advice request immediately and after restart. Inject failed cache cleanup. Compare global packet, order, counts, explanations and fingerprint in another project byte-for-byte under fixed inputs.

Existing checks to extend · [lifecycle_test.go](../../internal/store/lifecycle_test.go) · [vector_namespace_test.go](../../internal/store/vector_namespace_test.go).

[Design scenarios E10, E21, E23](../../docs/intelligence/evals/SCENARIOS.json). [Retraction and durability](../../docs/intelligence/implementation/MIGRATION-AND-COMPATIBILITY.md#5-history-invalidation-deletion-and-privacy) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).
