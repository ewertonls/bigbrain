---
kadai: task
id: "BB-0096"
title: "Compare frozen and sequential learning on held-out tasks"
status: "todo"
parent: BB-0064
depends_on: [BB-0091, BB-0068, BB-0066, BB-0085]
---
Product claims require evidence of better task behavior, including regressions. Run matched no-memory/raw/curated/learned conditions with isolated state.

Package INT-033 · F01, F02, F03, F04, F05, F09 · extended track.

## Implementation boundary

Existing evaluation checks retrieved source IDs and embedding calibration. It cannot identify whether advice improves an agent’s independently verified performance.

[tests/acceptance/memory.go](../../tests/acceptance/memory.go) · [tests/acceptance/learning.go](../../tests/acceptance/learning.go) · [tests/memory/fixture.json](../../tests/memory/fixture.json) · [docs/MEMORY-EVALUATION.md](../../docs/MEMORY-EVALUATION.md)

Hold action model/version, instructions, environment, tools, time, output and byte budgets fixed within each comparison. Use deterministic checks as primary outcome and a preregistered bounded pilot. Keep unknown/blocked attempts in assigned denominators. Negative or inconclusive benefit limits claims and informs the next experiment. Record unreported host usage as unavailable.

Outside this slice — combining source-paper percentages as a predicted BigBrain gain, unbounded API spend.

Research basis · The studies motivate separate measurements for task success, constraints, cost and transfer. Their reported effects belong to the original benchmarks. [Comparative results and evaluation ladder](../../docs/intelligence/research/SYNTHESIS.md#8-a-practical-evaluation-ladder)

## Prerequisites

- BB-0091 · Demonstrate qualified transfer to a different project.
- BB-0068 · Freeze evaluation partitions and build invariant fixtures.
- BB-0066 · Revise qualified knowledge and restore prior content safely.
- BB-0085 · Represent reviewed procedures with parameters and stopping checks.

## Acceptance criteria

- Report paired results and uncertainty by task family with no oracle leakage.
- Fewer steps cannot conceal a hard-constraint regression.
- Zero/negative benefit produces a revised scope or failed gate, not a success narrative.
- In the same-topic guidance fixture, only the qualified, current, compatible revision with all required facts can be recommended. Exercise an unreviewed candidate, a dispute, a superseded revision, incompatible context and a missing prerequisite. Preserve conditional or withheld status through this surface.
- Preregister exclusions and thresholds; retain unsuccessful and unscored attempts, paired per-family uncertainty, all hard-constraint failures, and the full cost of synthesis and verification.

## Verification

Run matched no-memory, raw, curated and learned arms; include procedures as a separate arm. Freeze incident families/temporal cutoffs, isolate databases and hide oracle artifacts. In online orders score before learning. Report paired denominators, family-level intervals, recurrence, coverage, wrong-context advice, per-constraint failures and total agent/synthesis/review costs separately from time.

Existing checks to extend · [learning.go](../../tests/acceptance/learning.go) · [memory.go](../../tests/acceptance/memory.go).

[Design scenarios E01, E04, E05, E11, E24](../../docs/intelligence/evals/SCENARIOS.json). [Experiment design](../../docs/intelligence/evals/EVALUATION-PLAN.md#6-frozen-and-online-learning-are-different-experiments) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).
