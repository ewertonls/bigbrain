---
kadai: task
id: "BB-0077"
title: "Record exact-revision applications and their assessed usefulness"
status: "todo"
parent: BB-0061
depends_on: [BB-0073, BB-0076, BB-0029]
---
Existing feedback cannot distinguish seeing a lesson from using it effectively. Add a stable application identity and append-only seen/applied/skipped transition receipts. Deliver the operation through the canonical CLI and daemon so the next slice can exercise it.

Package INT-007, INT-008 · F01, F05, F02 · core track.

## Implementation boundary

Feedback increments edge weight and activation count. A project can privately adjust a global edge. A handoff manifest already binds retry state to a database and reviewed revision.

[internal/store/feedback.go](../../internal/store/feedback.go) · [internal/protocol/feedback.go](../../internal/protocol/feedback.go) · [internal/store/store.go](../../internal/store/store.go) · [cmd/bigbrain/handoff_save.go](../../cmd/bigbrain/handoff_save.go) · [cmd/bigbrain/main.go](../../cmd/bigbrain/main.go)

Allow direct initial applied. Use one stable application ID plus a predecessor-guarded event per transition. Group by episode and exact revision. Require assessor, rationale and evidence for non-unknown utility. Finish INT-008 with an end-to-end CLI example covering capture, application and result.

Use one transaction for the domain change and receipt. Check replay, altered-body key reuse and scoped reads after restart. Cover relevant old/unknown data, deletion/tombstones and derived-index effects. [Write, migration and deletion contract](../../docs/intelligence/implementation/MIGRATION-AND-COMPATIBILITY.md#4-idempotency-and-retry-details)

Outside this slice — retrofitting outcomes onto old feedback, a universal event-sourcing framework.

## Prerequisites

- BB-0073 · Record attempts, execution results and corrections through the CLI.
- BB-0076 · Qualify a candidate and establish its first immutable revision.
- BB-0029 · Apply explicit feedback and a forgetting policy.

## Acceptance criteria

- Repeated exposure and duplicate events do not increase successful application counts.
- A successful task can have unknown or harmful application utility.
- Illegal/regressive transitions and stale concurrent transitions fail clearly.
- A second CLI process can replay the saved request after an interrupted reply. JSON mode writes only the contract response to stdout; runnable examples use the implemented flags.

## Verification

Drive the new application and outcome commands through two clients. Expose then apply one reviewed revision, replay both events and count one use. Race two transitions from the same event. Reject a missing/private revision, a changed attempt and utility attributed to mere exposure. Restore the original receipt after restart.

Existing checks to extend · [feedback_test.go](../../internal/store/feedback_test.go) · [plugin.go](../../tests/acceptance/plugin.go).

[Design scenarios E02, E03, E11, E22](../../docs/intelligence/evals/SCENARIOS.json). [Application transitions](../../docs/intelligence/implementation/LEARNING-LOOP.md#7-apply-guidance-to-another-task) · [Domain checks](../../docs/intelligence/contracts/README.md#semantic-checks-beyond-json-schema) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

[Data boundaries and invariants](../../docs/intelligence/architecture/TARGET-ARCHITECTURE.md#9-outcomes-and-support) · [CLI and review workflow](../../docs/intelligence/implementation/INTEGRATION-AND-UX.md).
