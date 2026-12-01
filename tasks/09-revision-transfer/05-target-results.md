---
kadai: task
id: "BB-0086"
title: "Keep global-lesson applications and their outcomes project-local"
status: "done"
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

<!-- kadai:log:start -->

## Log

### 2026-11-30T23:59:14-03:00

Implementation starts from d5a578a. Existing applications resolve only an owning-project revision. Targeted public writes will opt into their own negotiated route, keep a project-owned stable application and attach its exact public ordinal. Public eligibility is evaluated before annotating the current target with live observed evidence.

### 2026-12-01T00:02:37-03:00

Verified on real v16/v17 executables on macOS arm64. The v16 daemon rejected both negotiated public operations before sending the request. The migrated catalog returned a byte-identical private application and replayed its v16 receipt. First public advice was untested; public recording and replay succeeded, and v16 refused the v17 catalog. Focused packet checks cover budget redaction, local utility versus task success and fingerprint changes. Integration and evidence-count review continue.

### 2026-12-01T00:05:27-03:00

A/B native transfer acceptance, four Make gates, protocol/daemon/store race and exact old/new compatibility passed. Review then reproduced a public application reported independently verified in episode history after one of two equally valid receipts was retracted, while its target summary had zero verified episodes. History and synthesis now share the transfer proof check; the original probe passes with race. Two independent malformed-catalog probes also reproduced mismatched event ownership receiving public credit and invalid legacy receipt JSON aborting advice. Fix and isolate both before closing.

### 2026-12-01T00:07:35-03:00

Both malformed-import probes now pass independently with race. The original v1 advice route also preserves its own packet sizing and fingerprint: an unchanged v16 CLI returned byte-identical public advice before and after daemon upgrade. A v10 candidate migration exercised the same original byte-preserving snapshot path. Final mixed valid/invalid receipt order and native gates pending.

### 2026-12-01T00:09:34-03:00

Final macOS arm64 validation passed: make test test-learning test-experience test-integration; go vet; full store, protocol and daemon race; versioned binary replay and response comparisons; three independent corrupt-import probes x3. Selective loss of a proof now agrees across advice, episode read and synthesis. A live valid check can establish the execution alongside an unreadable receipt in either physical order. The native A/B fixture verified scoped use and corrections, two ranked publications, untested transfer, missing/incompatible context, private erasure, public withdrawal and restart. Counters describe observed episodes per category; overlapping categories and correlated trials do not establish independent benefit.

<!-- kadai:log:end -->
