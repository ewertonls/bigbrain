---
kadai: task
id: "BB-0076"
title: "Qualify a candidate and establish its first immutable revision"
status: "done"
parent: BB-0061
depends_on: [BB-0075, BB-0030]
---
Automatic recommendation requires a stronger contract than an active memory record. Persist qualification review, policy version, allowed scope/kinds and reviewer origin; create the initial immutable revision 1 and current head. Deliver the operation through the canonical CLI and daemon so the next slice can exercise it.

Package INT-013 · F01, F02, F06, F09, F07 · core track.

## Implementation boundary

Ordinary proposals have active record lifecycle. The existing review and publication fields establish attribution but do not provide a versioned qualification policy or knowledge head.

[internal/store/consolidation.go](../../internal/store/consolidation.go) · [internal/store/reconciliation.go](../../internal/store/reconciliation.go) · [internal/store/publication.go](../../internal/store/publication.go) · [internal/protocol/publication.go](../../internal/protocol/publication.go)

Begin with assisted, scope-bound review under existing standing authorization. Create head/revision 1 in the review transaction. Do not require a new human prompt for every authorized capture, or treat a reviewer string as authentication.

Use one transaction for the domain change and receipt. Check replay, altered-body key reuse and scoped reads after restart. Cover relevant old/unknown data, deletion/tombstones and derived-index effects. [Write, migration and deletion contract](../../docs/intelligence/implementation/MIGRATION-AND-COMPATIBILITY.md#4-idempotency-and-retry-details)

Outside this slice — exhaustive proof of semantic consistency, new multi-user auth.

## Prerequisites

- BB-0075 · Accept structured lesson candidates against their source snapshot.
- BB-0030 · Reconcile conflicting claims and verify how B applies a lesson.

## Acceptance criteria

- Candidate/qualified/rejected results are visible and correctly gated.
- Model self-confidence or retrieval frequency alone cannot qualify advice.
- Workflow approval flags are not misrepresented as multi-user authentication.
- Exercise the review inputs for an unreviewed, disputed or superseded candidate and for an incompatible or missing condition. Record state and conditions so the downstream selector can withhold strong advice. A review cannot revive a superseded head.

## Verification

Test accept, reject, narrow and dispute in a project, with expected candidate state and duplicate delivery. Require visible current evidence, conditions, recipe and an attributed policy. Withhold a draft with a visible contradictory claim even under high similarity or high submitted confidence.

Existing checks to extend · [reconciliation_test.go](../../internal/store/reconciliation_test.go) · [publication_test.go](../../internal/store/publication_test.go).

[Design scenarios E13, E14, E15, E19](../../docs/intelligence/evals/SCENARIOS.json). [Scoped review](../../docs/intelligence/implementation/LEARNING-LOOP.md#6-qualify-a-lesson) · [Domain checks](../../docs/intelligence/contracts/README.md#semantic-checks-beyond-json-schema) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

[Decision rationale](../../docs/intelligence/architecture/DECISIONS.md#admission-and-review-policy).

<!-- kadai:log:start -->

## Log

### 2026-11-30T22:32:54-03:00

Assisted review reads a standing policy from review-policy.json in the selected database directory, under its local OS-account boundary. Each grant fixes project, attributed reviewer, origin and allowed knowledge kinds. An absent/mismatched grant fails closed; healthy exact replays still precede policy/snapshot changes. Accept will compare the pre-submission snapshot with only its own candidate excluded, and validate current scoped conflict and support. Target applicability remains a retained condition for later selection.

### 2026-11-30T22:34:48-03:00

Native CLI workflow and README example passed, including refusal without a standing grant, immutable revision 1 after reopen, replay after revocation, scoped read and support loss. First full suite found a regression against the real v8 spike catalog: v11 review cleanup ran in the historical delete primitive. Move it into the versioned public deletion transaction and repeat migration and lifecycle gates. Limit review projection in preparation and admission to the effective decision.

### 2026-11-30T22:35:50-03:00

Correction verified: the real v8 scope fixture passed with the unchanged historical delete primitive. Scoped knowledge read, revoke/replay and missing support passed through the native CLI; -race x3 exercised real qualification, scope, deletion and review chains. A separate v10→v11 migration froze a pre-existing candidate and its receipts. Pending final independent review.

### 2026-11-30T22:37:09-03:00

Final independent review found the policy opener followed symlinks. It now opens the regular file without following the final link, checks the effective owner and POSIX mode on the open descriptor, and rejects group/world-writable policy files. Added regression checks. The full native Foundation and integration harness passed all 27 reported checks on v11.

### 2026-11-30T22:37:32-03:00

Final gates passed on macOS arm64: make test, make test-experience, go vet, focused store race x3 and protocol race x5. Exercised accept/reject/narrow/dispute, predecessor races, high-confidence/high-use disputes, losing supersession, missing/mismatched/matching target facts, source removal, expected base, rollback and replay. Both identified review issues were fixed and retested. README example ran with the owner-controlled policy file.

<!-- kadai:log:end -->
