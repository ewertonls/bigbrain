---
kadai: task
id: "BB-0081"
title: "Interpret recorded disputes, context splits and supersession for advice"
status: "done"
parent: BB-0062
depends_on: [BB-0066, BB-0078]
---
Current reconciliation stores a review but does not change which claims should guide a new task. Interpret different-context/disputed/supersedes outcomes for task advice only. Deliver the operation through the canonical CLI and daemon so the next slice can exercise it.

Package INT-018 · F02, F07, F09 · extended track.

## Implementation boundary

Store.Reconcile creates a review plus supporting_claim and contrary_claim edges. It leaves the claims active. Its applies_when string cannot by itself prove two contexts disjoint.

[internal/store/reconciliation.go](../../internal/store/reconciliation.go) · [internal/protocol/reconciliation.go](../../internal/protocol/reconciliation.go) · [internal/store/history.go](../../internal/store/history.go) · [tests/acceptance/learning.go](../../tests/acceptance/learning.go)

Default to withholding unresolved pairs. Apply a named successor or disjoint context only when the new advice path can validate the reviewed structured facts in scope. Keep contrary original evidence and avoid similarity-based merges.

Use one transaction for the domain change and receipt. Check replay, altered-body key reuse and scoped reads after restart. Cover relevant old/unknown data, deletion/tombstones and derived-index effects. [Write, migration and deletion contract](../../docs/intelligence/implementation/MIGRATION-AND-COMPATIBILITY.md#4-idempotency-and-retry-details)

Outside this slice — automatic invalidation of all reconciled records, unbounded semantic contradiction scanning.

## Prerequisites

- BB-0066 · Revise qualified knowledge and restore prior content safely.
- BB-0078 · Select qualified advice and explain conflicts before ranking.

## Acceptance criteria

- Different contexts remain separately useful without erasing history.
- Unresolved same-context conflict cannot emit one side as established guidance.
- Private conflicts do not change another project's global advice implicitly.
- In the same-topic guidance fixture, only the qualified, current, compatible revision with all required facts can be recommended. Exercise an unreviewed candidate, a dispute, a superseded revision, incompatible context and a missing prerequisite. Preserve conditional or withheld status through this surface.

## Verification

Test different-context, disputed and both values of superseding_side with different logical IDs. Add a private review of a public claim in A and compare B before/after. Verify old claims remain inspectable by ordinary query/history.

Existing checks to extend · [reconciliation_test.go](../../internal/protocol/reconciliation_test.go) · [reconciliation_test.go](../../internal/store/reconciliation_test.go).

[Design scenarios E05, E10, E15](../../docs/intelligence/evals/SCENARIOS.json). [Conflict review](../../docs/intelligence/implementation/LEARNING-LOOP.md#9-reconciliation-behavior) · [Selection gates and refill](../../docs/intelligence/implementation/RETRIEVAL-AND-APPLICABILITY.md#processing-order) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

<!-- kadai:log:start -->

## Log

### 2026-11-30T23:39:27-03:00

Exact immutable revision pairs now use project-owned LearningClaim endpoints in schema v15. The native CLI trial passed different_contexts, disputed, both named winners, A-only review of a public endpoint with byte-identical B advice, replay after restart, and retained raw claim history. Focused migration/export, review deletion/index and two-sided evidence bundle tests passed. Remaining: finish independent review, old/new binary matrix, full repository gates and commit.

### 2026-11-30T23:41:54-03:00

Independent review reproduced two write-path regressions: task-free edits treated even disjoint splits as unresolved, and a stale private publication preview could still publish after a local dispute with a public counterpart. Added scoped snapshot coverage for the owned review without its public endpoint and regressions for edit/publication guards. Recheck before closure.

### 2026-11-30T23:43:41-03:00

Completed on macOS arm64, Go 1.27.4 and LadybugDB 0.17.0. make test test-learning test-experience test-integration passed; make test-learning also passed after final review. Scoped material now includes both local evidence sets and redacts a public endpoint from a private-only bundle while binding the local review. A stale preview is rejected and an active dispute prevents publication; an attributed split allows edits with both original revisions inspectable. Tests cover both named successors, overlap/missing facts, invalid ordinals, out-of-page counterparts, combined budget, warm index deletion, rollback, tombstones, restart and B packet equality. Focused store race tests ×3, go vet and contract examples passed. Native README and v14/v15 matrix: absent capability refused, original raw reconciliation history byte-identical and original receipt replayed, old binary refused upgraded file, new write replayed. Regression tests reproduce and close both independent review findings.

### 2026-11-30T23:44:40-03:00

Follow-up for malformed imported reviews: when one multi-endpoint review contains a damaged revision reference, withhold the complete group. Native store race checks also cover invalid IDs, duplicate families and incomplete ordinals.

<!-- kadai:log:end -->
