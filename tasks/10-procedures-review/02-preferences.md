---
kadai: task
id: "BB-0084"
title: "Apply scoped explicit preferences and preserve corrections"
status: "done"
parent: BB-0063
depends_on: [BB-0076, BB-0080, BB-0066]
---
Useful personalization needs precedence and correction rules, not broad personality inference. Represent explicit declarations with topic, value, origin, scope, conditions and revision. Deliver the operation through the canonical CLI and daemon so the next slice can exercise it.

Package INT-024 · F06, F09 · extended track.

## Implementation boundary

The preference memory type supplies a label with generic text/source fields. Project binding resolves a scope, but neither establishes declaration origin, precedence or a specialized preference contract.

[internal/protocol/protocol.go](../../internal/protocol/protocol.go) · [internal/store/history.go](../../internal/store/history.go) · [cmd/bigbrain/project.go](../../cmd/bigbrain/project.go) · [cmd/bigbrain/context.go](../../cmd/bigbrain/context.go)

Define topic, value, user binding, scope, origin, conditions, exceptions and expected revision. Apply current instructions and repository constraints first, then a compatible project default, then a global one. Leave legacy prose unqualified until reviewed.

Use one transaction for the domain change and receipt. Check replay, altered-body key reuse and scoped reads after restart. Cover relevant old/unknown data, deletion/tombstones and derived-index effects. [Write, migration and deletion contract](../../docs/intelligence/implementation/MIGRATION-AND-COMPATIBILITY.md#4-idempotency-and-retry-details)

Outside this slice — sensitive profiling, a personality taxonomy.

## Prerequisites

- BB-0076 · Qualify a candidate and establish its first immutable revision.
- BB-0080 · Render bounded advice and actionable reasons to abstain.
- BB-0066 · Revise qualified knowledge and restore prior content safely.

## Acceptance criteria

- A remembered Go preference does not override a current Rust project task.
- Project-specific defaults take the documented precedence over global defaults.
- Corrections retain history without repeated prompts for already authorized edits.
- In the same-topic guidance fixture, only the qualified, current, compatible revision with all required facts can be recommended. Exercise an unreviewed candidate, a dispute, a superseded revision, incompatible context and a missing prerequisite. Preserve conditional or withheld status through this surface.

## Verification

Test an explicit Rust task against a remembered Go preference, a project default against a global one and a later explicit correction. Verify earlier revisions remain visible, same-key correction is idempotent and another project learns no private preference.

Existing checks to extend · [protocol_test.go](../../internal/protocol/protocol_test.go) · [agents.go](../../tests/acceptance/agents.go).

[Design scenarios E13, E14](../../docs/intelligence/evals/SCENARIOS.json). [Scoped preferences](../../docs/intelligence/product/FEATURES.md#f06-user-modeling) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

[CLI and review workflow](../../docs/intelligence/implementation/INTEGRATION-AND-UX.md#10-settings-and-effective-policy).

<!-- kadai:log:start -->

## Log

### 2026-12-01T00:29:15-03:00

Recovered ready state at 0d73512. Implementing explicit user declarations with a scope/user/topic-bound family, immutable guarded revisions, separate negotiated writes/reads, and an opt-in preference briefing. Existing task advice, raw prose and historical packet fingerprints remain separately negotiated. Verification will cover Rust instructions, repository constraints, global/project precedence, correction, erasure/retry and cross-project reads.

### 2026-12-01T00:32:48-03:00

New packaged CLI passed the native end-to-end preference trial: explicit Rust task and repository binding, conflicting current constraints withheld, project-before-global defaults, conditional private rule without global fallback, domain-specific exception, other user/project isolation, r1/r2 history, replay after restart, family erasure and late retries. The same negotiated preference briefing excluded a pending candidate, withheld a disputed and superseded claim, required missing facts and accepted the qualified compatible warning. In progress: old/new binary matrix, independent review and final repo gates.

### 2026-12-01T00:34:48-03:00

Real binary v17→v18 matrix passed, including original raw receipt and byte-identical legacy advice, two old-daemon refusals and old-binary refusal after upgrade. First full gate revealed a v16 test fixture incorrectly retained v18 tables during its simulated downgrade. Independent review also found deleting an imported family with a missing intermediate ordinal could leave the missing row’s original receipt live. Fix the catalog fixture and guard incomplete history before acknowledging erasure or offering a current default; rerun the independent probe and full gates.

### 2026-12-01T00:36:29-03:00

Two real concurrent CLI writers now demonstrated exactly one r2 and one STALE_REVISION. The winning receipt replayed after restart. Native learning, experience and integration gates passed. A separate import probe found that one 4 MiB malformed identity was copied into the client process before rejection; bound native query projections alongside the ordinal integrity fix, then rerun the probes and gates.

### 2026-12-01T00:37:29-03:00

Independent re-review reproduced both fixes with race: a missing middle ordinal withholds guidance and refuses erasure before acknowledging it, preserving head and receipts; the 4 MiB malformed imported topic was rejected after roughly 3.2 KiB of Go allocations (previously 12.6 MB). The v16 compatibility fixture now builds the actual historic catalog and replays its frozen receipt. Focused probes passed twice locally. Running the terminal four-gate and v17/v18 matrix on the corrected build.

### 2026-12-01T00:38:34-03:00

Closed on macOS arm64, Go 1.27.4 and LadybugDB 0.17.0. The corrected build passed make test test-learning test-experience test-integration, go vet, full protocol/store/daemon race and three independent focused race repetitions. Two authentic binaries verified v17 receipt replay, byte-identical serialized ordinary advice, refusal of absent capabilities and refusal to reopen an upgraded v18 catalog. The packaged preference runner covers E13/E14 explicit correction and the five same-topic controls, with no inferred-preference promotion. Two independent concurrent writers produced exactly one r2 and one stale request; the accepted correction replayed after restart.

<!-- kadai:log:end -->
