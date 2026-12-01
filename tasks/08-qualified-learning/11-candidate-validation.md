---
kadai: task
id: "BB-0075"
title: "Accept structured lesson candidates against their source snapshot"
status: "done"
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

<!-- kadai:log:start -->

## Log

### 2026-11-30T22:26:07-03:00

Structured submissions use new v10 metadata on local lesson_proposal memories, scoped derived_from / contrary_evidence edges and original source counts. Existing extractive/external consolidation remains independently replayable. A fresh bundle includes earlier candidates; later qualification must exclude the candidate under review from the reconstruction of its own pre-submission snapshot. The legacy publish operation must accept only its existing proposal paths.

### 2026-11-30T22:28:06-03:00

Native v9 binary built from de9b59c created extractive and external proposals. After v10 migration, both returned the original IDs on replay and byte-equivalent history. v9 refused to open the stopped v10 database, and reopening v10 preserved the receipt. New candidate successfully replayed after SIGKILL following commit and remained inspectable only in its project. README workflow passed. Completing source admission and rollback tests.

### 2026-11-30T22:29:21-03:00

Independent review reproduced an admission defect via the CLI: a v9 experience anchor contains only intent but was accepted as the sole observation for a second episode. Reject episode anchors on new capture and candidate admission. Tag existing v9 references distinctly when preparing so authentic legacy observations with unknown origin and other valid evidence remain usable.

### 2026-11-30T22:30:23-03:00

Final review regression passed through capture and submission: a historical episode anchor is reported as experience_reference; a new attempt to cite intent as an observation fails. Source checks cover absent/foreign/omitted/inactive/summary-only inputs, truncated material, stale head, changed-body conflicts and rollback with zero partial nodes/edges/receipts. Verified make test, test-experience, test-learning and test-integration, protocol race x5, native store race x3, and go vet on macOS arm64. The documented runnable producer example and actual v9-v10 compatibility run passed.

<!-- kadai:log:end -->
