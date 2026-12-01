---
kadai: task
id: "BB-0071"
title: "Capture a task experience through CLI, daemon and store"
status: "done"
parent: BB-0061
depends_on: [BB-0069, BB-0043]
---
Generic memory alone does not identify the task episode in which an observation mattered. Add experience records referring to existing memory evidence, source origin and bounded context. Deliver the operation through the canonical CLI and daemon so the next slice can exercise it.

Package INT-005, INT-008 · F01, F02 · core track.

## Implementation boundary

parseDataRequest resolves CLI scope. freeze/saveHandoff persists the reviewed payload and keys before RPC. Generic Record provides text, type and source but no distinct task and session identities.

[cmd/bigbrain/main.go](../../cmd/bigbrain/main.go) · [cmd/bigbrain/handoff_save.go](../../cmd/bigbrain/handoff_save.go) · [internal/store/store.go](../../internal/store/store.go) · [internal/store/history.go](../../internal/store/history.go) · [internal/protocol/protocol.go](../../internal/protocol/protocol.go)

Use an explicit checkpoint with stable task identity across sessions and an optional host-session correlation. Record supplied environment facts and their provenance. Scope this INT-008 command slice to starting/reading the experience.

Use one transaction for the domain change and receipt. Check replay, altered-body key reuse and scoped reads after restart. Cover relevant old/unknown data, deletion/tombstones and derived-index effects. [Write, migration and deletion contract](../../docs/intelligence/implementation/MIGRATION-AND-COMPATIBILITY.md#4-idempotency-and-retry-details)

Outside this slice — capturing full transcripts by default, hidden reasoning traces.

## Prerequisites

- BB-0069 · Negotiate learning capabilities and migrate v8 databases.
- BB-0043 · Save reviewed handoffs with resumable writes.

## Acceptance criteria

- Experience reads reconstruct task goal, context origins and source references after restart.
- Writes and source references cannot cross unauthorized scope.
- A compacted or terminated session does not create a completed-task result.
- A second CLI process can replay the saved request after an interrupted reply. JSON mode writes only the contract response to stdout; runnable examples use the implemented flags.

## Verification

Use the CLI in two processes. Save the exact request/key before send, lose its acknowledgement and replay it against the pinned database/project. Reopen, inspect the one task, context origins and scoped evidence. Refuse a private source from B. Check JSON stdout and a concise runnable example.

Existing checks to extend · [store_test.go](../../internal/store/store_test.go) · [main_test.go](../../cmd/bigbrain/main_test.go) · [plugin.go](../../tests/acceptance/plugin.go).

[Design scenarios E01, E02, E10, E22](../../docs/intelligence/evals/SCENARIOS.json). [Experience capture](../../docs/intelligence/implementation/LEARNING-LOOP.md#1-capture-an-experience) · [Domain checks](../../docs/intelligence/contracts/README.md#semantic-checks-beyond-json-schema) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

[Illustrative record schema](../../docs/intelligence/contracts/schemas/learning-contract.schema.json) · [CLI and review workflow](../../docs/intelligence/implementation/INTEGRATION-AND-UX.md).

<!-- kadai:log:start -->

## Log

### 2026-11-30T22:13:01-03:00

Wire and CLI chosen: evidence record and experience start take a saved strict JSON request checked against CLI scope. An optional --database-id guard pins writes to the verified physical database; experience read takes --id. The acceptance harness will delay the first reply after commit, kill the selected synthetic daemon, and replay from a fresh process using the persisted file, scope and database identity.

### 2026-11-30T22:13:56-03:00

Native make test-experience passed: persisted request and physical database pin, SIGKILL at the post-commit barrier, DAEMON_UNAVAILABLE for the first CLI, replayed ID across restart, distinct task/session and no outcome, foreign evidence rejected. An incorrect database path produced DATABASE_MISMATCH without creating a directory. Ran the README shell example verbatim with the built CLI and jq. Reviewing source deletion and bounded envelopes before closure.

### 2026-11-30T22:14:25-03:00

Integration review found the first reference-detachment query used a parameter inside a Ladybug list_filter lambda. The native engine rejected delete for both existing and new memories. Correcting the scoped detach in the same transaction and rerunning all deletion regressions. The database-ID pin identifies the directory, so the README also documents preserving the underlying file and receipts during retry.

### 2026-11-30T22:15:01-03:00

Final gate: scoped UNWIND/collect detachment passed both partial and last-reference removal, legacy lifecycle/feedback/publication tests and full make test. Final make test-experience passed including post-commit lost reply, physical-target pin, immutable request replay and reopened empty assessments. A real new CLI talking to the pre-v9 daemon returned UNSUPPORTED_CAPABILITY without a write. Race-tested protocol and inspected store, daemon and CLI independently. The README example ran verbatim on Darwin arm64 with Go 1.27.4, LadybugDB 0.17.0 and jq.

<!-- kadai:log:end -->
