---
kadai: task
id: "BB-0072"
title: "Publish exactly the reviewed public fields of one revision"
status: "todo"
parent: BB-0062
depends_on: [BB-0066, BB-0070]
---
Current global publication loses applies_when and cannot qualify a transfer on structured conditions. Construct a global payload from an explicit allowlist of reviewed transferable fields. Deliver the operation through the canonical CLI and daemon so the next slice can exercise it.

Package INT-020 · F04 · extended track.

## Implementation boundary

Publish writes approved text/source to an independent global memory. The published_from edge is project-owned and proposal applicability remains private prose.

[internal/store/publication.go](../../internal/store/publication.go) · [internal/protocol/publication.go](../../internal/protocol/publication.go) · [internal/store/publication_test.go](../../internal/store/publication_test.go) · [internal/store/lifecycle.go](../../internal/store/lifecycle.go)

Use an explicit allowlist for approved text, public support, typed conditions/exclusions and verification. Keep private provenance and private statistics out of every public projection. Require an independent approved public revision or withdrawal to change global advice.

Use one transaction for the domain change and receipt. Check replay, altered-body key reuse and scoped reads after restart. Cover relevant old/unknown data, deletion/tombstones and derived-index effects. [Write, migration and deletion contract](../../docs/intelligence/implementation/MIGRATION-AND-COMPATIBILITY.md#4-idempotency-and-retry-details)

Outside this slice — copying an entire private record then partial redaction, team sharing.

## Prerequisites

- BB-0066 · Revise qualified knowledge and restore prior content safely.
- BB-0070 · Evaluate bounded task conditions with three-valued logic.

## Acceptance criteria

- A target can evaluate the approved applicability and verification recipe.
- Private paths, IDs, names, evidence counts and hidden links do not leak.
- Old publish replay and independent-source-deletion semantics are preserved.
- In the same-topic guidance fixture, only the qualified, current, compatible revision with all required facts can be recommended. Exercise an unreviewed candidate, a dispute, a superseded revision, incompatible context and a missing prerequisite. Preserve conditional or withheld status through this surface.

## Verification

Publish a fixture with secret source IDs, paths and private contrary evidence. Compare actual global fields to the approved preview, reject stale approval, replay after lost ACK and reject changed payload/key reuse. Delete private evidence and compare the public result. An old published lesson stays available via query.

Existing checks to extend · [publication_test.go](../../internal/protocol/publication_test.go) · [publication_test.go](../../internal/store/publication_test.go).

[Design scenarios E09, E10, E20, E21](../../docs/intelligence/evals/SCENARIOS.json). [Public projection](../../docs/intelligence/implementation/LEARNING-LOOP.md#11-cross-project-release) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).
