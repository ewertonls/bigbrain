---
kadai: task
id: "BB-0077"
title: "Record exact-revision applications and their assessed usefulness"
status: "done"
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

<!-- kadai:log:start -->

## Log

### 2026-11-30T22:39:40-03:00

The adapter saves one scoped application_id before delivery and a distinct write key per transition. The writer binds that ID to the episode, attempt and exact revision. Episode history will expose all events and mark the current one per identity; outcome verification and utility attribution are checked independently. Native acceptance will race two CLI processes and interrupt an acknowledged-lost write after commit.

### 2026-11-30T22:42:17-03:00

First native two-client race, after-commit interruption, restart and repository suite passed. Independent review found three gaps: an immutable attempt could not bind later observations, removing one of several utility citations could leave effective attribution, and superseded assessments consumed the synthesis budget. Implement explicit correlation of late observations by scoped server-issued attempt ID, retain original proof count without erased IDs, and filter material outcomes before their byte cap; then rerun the actual apply-before-check workflow.

### 2026-11-30T22:45:19-03:00

Post-application native check and scoped point reads passed. Tested bounded history with >1 MiB of corrections/exposures, two projects reusing one application ID and partial source removal. Genuine v11 binary built from 89ff001 rejected the v12 database before episode deletion; v12 restored the old qualification receipt and application history. The README now compiles its own cc fixture after macOS killed a relocated copy of the system executable. Native example confirmed verified success and unknown utility.

### 2026-11-30T22:46:13-03:00

Closure on macOS arm64 / LadybugDB 0.17.0: make test, test-experience, test-learning and test-integration passed. go vet, protocol race x5, scoped native race x3, and exact v11-to-v12 compatibility passed. The final erase regression removes only the scoped late attempt correlation while preserving original evidence and receipts across reopen. Independent findings and runnable CLI example rechecked.

<!-- kadai:log:end -->
