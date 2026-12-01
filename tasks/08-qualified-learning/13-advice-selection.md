---
kadai: task
id: "BB-0078"
title: "Select qualified advice and explain conflicts before ranking"
status: "done"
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

<!-- kadai:log:start -->

## Log

### 2026-11-30T22:48:07-03:00

Selected 16-row refill batches, at most 128 inspected current qualified revisions and 16 visible conflicts per revision. Scope and current qualified heads prefilter native candidates; relevance, live evidence, conditions and independent conflict lookup precede final item selection. Native JSON_EXTRACT is an optional extension absent from the offline binding, so v13 will backfill a searchable statement from existing revision payloads in the migration transaction.

### 2026-11-30T22:50:30-03:00

Conflict probe passed on physical LadybugDB independently of the candidate rank: two scoped families, post-qualification source dispute, losing supersession, conservative untyped context split and visibility-filtered expansion bounds. Protocol tests exercised strict input, UTF-8 budgets and withholding imperative text for conditional items. Next gate is the integrated CLI against v13, with text fallback and verified local Blink.

### 2026-11-30T22:52:06-03:00

Initial native end-to-end gate uncovered a LadybugDB prepared-statement LIST_CONCAT type error in the lexical paging query that the protocol and conflict suites did not reach. Independent review also flagged incomplete imported recipes and local approval grants. Correct the paging and gate imported records before rendering, then repeat fallback, Blink, upgrade and CLI checks.

### 2026-11-30T22:53:03-03:00

After fixing the binding query, the native CLI passed compatible, unknown, incompatible, scoped, repeated-read and disputed cases. With the local multilingual Blink at the catalog cutoff, a Portuguese paraphrase selected the English reviewed package revision. The same README also ran without a model. A real v12 store upgraded to v13, preserved its existing application receipt, selected the backfilled review and refused the old binary.

### 2026-11-30T22:56:37-03:00

The final reader withholds malformed imported recipes and approval grants per record, preserves eligible siblings and escapes unknown kinds. Native v12 upgrade and older-client refusal, live README fallback and multilingual Blink paraphrase passed on macOS arm64. make test test-experience test-integration, go vet, protocol race x5 and native advice store race x3 passed. Checked the scoped refill, off-page conflict and budget fixtures and the CLI packet.

<!-- kadai:log:end -->
