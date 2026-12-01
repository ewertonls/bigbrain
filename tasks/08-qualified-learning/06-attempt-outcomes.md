---
kadai: task
id: "BB-0073"
title: "Record attempts, execution results and corrections through the CLI"
status: "done"
parent: BB-0061
depends_on: [BB-0071]
---
A final successful patch can erase the failed approaches needed for useful learning. Persist attempts and append-only assessments with execution IDs and evidence groups. Deliver the operation through the canonical CLI and daemon so the next slice can exercise it.

Package INT-006, INT-008 · F01, F02, F09 · core track.

## Implementation boundary

The learning acceptance harness records an observation, an applies edge and attributed feedback. It has no execution identity or effective assessment for a genuine rerun.

[cmd/bigbrain/main.go](../../cmd/bigbrain/main.go) · [cmd/bigbrain/handoff_save.go](../../cmd/bigbrain/handoff_save.go) · [internal/store/store.go](../../internal/store/store.go) · [internal/store/history.go](../../internal/store/history.go) · [tests/acceptance/learning.go](../../tests/acceptance/learning.go)

Allow assessments of the experience and of individual attempts. Keep an unsuccessful attempt visible within a successful experience. Use a new execution ID for each rerun. Require a check receipt for independently verified results. Distinguish attestation and assertion. Store observations and concise sourced rationale. Deliver the attempt/result commands, JSON errors and retry examples from INT-008.

Use one transaction for the domain change and receipt. Check replay, altered-body key reuse and scoped reads after restart. Cover relevant old/unknown data, deletion/tombstones and derived-index effects. [Write, migration and deletion contract](../../docs/intelligence/implementation/MIGRATION-AND-COMPATIBILITY.md#4-idempotency-and-retry-details)

Outside this slice — inferring causality from sequential events, conflating blocked with failed.

## Prerequisites

- BB-0071 · Capture a task experience through CLI, daemon and store.

## Acceptance criteria

- A fail-then-pass sequence preserves both outcomes and distinct executions.
- Agent assertions remain visible but do not count as independently verified success.
- A corrected assessment does not count twice, and its original event remains inspectable.
- A second CLI process can replay the saved request after an interrupted reply. JSON mode writes only the contract response to stdout; runnable examples use the implemented flags.

## Verification

Capture a failing check, a successful rerun and a correction to the first execution. Reopen, replay a saved request from another CLI process, and inspect both executions with one effective assessment each. Reject correction of a different target or a superseded assessment. Count the episode once.

Existing checks to extend · [lifecycle_test.go](../../internal/store/lifecycle_test.go) · [learning.go](../../tests/acceptance/learning.go).

[Design scenarios E02, E03, E05, E22](../../docs/intelligence/evals/SCENARIOS.json). [Assessments and execution identity](../../docs/intelligence/implementation/LEARNING-LOOP.md#2-record-evidence-and-result-quality) · [Domain checks](../../docs/intelligence/contracts/README.md#semantic-checks-beyond-json-schema) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

[CLI and review workflow](../../docs/intelligence/implementation/INTEGRATION-AND-UX.md).

<!-- kadai:log:start -->

## Log

### 2026-11-30T22:16:42-03:00

Implementation contract: a correction compares the current head of the same (scope,target kind,target ID,execution ID). History keeps every event, annotates effective and independently_verified on read, and resolves those values against the complete graph and current evidence even when a response is truncated. Existing experience attempt/outcome file commands reuse database pin, scope and saved request, and keep utility unknown for experience/attempt targets. Planned native post-commit interruption on the successful rerun.

### 2026-11-30T22:18:47-03:00

Store and protocol checks passed on macOS arm64, including five protocol race repetitions, scoped receipt matching, stale corrections, history truncation and deletion after reopen. The native acceptance runner now captures the actual read error and successful bytes from two separately relocated fixture packages. Final integrated checks pending.

### 2026-11-30T22:19:19-03:00

Verified on macOS arm64 with LadybugDB 0.17.0: make test and make test-experience passed. After SIGKILL of the original daemon following commit, a second CLI replayed the saved success; altered attempt and outcome requests returned IDEMPOTENCY_CONFLICT. Reopen preserved both original executions, the partial correction and the separate agent assertion, with one effective independently verified success. Both README shell examples ran against a new store. Focused native writer tests passed three times under -race; protocol tests passed five times.

<!-- kadai:log:end -->
