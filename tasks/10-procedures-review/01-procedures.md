---
kadai: task
id: "BB-0085"
title: "Represent reviewed procedures with parameters and stopping checks"
status: "todo"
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
