---
kadai: task
id: "BB-0074"
title: "Prepare a scoped snapshot for external lesson synthesis"
status: "todo"
parent: BB-0061
depends_on: [BB-0073, BB-0070, BB-0027]
---
A connected agent needs attributable observations and current lessons to propose a useful generalization. Prepare selected experiences with both failure and success evidence, relevant knowledge and visible conflicts. Deliver the operation through the canonical CLI and daemon so the next slice can exercise it.

Package INT-011 · F01, F02, F09 · core track.

## Implementation boundary

Consolidate only consumes active original evidence in its project. Native synthesis groups excerpts. operation serializes store access with databaseMu.

[internal/store/consolidation.go](../../internal/store/consolidation.go) · [internal/protocol/consolidation.go](../../internal/protocol/consolidation.go) · [internal/daemon/server.go](../../internal/daemon/server.go) · [internal/store/history.go](../../internal/store/history.go)

Fingerprint only the bounded visible inputs and effective revisions used. Treat tool text as evidence. Return failed and successful attempts, contrary evidence, missing facts and producer metadata slots to the connected agent for concise synthesis outside locks.

Outside this slice — background scheduling, a required model provider.

Research basis · Compare a failed attempt with its checked correction and return a bounded bundle to the producer. [ExpeL on contrastive evidence](../../docs/intelligence/research/EXPEL.md#42-prioritize-contrastive-evidence) · [ACE on proposed edits](../../docs/intelligence/research/ACE.md#42-treat-generated-changes-as-proposals)

## Prerequisites

- BB-0073 · Record attempts, execution results and corrections through the CLI.
- BB-0070 · Evaluate bounded task conditions with three-valued logic.
- BB-0027 · Consolidate observations and propose local lessons.

## Acceptance criteria

- No generation happens inside the daemon or under its store mutex.
- Unrelated feedback activations and vector cache changes do not stale a bundle.
- Private source metadata is absent outside its selected scope.

## Verification

Prepare twice from identical material evidence, then mutate feedback counts, cache or another project. Compare bytes/fingerprint. Change a relied-on assessment or invalidate a source and detect the material change. A slow disconnected producer leaves ordinary reads available.

Existing checks to extend · [consolidate_test.go](../../internal/store/consolidate_test.go) · [server_test.go](../../internal/daemon/server_test.go).

[Design scenarios E01, E10, E12, E19](../../docs/intelligence/evals/SCENARIOS.json). [Evidence bundle](../../docs/intelligence/implementation/LEARNING-LOOP.md#3-prepare-a-synthesis-bundle) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

[Connected producer contract](../../docs/intelligence/prompts/LEARNING-PRODUCER.md).
