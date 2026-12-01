---
kadai: task
id: "BB-0084"
title: "Apply scoped explicit preferences and preserve corrections"
status: "todo"
parent: BB-0063
depends_on: [BB-0076, BB-0080, BB-0066]
---
Useful personalization needs precedence and correction rules, not broad personality inference. Represent explicit declarations with topic, value, origin, scope, conditions and revision. Deliver the operation through the canonical CLI and daemon so the next slice can exercise it.

Package INT-024 · F06, F09 · extended track.

## Implementation boundary

The preference memory type supplies a label with generic text/source fields. Project binding resolves a scope, but neither establishes declaration origin, precedence or a specialized preference contract.

[internal/protocol/protocol.go](../../internal/protocol/protocol.go) · [internal/store/history.go](../../internal/store/history.go) · [cmd/bigbrain/project.go](../../cmd/bigbrain/project.go) · [cmd/bigbrain/context.go](../../cmd/bigbrain/context.go)

Define topic, value, user binding, scope, origin, conditions, exceptions and expected revision. Apply current instructions and repository constraints first, then a compatible project default, then a global one. Leave legacy prose unqualified until reviewed.

Use one transaction for the domain change and receipt. Check replay, altered-body key reuse and scoped reads after restart. Cover relevant old/unknown data, deletion/tombstones and derived-index effects. [Write, migration and deletion contract](../../docs/intelligence/implementation/MIGRATION-AND-COMPATIBILITY.md#4-idempotency-and-retry-details)

Outside this slice — sensitive profiling, a personality taxonomy.

## Prerequisites

- BB-0076 · Qualify a candidate and establish its first immutable revision.
- BB-0080 · Render bounded advice and actionable reasons to abstain.
- BB-0066 · Revise qualified knowledge and restore prior content safely.

## Acceptance criteria

- A remembered Go preference does not override a current Rust project task.
- Project-specific defaults take the documented precedence over global defaults.
- Corrections retain history without repeated prompts for already authorized edits.
- In the same-topic guidance fixture, only the qualified, current, compatible revision with all required facts can be recommended. Exercise an unreviewed candidate, a dispute, a superseded revision, incompatible context and a missing prerequisite. Preserve conditional or withheld status through this surface.

## Verification

Test an explicit Rust task against a remembered Go preference, a project default against a global one and a later explicit correction. Verify earlier revisions remain visible, same-key correction is idempotent and another project learns no private preference.

Existing checks to extend · [protocol_test.go](../../internal/protocol/protocol_test.go) · [agents.go](../../tests/acceptance/agents.go).

[Design scenarios E13, E14](../../docs/intelligence/evals/SCENARIOS.json). [Scoped preferences](../../docs/intelligence/product/FEATURES.md#f06-user-modeling) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

[CLI and review workflow](../../docs/intelligence/implementation/INTEGRATION-AND-UX.md#10-settings-and-effective-policy).
