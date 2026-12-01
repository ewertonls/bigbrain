---
kadai: task
id: "BB-0068"
title: "Freeze evaluation partitions and build invariant fixtures"
status: "todo"
parent: BB-0061
depends_on: [BB-0067, BB-0023]
---
Recall improvements alone cannot establish that agents make better decisions. Translate relevant design scenarios into the existing acceptance harness.

Package INT-003 · F01, F03, F09 · core track.

## Implementation boundary

The existing oracle checks source retrieval and ranking. Its held-out queries are documented publicly and cannot serve as blind coding-task solutions.

[tests/acceptance/main.go](../../tests/acceptance/main.go) · [tests/acceptance/memory.go](../../tests/acceptance/memory.go) · [tests/memory/held-out.json](../../tests/memory/held-out.json) · [docs/MEMORY-EVALUATION.md](../../docs/MEMORY-EVALUATION.md)

Assign whole incident families and shared patch ancestry to one partition with a temporal cutoff. Fix model, budgets, seed, corpus and environment. Report hard-constraint outcomes independently of speed. Begin with deterministic fixtures.

Outside this slice — claiming performance gains before experiments, a large benchmark platform.

## Prerequisites

- BB-0067 · Prove the storage and wire contracts for the first learning loop.
- BB-0023 · Compare hybrid retrieval with the Foundation baselines.

## Acceptance criteria

- Fixtures detect deliberate missing evidence, wrong-context guidance and duplicate support.
- Held-out oracle artifacts are excluded from agent input.
- Harness records model/adapter/retrieval/settings fingerprints and reports unavailable usage.

## Verification

Run the existing memory harness plus a dry run from isolated database copies. Seed a duplicate incident, an unavailable evidence ID, an incompatible task and a leaked oracle marker. Reject the contaminated run and retain its manifest. Verify score precedes ingestion in the event log.

Existing checks to extend · [memory.go](../../tests/acceptance/memory.go) · [fixture.json](../../tests/memory/fixture.json).

[Design scenarios E01, E02, E24](../../docs/intelligence/evals/SCENARIOS.json). [Experiment design](../../docs/intelligence/evals/EVALUATION-PLAN.md#6-frozen-and-online-learning-are-different-experiments) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).
