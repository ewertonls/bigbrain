---
kadai: task
id: "BB-0095"
title: "Measure cold, warm and degraded local advice costs"
status: "todo"
parent: BB-0064
depends_on: [BB-0091, BB-0080, BB-0068]
---
The local 2-vCPU/8-GB target needs measurements and predictable fallback behavior. Measure warm/cold advice, rebuilds, memory use and corpus scaling separately from model synthesis.

Package INT-032 · F03, F09 · extended track.

## Implementation boundary

The current harness already measures retrieval, pinned cutoffs and model fallback. Existing results compare retrieval configurations, not task-advice cost.

[internal/store/hybrid.go](../../internal/store/hybrid.go) · [internal/store/vector_cache.go](../../internal/store/vector_cache.go) · [internal/store/embeddings.go](../../internal/store/embeddings.go) · [tests/acceptance/memory.go](../../tests/acceptance/memory.go) · [tests/acceptance/cutoff.go](../../tests/acceptance/cutoff.go) · [docs/MEMORY-EVALUATION.md](../../docs/MEMORY-EVALUATION.md)

Use measured distributions to set a supported corpus and provisional latency/RSS targets. Treat byte caps and hook deadline as hard constraints. Measure fallback and foreground responsiveness under load before changing ranking.

Outside this slice — new neural reranker without comparative evidence.

## Prerequisites

- BB-0091 · Demonstrate qualified transfer to a different project.
- BB-0080 · Render bounded advice and actionable reasons to abstain.
- BB-0068 · Freeze evaluation partitions and build invariant fixtures.

## Acceptance criteria

- Report hardware, corpus, encoder, cache state, percentiles and missing data.
- Hook deadline and exact byte budgets hold under degraded retrieval.
- No unmeasured performance target is presented as a result.
- In the same-topic guidance fixture, only the qualified, current, compatible revision with all required facts can be recommended. Exercise an unreviewed candidate, a dispute, a superseded revision, incompatible context and a missing prerequisite. Preserve conditional or withheld status through this surface.

## Verification

Benchmark under a recorded 2-vCPU/8-GiB CPU-only profile with small and growth corpora, cold startup, warm cache, cache rebuild and absent model. Record p50/p95, sample size, RSS, scope, revision, candidate work, cancellation and UTF-8 bytes. Measure synthesis separately.

Existing checks to extend · [cutoff.go](../../tests/acceptance/cutoff.go) · [memory.go](../../tests/acceptance/memory.go).

[Design scenarios E07, E08, E23](../../docs/intelligence/evals/SCENARIOS.json). [Resource measurements](../../docs/intelligence/evals/EVALUATION-PLAN.md#9-local-performance-and-deployment-measurements) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

[Decision rationale](../../docs/intelligence/architecture/DECISIONS.md#performance-envelope).
