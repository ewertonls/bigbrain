---
kadai: task
id: "BB-0069"
title: "Negotiate learning capabilities and migrate v8 databases"
status: "todo"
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
