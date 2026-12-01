---
kadai: task
id: "BB-0091"
title: "Demonstrate qualified transfer to a different project"
status: "todo"
parent: BB-0062
depends_on: [BB-0081, BB-0086, BB-0083, BB-0068]
---
Reusing an exact past answer does not prove a transferable lesson. Use different source and target projects/tasks while preserving relevant conditions.

Package INT-022 · F02, F03, F04, F07, F09 · extended track.

## Implementation boundary

verifyLearning checks an approved global text, a project-specific applies edge and counterevidence. It does not measure applicability or target-specific verification on held-out work.

[tests/acceptance/learning.go](../../tests/acceptance/learning.go) · [tests/acceptance/agents.go](../../tests/acceptance/agents.go) · [tests/acceptance/memory.go](../../tests/acceptance/memory.go)

Transfer the clean-directory verification principle. Gate platform-specific commands on the target facts. Use actual separate task instances and record the observed limitations of a small demonstration.

Outside this slice — treating a same-repository replay as held-out transfer.

## Prerequisites

- BB-0081 · Interpret recorded disputes, context splits and supersession for advice.
- BB-0086 · Keep global-lesson applications and their outcomes project-local.
- BB-0083 · Demonstrate the qualified learning loop across two sessions.
- BB-0068 · Freeze evaluation partitions and build invariant fixtures.

## Acceptance criteria

- Transfer works through reviewed global content without raw source access.
- Wrong-context transfer is withheld or clearly conditional.
- Results state model, task set, budgets and limitations rather than a generalized intelligence claim.
- In the same-topic guidance fixture, only the qualified, current, compatible revision with all required facts can be recommended. Exercise an unreviewed candidate, a dispute, a superseded revision, incompatible context and a missing prerequisite. Preserve conditional or withheld status through this surface.

## Verification

Use two private projects with different libraries and a third incompatible target. Score target checks before recording their results. Produce reviewed public projection, briefing receipts, scoped outcomes and a counterexample leading to a narrower revision. Audit holdout access and compare hard constraints independently of time.

Existing checks to extend · [learning.go](../../tests/acceptance/learning.go) · [agents.go](../../tests/acceptance/agents.go).

[Design scenarios E01, E04, E05, E09, E10, E24](../../docs/intelligence/evals/SCENARIOS.json). [Public projection](../../docs/intelligence/implementation/LEARNING-LOOP.md#11-cross-project-release) · [Experiment design](../../docs/intelligence/evals/EVALUATION-PLAN.md#6-frozen-and-online-learning-are-different-experiments) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

[Product demonstration](../../docs/intelligence/product/VISION.md).
