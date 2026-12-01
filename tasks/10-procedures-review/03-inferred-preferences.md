---
kadai: task
id: "BB-0089"
title: "Draft inferred preference candidates for review"
status: "blocked"
parent: BB-0063
depends_on: [BB-0084, BB-0074]
---
Repeated corrections can reveal a useful preference but one rejection is not a universal rule. Generate bounded preference candidates from attributable corrections.

Package INT-025 · F06, F09 · optional track.

## Implementation boundary

External drafts and review/dismiss interactions exist already. They do not establish evidence that one stylistic correction is a general preference.

[internal/store/consolidation.go](../../internal/store/consolidation.go) · [cmd/bigbrain/web/review.js](../../cmd/bigbrain/web/review.js) · [cmd/bigbrain/handoff_save.go](../../cmd/bigbrain/handoff_save.go)

Deferred until explicit preferences and evidence bundles work and an opt-in pilot demonstrates repeated corrections worth addressing. Use minimal attributable evidence. Exclude sensitive traits, profiling and default global promotion.

Use one transaction for the domain change and receipt. Check replay, altered-body key reuse and scoped reads after restart. Cover relevant old/unknown data, deletion/tombstones and derived-index effects. [Write, migration and deletion contract](../../docs/intelligence/implementation/MIGRATION-AND-COMPATIBILITY.md#4-idempotency-and-retry-details)

Outside this slice — inferring health, identity or unrelated personal characteristics.

Research basis · Treat an inferred default as a scoped interpretation of supplied evidence, subject to correction. [Hindsight on scoped defaults](../../docs/intelligence/research/HINDSIGHT.md#4-model-preferences-as-scoped-defaults)

## Prerequisites

- BB-0084 · Apply scoped explicit preferences and preserve corrections.
- BB-0074 · Prepare a scoped snapshot for external lesson synthesis.

## Acceptance criteria

- Inferred and explicitly declared preferences remain distinguishable.
- One isolated stylistic rejection does not silently become a global rule.
- A later explicit user correction takes precedence.
- In the same-topic guidance fixture, only the qualified, current, compatible revision with all required facts can be recommended. Exercise an unreviewed candidate, a dispute, a superseded revision, incompatible context and a missing prerequisite. Preserve conditional or withheld status through this surface.
- Record plausible alternative explanations with each inferred candidate. Exercise accept, narrow and dismiss as explicit review outcomes.

## Verification

Feed repeated attributable corrections, a duplicate and an isolated rejection from a different context. Only a reviewable scoped candidate appears. Exercise narrow/dismiss/correct under standing policy. An explicit declaration overrides an incompatible inference.

Existing checks to extend · [consolidate_test.go](../../internal/store/consolidate_test.go) · [explorer.test.ts](../../plugins/bigbrain/tests/explorer.test.ts).

[Design scenarios E13, E14, E19](../../docs/intelligence/evals/SCENARIOS.json). [Scoped preferences](../../docs/intelligence/product/FEATURES.md#f06-user-modeling) · [Scoped review](../../docs/intelligence/implementation/LEARNING-LOOP.md#6-qualify-a-lesson) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).
