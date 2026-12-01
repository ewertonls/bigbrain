---
kadai: task
id: "BB-0078"
title: "Select qualified advice and explain conflicts before ranking"
status: "todo"
parent: BB-0061
depends_on: [BB-0076, BB-0070, BB-0068, BB-0021]
---
Unqualified or incompatible records can dominate a raw similarity candidate set. Apply static scope/lifecycle/qualification filters before bounded candidate selection where possible. Deliver the operation through the canonical CLI and daemon so the next slice can exercise it.

Package INT-014 · F02, F03, F07, F09 · core track.

## Implementation boundary

QueryWithProgress truncates the final result, hybrid limits vector/neighbour seeds and visibleMemories checks active record status. These are insufficient to qualify guidance or discover an off-page conflict.

[internal/store/retrieval.go](../../internal/store/retrieval.go) · [internal/store/hybrid.go](../../internal/store/hybrid.go) · [internal/store/search.go](../../internal/store/search.go) · [internal/store/propagation.go](../../internal/store/propagation.go) · [internal/store/reconciliation.go](../../internal/store/reconciliation.go)

Apply static gates to scoped candidates and bounded refill after dynamic checks. Inspect current local evidence and visible recorded conflicts on every advice read now. Withhold unresolved pairs, including when expansion hits its limit. Derive global eligibility from public state alone.

Outside this slice — replacing current raw query ranking, learned usefulness scoring.

## Prerequisites

- BB-0076 · Qualify a candidate and establish its first immutable revision.
- BB-0070 · Evaluate bounded task conditions with three-valued logic.
- BB-0068 · Freeze evaluation partitions and build invariant fixtures.
- BB-0021 · Combine text, vector, and graph signals and explain each result.

## Acceptance criteria

- Wrong-context, unreviewed or superseded candidates cannot become direct recommendations.
- Relevant eligible records behind ineligible top hits can be found within bounded refill.
- Conflicts across different knowledge IDs cannot be hidden by independent ranking.
- In the same-topic guidance fixture, only the qualified, current, compatible revision with all required facts can be recommended. Exercise an unreviewed candidate, a dispute, a superseded revision, incompatible context and a missing prerequisite. Preserve conditional or withheld status through this surface.

## Verification

Build a high-ranked ineligible prefix plus an eligible match beyond it. Compare completed search to exhausted refill and conflict budgets. Include a visible conflicting counterpart under another ID outside the original page. Exercise text fallback, stable ties and unchanged raw query results.

Existing checks to extend · [hybrid_test.go](../../internal/store/hybrid_test.go) · [propagation_test.go](../../internal/store/propagation_test.go).

[Design scenarios E04, E07, E15, E16](../../docs/intelligence/evals/SCENARIOS.json). [Selection gates and refill](../../docs/intelligence/implementation/RETRIEVAL-AND-APPLICABILITY.md#processing-order) · [Predicate semantics](../../docs/intelligence/implementation/RETRIEVAL-AND-APPLICABILITY.md#applicability-rules) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).
