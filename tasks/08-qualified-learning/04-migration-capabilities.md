---
kadai: task
id: "BB-0069"
title: "Negotiate learning capabilities and migrate v8 databases"
status: "done"
parent: BB-0061
depends_on: [BB-0067]
---
Protocol v1 alone cannot identify new operations and strict decoders reject new fields. Advertise explicit optional capabilities via a backwards-compatible status response.

Package INT-004 · F01, F05 · core track.

## Implementation boundary

The client checks database and daemon identity on connect. requestOperation strictly decodes requests. The eight migration steps are append-only and the store verifies catalog shape before advancing the marker.

[internal/daemon/client.go](../../internal/daemon/client.go) · [internal/daemon/server.go](../../internal/daemon/server.go) · [internal/protocol/protocol.go](../../internal/protocol/protocol.go) · [internal/store/schema.go](../../internal/store/schema.go) · [internal/store/migration_test.go](../../internal/store/migration_test.go)

Advertise implemented operations additively on read-only status. Use new operation names for new payload hashes. Allocate the next migration when implementing, retain absent verification/applicability as unknown, and keep legacy lessons searchable and unqualified.

Outside this slice — reinterpreting prior use as success, silent field removal to fake compatibility.

## Prerequisites

- BB-0067 · Prove the storage and wire contracts for the first learning loop.

## Acceptance criteria

- A new client handles an old daemon with a clear unsupported-capability result.
- Old request bodies and receipts replay without fingerprint drift.
- Migration of a v8 fixture is atomic and repeatable; unsupported downgrades fail before writing.

## Verification

Exercise old client/new daemon, new client/old daemon, missing capability, stopped daemon, wrong identity and malformed request. Migrate a seeded v8 database twice across reopen, force a migration failure and inspect rollback. Replay old successful and tombstoned keys.

Existing checks to extend · [migration_test.go](../../internal/store/migration_test.go) · [server_test.go](../../internal/daemon/server_test.go) · [store_test.go](../../internal/store/store_test.go).

[Design scenarios E20, E22](../../docs/intelligence/evals/SCENARIOS.json). [Capability handshake and migration](../../docs/intelligence/implementation/MIGRATION-AND-COMPATIBILITY.md#2-capability-handshake-before-new-operations) · [Domain checks](../../docs/intelligence/contracts/README.md#semantic-checks-beyond-json-schema) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

<!-- kadai:log:start -->

## Log

### 2026-11-30T22:05:52-03:00

Native old/new binaries exercised on a synthetic v8 database. Observed old successful and tombstoned writes replay through both clients, stopped discovery leaves no directory, upgraded status advertises empty lists, and the old executable refuses v9 with DATABASE_INCOMPATIBLE. LadybugDB opens the file before checking the BigBrain marker, so a refused old-binary startup changed its physical file hash. Checking logical catalog/receipt invariants and documenting restoration from the offline backup. Independent review found escaped orphan surrogates and canonical expansion beyond 64 KiB; fixed both in the versioned decoder and covered with tests.

### 2026-11-30T22:06:46-03:00

Recovery checkpoint: the first full make test hit a native close failure in TestMemoryLifecycleSurvivesRestartAndImport while the historical v4-import fixture was being updated. Its v4 reconstruction retained v9 objects. Focused rerun passed after removing v9 objects from the v4 simulation. Verifying v9 PARQUET roundtrip with real rows and rerunning the complete suite before closing.

### 2026-11-30T22:08:24-03:00

Final gates on macOS arm64, Go 1.27.4 and LadybugDB 0.17.0: make test, make test-learning test-integration and the native Foundation harness (22 acceptance checks including process crashes, MCP and handoff) passed. The Unix-socket negotiation matrix passed five race runs. The original v4 export is now built from migrations 1–4 and upgraded after IMPORT; a separate v9 PARQUET roundtrip preserves typed lists and material support. The old executable (build source 8380ea4) rejected v9 before domain writes. Search, history, receipt replay and tombstones were unchanged across its refusal; the physical file hash changed, so rollback uses the offline backup. V8 DDL collision rollback and future-marker refusal preserved the logical catalog and contents. New operations remain unadvertised until installed.

<!-- kadai:log:end -->
