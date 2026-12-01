---
kadai: task
id: "BB-0066"
title: "Revise qualified knowledge and restore prior content safely"
status: "done"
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

<!-- kadai:log:start -->

## Log

### 2026-11-30T23:18:05-03:00

Retained the documented knowledge-revise-v1 request. Replacement binds a pending candidate to its current family/base. Restore prepares the original proposal experience against the current head, revalidates source material and current authority, and creates a fresh ordinal carrying revert_revision. A test will restore a previous restore and reject erased or invalidated material. Native acceptance uses independently scoped candidate evidence and two real CLI writers. Preserved the pre-change v13 binary for negotiation checks.

### 2026-11-30T23:19:37-03:00

Native two-binary check on macOS arm64 (v13 before/after): a new client received UNSUPPORTED_CAPABILITY against the old daemon; its revision-1 qualification receipt replayed on the new daemon, which advanced to r2 and restored r1 as r3. The old daemon reopened r3, then the new daemon still read revert_revision=1 and replayed both write IDs. No catalog bump was needed. Store rollback on injected precommit failure, grant checks, stale/removed sources and repeated restores to r5 passed, including three focused race runs. Schema examples also passed.

### 2026-11-30T23:20:41-03:00

Two real CLI writers carrying valid independent candidates raced on revision 1. Exactly one advanced to revision 2. The embedded-resource counterexample narrowed eligibility, a stale edit and stale restore failed, and a fresh review restored original content at revision 3. After restart and even after family deletion, the original applied event and independently checked execution remained tied to revision 1. Native receipt replay, changed-body reuse, project isolation and deletion tombstones passed. All four make test/test-learning/test-experience/test-integration gates passed. A final read check also rejects impossible restore provenance in imported advice.

### 2026-11-30T23:21:27-03:00

Independent review reproduced a valid restore that could never succeed. Revision 2 was supported by original evidence inherited through its base, while its episode had no direct citations. A later head cited independent evidence; ordinary preparation then omitted the old support even with an intact approved revision. The reviewer observed support=current and STALE_SNAPSHOT. Card remains open. Add a negotiated knowledge prepare-restore read binding the requested earlier ordinal and its original material to the current head; keep existing prepare and historical receipt fingerprints stable. Repeat the physical regression and native gates before closure.

### 2026-11-30T23:24:17-03:00

Closed both independent review findings. knowledge prepare-restore binds the selected original approval, ordinal, direct and inherited material to the current head. TestRestoreIncludesObservationsFromTheHistoricalBase restored rev 2 as rev 4 despite its empty episode and an independent current head. Restore lineage also rejects interchange of snapshots for identical content. Producer rationale stays on the proposal. Independent re-review and fresh make test test-learning test-experience test-integration passed on macOS arm64. Go vet, gofmt, schema examples, targeted race x3, and a real old/new v13 matrix passed. The CLI race, restart, tombstones and the original same-topic negative controls remain covered.

<!-- kadai:log:end -->
