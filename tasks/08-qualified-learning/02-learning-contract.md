---
kadai: task
id: "BB-0067"
title: "Prove the storage and wire contracts for the first learning loop"
status: "in_progress"
parent: BB-0061
depends_on: [BB-0065, BB-0012, BB-0014]
---
Consumers need stable distinctions between evidence, outcome, candidate and recommendation. Reconcile proposed JSON records with current Go domain types and ID formats.

Package INT-002 · F01, F03, F05, F09 · core track.

## Implementation boundary

openSchema runs migrations and checkSchema in one transaction. Store.write hashes marshalled requests and returns one result ID. The daemon rejects unknown input fields while the client tolerates added result fields.

[internal/store/schema.go](../../internal/store/schema.go) · [internal/store/store.go](../../internal/store/store.go) · [internal/protocol/protocol.go](../../internal/protocol/protocol.go) · [internal/daemon/client.go](../../internal/daemon/client.go) · [internal/daemon/server.go](../../internal/daemon/server.go)

Start with typed keys, scope, revision/head and queryable eligibility fields. Compare a bounded canonical JSON payload with typed side tables only where the spike exposes a trade-off. Pin the wire shapes, replay output, error codes, canonicalization and byte bounds before consumers. Specify checkable field origins, canonical identity and read/write capability shapes. The example revision has approved_source and review, while local eligibility also needs material supporting dependencies. Prove both the private dependency and independent public projection on the real binding. Keep experimental DDL outside the production migration registry.

Outside this slice — generic ontology engine, a new database or LLM service.

## Prerequisites

- BB-0065 · Reconcile the source baseline and record the native task map.
- BB-0012 · Persist memories, relationships, and write receipts.
- BB-0014 · Expose record, link, and query operations through the v1 contract.

## Acceptance criteria

- Schema/protocol ADR maps every proposed object to existing or new storage.
- Unknown, agent assertion and calibrated certainty are not conflated.
- The API design explicitly preserves old receipt canonicalization and publication independence.
- A reproducible spike with the installed Go binding shows atomic replay, stale expected-revision rejection and deletion/reopen behavior before the production schema changes.
- The design decision specifies legal application transitions, rerun versus same-execution correction, local versus public qualification and the three-valued condition contract used by downstream consumers.

## Verification

Using a disposable synthetic v8 database and real LadybugDB 0.17, replay a saved v8 key, commit an object and receipt, reopen it, race two updates at the same revision and replay a deleted creation. Exercise positive and negative JSON examples, including a shape-valid reference in the wrong scope. Record the exact results and the object/operation map in a short design decision.

Existing checks to extend · [migration_test.go](../../internal/store/migration_test.go) · [store_test.go](../../internal/store/store_test.go) · [protocol_test.go](../../internal/protocol/protocol_test.go).

[Design scenarios E02, E03, E12, E20](../../docs/intelligence/evals/SCENARIOS.json). [Domain checks](../../docs/intelligence/contracts/README.md#semantic-checks-beyond-json-schema) · [Capability handshake and migration](../../docs/intelligence/implementation/MIGRATION-AND-COMPATIBILITY.md#2-capability-handshake-before-new-operations) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

[Data boundaries and invariants](../../docs/intelligence/architecture/TARGET-ARCHITECTURE.md#4-minimal-data-boundaries) · [Decision rationale](../../docs/intelligence/architecture/DECISIONS.md#storage-representation) · [Record schema](../../docs/intelligence/contracts/schemas/learning-contract.schema.json) · [Negative fixtures](../../docs/intelligence/contracts/examples/invalid-examples.json).
