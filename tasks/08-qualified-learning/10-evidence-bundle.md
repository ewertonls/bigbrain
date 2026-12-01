---
kadai: task
id: "BB-0074"
title: "Prepare a scoped snapshot for external lesson synthesis"
status: "done"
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

<!-- kadai:log:start -->

## Log

### 2026-11-30T22:20:58-03:00

The canonical CLI will negotiate the read-only learning-prepare-v1 operation. The snapshot binds the project, episode, expected base and ordered material records. Read transport releases the database mutex before writing the response. Verification will compare successive CLI responses across a foreign write, restart and source invalidation, and exercise a blocked producer response concurrently with another graph read.

### 2026-11-30T22:22:16-03:00

Native make test-experience passed: prepare showed both attempts, three effective assessments and attributed evidence; a project-B write plus daemon restart preserved project A bytes. Invalidating the cited source changed its digest. Daemon transport test held a producer in Write until disconnect and completed another graph operation concurrently. Full make test passed before the final store fixture additions.

### 2026-11-30T22:23:07-03:00

Diff review identified a bounded-read gap in the legacy evidence graph: the generic link operation can add more derived_from or review-side links than the original consolidation/reconciliation writer creates. Limit those lookups and explicitly represent ambiguous review sides before closing the card. Material snapshot/cache/restart tests and the three runnable README examples have passed.

### 2026-11-30T22:23:26-03:00

Follow-up review corrected the previous entry: Store.Link rejects the reserved derived_from and reconciliation-side writes, even though the wire accepts arbitrary labels. Bounding legacy reads and representing ambiguous existing data remains useful for imported or inconsistent graphs. The normal path is already protected.

### 2026-11-30T22:24:39-03:00

Final macOS arm64 / LadybugDB 0.17 gates passed: make test, make test-experience, go vet, -race -count=3 for bundle store/daemon tests and -race -count=5 for protocol. Actual feedback and population of the vector cache preserved bytes. Correcting an assessment, invalidating its original source, and deleting it each changed the snapshot. Covered source-group and confirmation metadata, missing facts, legacy nulls, current versus stale base, scoped contrary evidence, ambiguous historical review sides and exact 1 MiB framing. The graph inspection budgets are documented. CLI examples passed against a fresh database.

<!-- kadai:log:end -->
