---
kadai: task
id: "BB-0082"
title: "Invalidate local dependent advice when material evidence changes"
status: "done"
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

<!-- kadai:log:start -->

## Log

### 2026-11-30T23:50:31-03:00

Schema v16 freezes individual contrary originals and effective assessments only when cited evidence overlaps verification or utility. Counts are per material dimension, and review-time provenance governs migration. Source mutation and local public-artifact notices share the original transaction. A native precommit interruption, two colliding public-domain IDs, cursor isolation, deletion, restart and old receipt replay passed in the isolated notice test while dependency backfill was being integrated. Remaining: compare native v15 upgrade with a pre-upgrade correction, verify the complete graph gate and model namespaces, run all gates and independent review.

### 2026-11-30T23:51:40-03:00

Real v15 to v16 matrix passed: a correction committed after private qualification but before migration produced stale support at the same ordinal, private notice in A only, unchanged public bytes in B, and replayed the original correction receipt after restart. The old daemon declined knowledge-notices-v1 and its binary refused the upgraded database. Initial full store run found a failure in the new two-model cache fixture; investigation in progress.

### 2026-11-30T23:55:37-03:00

Review reproduced a missing origin notice when a v15 legacy publication lost all or part of its citations, and a false refusal when only an unrelated proof dimension had been erased. Migration now reconstructs the legacy consolidate fingerprint (and recovers detached public origins by the live publication receipt); v16 outcomes retain original cardinalities for each proof dimension. The native fixture now passes four independent source/correction cases, and the corrected two-model/three-scope physical cache test passes with race. Rechecking the finalized migration, all native gates and write/replay controls.

### 2026-11-30T23:58:27-03:00

The native v15 producer created six publications before migration. Partial/all citation erasure and two detached origins produced exactly four A notices, the two intact controls and B produced zero. A late legacy publication after source invalidation now runs the same citation check inside its original transaction in v16. The independent producer confirmed identical results for fresh versus migrated catalogs (one A notice, zero B). Full store race, three independent historical-material probes, focused notice race, go vet and contract examples passed on macOS arm64.

### 2026-11-30T23:58:48-03:00

Final gates on macOS arm64, Go 1.27.4 and LadybugDB 0.17: GOCACHE=/tmp/bigbrain-go-cache make test test-learning test-experience test-integration passed. The isolated CLI exercised four material changes, fresh/restarted eligibility, two independent publication surfaces and matching target bytes. Local two-encoder/three-scope cache tests included failed cleanup and replay. Schema examples, go vet, race, old-daemon refusal and pre-upgrade receipt replay passed.

<!-- kadai:log:end -->
