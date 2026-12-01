---
kadai: task
id: "BB-0075"
title: "Accept structured lesson candidates against their source snapshot"
status: "todo"
parent: BB-0061
depends_on: [BB-0074]
---
The current extractive proposal cannot represent transferable conditions and verification expectations completely. Extend external proposal input with the agreed typed conditions, knowledge kind and evidence snapshot. Deliver the operation through the canonical CLI and daemon so the next slice can exercise it.

Package INT-012 · F01, F02, F07, F09 · core track.

## Implementation boundary

ExternalProposal accepts prose applies_when, rationale and producer. Consolidate canonicalizes evidence IDs and writes an active lesson_proposal with project-private derived_from edges.

[internal/store/consolidation.go](../../internal/store/consolidation.go) · [internal/protocol/consolidation.go](../../internal/protocol/consolidation.go) · [internal/store/store.go](../../internal/store/store.go) · [internal/daemon/server.go](../../internal/daemon/server.go)

Use a separately negotiated submission contract. Require original evidence, limitations and a short observable rationale. A generated summary, confidence label or repeated draft cannot supply independent support. No hidden model reasoning is requested.

Use one transaction for the domain change and receipt. Check replay, altered-body key reuse and scoped reads after restart. Cover relevant old/unknown data, deletion/tombstones and derived-index effects. [Write, migration and deletion contract](../../docs/intelligence/implementation/MIGRATION-AND-COMPATIBILITY.md#4-idempotency-and-retry-details)

Outside this slice — automatic truth certification from JSON validity, free-form generated graph queries.

## Prerequisites

- BB-0074 · Prepare a scoped snapshot for external lesson synthesis.

## Acceptance criteria

- A fabricated or stale source ID is rejected before any partial write.
- The same request/key replays; a changed payload with the same key conflicts, and a genuinely changed proposal uses a fresh key.
- A stored candidate remains distinguishable from qualified advice.
- Identify native extractive consolidation as the baseline path in receipts or output and preserve it alongside external synthesis.

## Verification

Extend consolidation/daemon tests with nonexistent, hidden, changed and omitted bundle IDs, an invalid condition, a stale expected head and duplicate delivery. Verify failure writes no node, links or receipt. Old extractive/external payloads still replay.

Existing checks to extend · [consolidate_test.go](../../internal/store/consolidate_test.go) · [consolidation_test.go](../../internal/protocol/consolidation_test.go).

[Design scenarios E12, E16, E19, E22](../../docs/intelligence/evals/SCENARIOS.json). [Candidate submission](../../docs/intelligence/implementation/LEARNING-LOOP.md#5-validate-a-submitted-proposal) · [Domain checks](../../docs/intelligence/contracts/README.md#semantic-checks-beyond-json-schema) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

[Connected producer contract](../../docs/intelligence/prompts/LEARNING-PRODUCER.md).
