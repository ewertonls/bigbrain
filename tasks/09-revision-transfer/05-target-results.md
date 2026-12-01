---
kadai: task
id: "BB-0086"
title: "Keep global-lesson applications and their outcomes project-local"
status: "todo"
parent: BB-0062
depends_on: [BB-0072, BB-0077, BB-0082]
---
A global lesson must not silently pool private outcomes across projects. Store target-project applications and usefulness summaries in that project. Deliver the operation through the canonical CLI and daemon so the next slice can exercise it.

Package INT-021 · F04, F05 · extended track.

## Implementation boundary

Scoped EdgeAdjustment already isolates feedback on global edges. Independent published memory can survive origin deletion. Rich application statistics need the same visibility discipline even for diagnostics.

[internal/store/feedback.go](../../internal/store/feedback.go) · [internal/store/publication.go](../../internal/store/publication.go) · [internal/store/feedback_test.go](../../internal/store/feedback_test.go) · [internal/store/history.go](../../internal/store/history.go)

Use public evidence for the global eligibility decision, then annotate target-local evidence with its scope. Start with transfer untested for a fresh target. Never pool local outcome counts implicitly.

Use one transaction for the domain change and receipt. Check replay, altered-body key reuse and scoped reads after restart. Cover relevant old/unknown data, deletion/tombstones and derived-index effects. [Write, migration and deletion contract](../../docs/intelligence/implementation/MIGRATION-AND-COMPATIBILITY.md#4-idempotency-and-retry-details)

Outside this slice — automatic cross-project success aggregation.

## Prerequisites

- BB-0072 · Publish exactly the reviewed public fields of one revision.
- BB-0077 · Record exact-revision applications and their assessed usefulness.
- BB-0082 · Invalidate local dependent advice when material evidence changes.

## Acceptance criteria

- Changing private evidence/statistics in project A leaves project B's outputs unchanged.
- Target results attach to the exact published revision.
- Untested transfer is disclosed without blocking a narrow verification recommendation.
- In the same-topic guidance fixture, only the qualified, current, compatible revision with all required facts can be recommended. Exercise an unreviewed candidate, a dispute, a superseded revision, incompatible context and a missing prerequisite. Preserve conditional or withheld status through this surface.

## Verification

Record target B using exact public rev 1. Change private results, counts and source state in A. Compare B’s selection, rank, counts, reasons and fingerprints. Change B’s outcome and repeat in A. Only an authorized public change alters common state.

Existing checks to extend · [feedback_test.go](../../internal/store/feedback_test.go) · [learning.go](../../tests/acceptance/learning.go).

[Design scenarios E09, E10, E11](../../docs/intelligence/evals/SCENARIOS.json). [Public projection](../../docs/intelligence/implementation/LEARNING-LOOP.md#11-cross-project-release) · [Application transitions](../../docs/intelligence/implementation/LEARNING-LOOP.md#7-apply-guidance-to-another-task) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

[Data boundaries and invariants](../../docs/intelligence/architecture/TARGET-ARCHITECTURE.md#10-scope-transfer-and-retraction).
