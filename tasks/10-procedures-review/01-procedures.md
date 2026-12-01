---
kadai: task
id: "BB-0085"
title: "Represent reviewed procedures with parameters and stopping checks"
status: "done"
parent: BB-0063
depends_on: [BB-0066, BB-0081]
---
General lessons need richer structure before they can become reliable reusable skills. Store bounded procedure steps, typed parameters, prerequisites, expected observations and stopping conditions. Deliver the operation through the canonical CLI and daemon so the next slice can exercise it.

Package INT-023 · F05, F08 · extended track.

## Implementation boundary

A procedural memory is currently free text and source. The sample knowledge schema reserves procedure as a kind but has no structured step or parameter payload.

[internal/protocol/protocol.go](../../internal/protocol/protocol.go) · [internal/store/history.go](../../internal/store/history.go) · [cmd/bigbrain/context.go](../../cmd/bigbrain/context.go)

Define a specialized bounded schema first. Render whole validated steps with their essential checks or omit the procedure. Keep execution with the connected agent. E18 composition needs evidence from single-procedure evaluation and is outside this release.

Use one transaction for the domain change and receipt. Check replay, altered-body key reuse and scoped reads after restart. Cover relevant old/unknown data, deletion/tombstones and derived-index effects. [Write, migration and deletion contract](../../docs/intelligence/implementation/MIGRATION-AND-COMPATIBILITY.md#4-idempotency-and-retry-details)

Outside this slice — nested workflow composition, a workflow execution engine.

Research basis · Keep each parameterized procedure alongside a concrete example and the observations needed to verify it. [MemP procedure representation](../../docs/intelligence/research/MEMP.md#4-proposed-representation-for-bigbrain) · [Agent Workflow Memory procedure model](../../docs/intelligence/research/AGENT-WORKFLOW-MEMORY.md#4-proposed-bigbrain-procedure-model)

## Prerequisites

- BB-0066 · Revise qualified knowledge and restore prior content safely.
- BB-0081 · Interpret recorded disputes, context splits and supersession for advice.

## Acceptance criteria

- A parameter or prerequisite mismatch prevents ready-to-apply advice.
- Steps retain validation and exit conditions in exports and briefings.
- Generated procedures cannot execute code merely by being stored or retrieved.
- In the same-topic guidance fixture, only the qualified, current, compatible revision with all required facts can be recommended. Exercise an unreviewed candidate, a dispute, a superseded revision, incompatible context and a missing prerequisite. Preserve conditional or withheld status through this surface.

## Verification

Round-trip an ordered procedure with typed parameters, a source example, prerequisites, expected observations, stop/failure actions, exit checks and revision. Substitute an incompatible OS or missing parameter. Preview must suppress ready-to-use steps; stored instructions produce no side effects.

Existing checks to extend · [protocol_test.go](../../internal/protocol/protocol_test.go) · [learning.go](../../tests/acceptance/learning.go).

[Design scenarios E04, E11, E17, E19](../../docs/intelligence/evals/SCENARIOS.json). [Adaptive strategies](../../docs/intelligence/product/FEATURES.md#f05-adaptive-strategies) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

<!-- kadai:log:start -->

## Log

### 2026-12-01T00:39:47-03:00

Started after BB-0084 (de4e119). Implementing a bounded, typed procedure payload on the existing reviewed candidate/revision family. Its ordered steps, expected observations, failure/stop actions and exit checks are data. An opt-in negotiated advice request supplies typed parameter bindings; incompatible/incomplete inputs suppress all steps. Plan to exercise stored and restored snapshots, historical client bytes, same-topic negative controls and absence of execution side effects.

### 2026-12-01T00:44:19-03:00

Native packaged runner passed it end to end: reviewed ordered procedure and data-only shell canary, bounded whole preview, unknown inputs and wrong OS/types, exact 9223372036854775807 through the CLI, combined preference briefing, pending/disputed/superseded controls, r1→r2→restore r3, historical r1 application, erasure/tombstone replay and private-project isolation. First altered-key test accidentally removed the sole step reference to a parameter; it correctly failed schema admission. The corrected valid alteration triggered IDEMPOTENCY_CONFLICT. Pending mixed-version, independent review and full gates.

### 2026-12-01T00:46:58-03:00

Real v18/v19 consumers passed: two old-daemon refusals, structured read fallback to v18, three prior advice envelopes byte-identical in presence of a procedure, ordinary warning bytes unchanged, old exact procedure read refused and outside-project ID hidden. Review is tightening two gaps before final acceptance: references in the shared statement and verification recipe also need declared inputs; a structurally valid replacement of reviewed steps needs to be checked against the acceptance record independently of its source proposal.

### 2026-12-01T00:48:31-03:00

After binding the immutable procedure payload to its acceptance digest, the native two-process demo, mixed-binary matrix, reviewed-step replacement probe and all obligation/parameter race tests passed. A recipe with an undeclared placeholder and incomplete common statement now fail admission. Both raw receipt replay and the response precision probe still pass. The full Go/native gates are running against the final catalog.

### 2026-12-01T00:49:42-03:00

Independent probe confirmed a malformed imported acceptance missing its material snapshot could still recommend the unchanged procedure. The revision digest blocked step tampering and type downgrade, but did not bind the approval fields. Binding the canonical approval together with the canonical revision, rejecting missing fields, and testing even a different well-formed snapshot before final closure.

### 2026-12-01T00:51:51-03:00

Closed on macOS arm64. The four Make gates, full store/daemon/protocol race, go vet, Ajv schema checks and ruff passed. The independent race probes verified changed step, type downgrade, absent or validly replaced source snapshot and missing evidence all prevent direct advice. Procedure reads remain possible after their private proposal is erased, with the original approval digest. A final bounded-read regression preserved the identity/unknown projection for oversized legacy public records; focused store race x2 and the v18/v19 CLI matrix passed again on that build. The matrix replayed the original candidate and matched three serialized old advice packets. Executable text remained inert throughout.

<!-- kadai:log:end -->
