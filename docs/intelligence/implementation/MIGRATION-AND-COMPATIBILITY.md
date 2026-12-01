# Migration and compatibility plan

**Status:** implementation proposal. Source baseline: BigBrain [`4baf1c02472d497e6cd87ef82991387d99bb06f3`](https://github.com/ewertonls/bigbrain/commit/4baf1c02472d497e6cd87ef82991387d99bb06f3), 2026-11-30. See [reviewed checkout](../README.md#reviewed-checkout) for inspected behavior and source links. No migration was executed while preparing this package.

## 1. Compatibility decisions

Retain the existing Go executable, local daemon, LadybugDB 0.17.0 binding/runtime, Unix-socket protocol, CLI, offline retrieval and derived vector cache. Adding experiential learning does not require changing the native engine version or installing another service. Keep schema changes separate from any future LadybugDB upgrade so failures have an attributable cause.

The conceptual command groups in this package are **proposed interfaces**: `experience start/attempt/outcome`, `advise --task`, `learning prepare/submit/review`, `application record/outcome`, `knowledge history/reconcile`, and `strategy export`. BB-0067 settles wire shapes. BB-0071, BB-0073 and BB-0077 integrate the first CLI operations with their domain writes, flags and help. Examples are not evidence that these commands currently exist. Preserve the current command set throughout staged rollout.

Use new domain operations for new semantics. Keep existing `record`, `query`, `context`, `consolidate`, `publish`, `feedback`, `forget`, `reconcile`, `history` and `delete` behavior compatible unless a separately documented versioned change is approved.

### Existing meanings that must survive

| Existing contract | Required treatment |
| --- | --- |
| `feedback` increments activation and priority | Continue to mean recorded use. Never backfill success counts from it. |
| `reconcile` records a review without changing claim lifecycle | Preserve this operation. New task advice may interpret visible reviews using an explicit policy. |
| `publish` creates a global text/source record with a private derivation link | Keep its narrow payload. Rich structured publication is a distinct validated contract or explicitly versioned extension. |
| `query` returns active scoped memories, including proposals | Preserve investigative retrieval. Advice eligibility belongs to the new task-aware path. |
| `context --preview` avoids recall-state writes | Keep preview separate from receipt emission and application recording. |
| Project feedback on global material is project-local | New outcome statistics, applicability hints and ranking adjustments obey the same isolation. |
| Creation receipts replay original IDs | Preserve canonical request hashes and resource-deleted behavior. |
| Deleting private evidence does not delete its published global lesson | Preserve existing semantics. New review-needed effects cannot leak private state into another project's results. |

## 2. Capability handshake before new operations

Current request decoders call `DisallowUnknownFields` in both the daemon and MCP adapter. New fields in old operation payloads therefore fail against an old server. In contrast, `Client.request` decodes successful result bodies using `json.Unmarshal`, which tolerates additional response fields. This supports an additive capability report in `/status`. [Daemon](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/internal/daemon/server.go) · [Client](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/internal/daemon/client.go) · [MCP](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/internal/mcp/server.go)

BB-0067 retained the v1 envelope and selected `capabilities.read` and `capabilities.write` lists on status. Each name identifies one implemented, versioned operation. BB-0069 owns production negotiation and migration. [Operation names, limits and error shapes](../contracts/learning-wire-v1.md)

Rules:

1. Verify database and daemon instance identity exactly as today.
2. Missing capabilities means a legacy daemon; do not assume every v1 daemon supports intelligence operations.
3. A new client talking to a legacy daemon continues to provide old operations and reports upgrade/restart instructions for unavailable new ones.
4. Do not probe a write and then retry with stripped fields. That could discard applicability, verification or scope restrictions.
5. An `INVALID_REQUEST` response by itself is not proof of a missing feature. Do not convert malformed input or validation failure into a legacy fallback.
6. New optional MCP tools are registered from the supported contract; a stale MCP process requires refresh/restart. Keep protocol validation in the daemon as the authority.
7. Any breaking change to old payload or result meaning requires a separate protocol decision. Do not smuggle it behind an optional JSON field.
8. Test old client/new daemon, new client/old daemon, mismatched instance, missing feature and malformed payload separately.

Status inspection must remain read-only and must not start a stopped daemon merely to advertise available capabilities.

## 3. Sequential delivery and migration gates

### Step 0: Establish the upgrade fixture

The [reviewed baseline](../README.md#reviewed-checkout) and [native task mapping](../README.md#task-map) record the planning pass. In the migration task, record the implementation SHA, installed binding and actual starting schema beside the fixture. Use the allocated task IDs.

Capture representative pre-upgrade fixtures containing:

- A legacy untyped memory and typed originals.
- Project and global records, project-to-global links and private global-edge adjustments.
- Extractive and external proposals, a global published lesson and a reconciliation.
- Successful write receipts and tombstones for deleted resources.
- Session drafts, a partially acknowledged reviewed save and recall receipts.
- Existing vector namespaces and a stopped-daemon installation.

Use synthetic fixtures and hashes; no production personal data is needed for compatibility tests.

### Step 1: Add protocol support without learning behavior

Ship capability reporting, request/result contracts and bounded validation first. Keep all new learning policy disabled until a caller selects it. The old operation suite must still pass. Verify help output and JSON error consistency before wiring a host integration.

This isolates protocol mismatch failures from database migration failures.

### Step 2: Append the minimal durable schema

The planning baseline used schema v8. BB-0069 implements the upgrade described in the [v9 acceptance record](#implemented-v8-upgrade-bb-0069). Append migrations; never rewrite entries 1–8. Use the object and operation map verified in BB-0067 to choose table and relationship names. A minimal first slice needs durable experience identity, attempt/result evidence, knowledge version/applicability metadata and application/outcome attribution. Do not add every future optimization table or a generic workflow engine immediately.

Each schema increment must:

- Run in the existing migration transaction and update the version marker only after all statements and catalog checks succeed.
- Use explicit nullable fields or documented defaults. Preserve unknown verification and applicability.
- Preserve original memory IDs, scopes, source provenance and creation receipts.
- Add the necessary `checkSchema` coverage.
- Test opening both a fresh database and a realistic v8 fixture.
- Test rollback on a failed migration and rejection of a newer unsupported schema.

Do not assign exact v9/v10 responsibilities in advance if parallel repository changes can consume those versions. Reserve the sequence at implementation time.

### Step 3: Make one experience write complete end to end

Implement the CLI/protocol/store route for an experience and one attempt/outcome using caller-saved keys. Validate scope, references, sizes and result provenance before committing. Use the agreed result enum (`success`, `failure`, `partial`, `unknown`, `blocked`); interruption without result evidence remains unknown, and an absent outcome must never default to success.

A single accepted mutation may write a domain object and several graph links. Commit them with one receipt root and a deterministic response. A timeout after commit replays that result; a timeout before commit leaves no half-created experience graph.

Represent proposed explanations as hypotheses. A test failure followed by a successful patch is a temporal observation; it is not automatically proof of the precise root cause.

### Step 4: Add prepare/submit/review outside the critical section

The host agent performs semantic synthesis. The daemon prepares a bounded evidence package and accepts a structured proposal; it does not need model credentials or an internal generative model.

Preparation records the allowed scope, source IDs/versions or content hashes, relevant existing knowledge versions, request schema version, producer policy and a bounded context manifest. Submission must verify that evidence remains visible, active and compatible with the referenced snapshot. An invalidated/deleted source or changed target version produces a stale-proposal result rather than silently activating a different claim.

Separate these outcomes:

- Proposal stored for review.
- Proposal rejected as malformed or out of scope.
- Proposal stale and requiring refreshed evidence.
- Proposal accepted as a new qualified knowledge version.
- Proposal merged/deduplicated with an existing version.

Do not hold `databaseMu`, a helper-state file lock or a write transaction while an agent reasons. A later optional leased-job queue can reuse these contracts; it is not a prerequisite for the first functioning loop.

### Step 5: Add task advice and separate application/outcome writes

Build the new advice path from existing scoped retrieval plus qualification/applicability gates. A read-only advice request must not reinforce candidates or count an application. A preview is not an emission; an emission is not application; application is not success.

The integration records application explicitly with an exact knowledge/strategy version and evidence of what was attempted. An outcome attaches its verifier, scope, observed result, time and limitations. Unknown or inconclusive outcomes remain useful history but do not inflate success statistics.

Use existing retrieval as a documented fallback only for investigational context. If no qualified advice exists, report abstention rather than turning the highest cosine match into a recommendation.

### Step 6: Introduce rich transfer and version management

Add structured publication only after the review payload can show exactly what becomes global. Serialize only the reviewed public allowlist, including advice, applicability, verification and the approved public reference. Private IDs, paths, quotations and rationale stay in the origin. An approved public citation is supplied separately.

Legacy global lessons can remain searchable. Mark them unqualified for strict task advice until reviewed; do not auto-promote them on migration.

Knowledge/strategy revisions need stable family identity, immutable version identity, status, source lineage and predecessor relationships. Application history must continue to point to the version actually applied. A knowledge rollback creates a new monotonically increasing revision containing selected earlier content, rechecks support and applicability, and retains its revert origin. Advance the head using the expected current revision; never reset it to an old number. This preserves historical attribution and prevents a stale write from becoming valid after an intervening change.

### Step 7: Enable host integration and phased UI

Start with an explicit CLI call and agent skill. Add optional host automation only after capabilities and lifecycle behavior have been verified in that host. Keep the current two-second hook limit; slow learning work must not happen in SessionStart, Stop or PreCompact.

Expose the new read paths in Explorer before mutation controls. Reuse the same review/write contracts in CLI, browser and optional MCP panel. Enable automation through an explicit user policy with its scope and effective source visible.

## 4. Idempotency and retry details

`Store.write` fingerprints JSON of the canonical request. Do not casually add default-valued fields to existing request structs, since marshaling changes can make a previous key appear conflicting after an upgrade.

Use new operation names or an explicit payload version for new request semantics. Canonicalization must define ordering for sets, distinguish absent from unknown where meaningful, normalize equivalent numeric forms, and keep meaningful sequence order for attempts/procedure steps.

The client persists database identity, scope, operation, complete canonical payload and key before sending a write. Retry uses the identical request. A network error does not authorize making a new key. A new intentional revision uses a new key plus the expected predecessor/version guard.

For an application outcome, repeated host delivery should not create multiple “independent successes.” Distinguish transport idempotency from domain evidence identity: different keys that describe the same run/test artifact still represent one evidence unit for aggregate support.

Current `WriteResult` returns one ID. If a new operation needs multiple IDs or a richer receipt, define its own result and durable replay semantics explicitly. Avoid overloading a result that old clients understand.

## 5. History, invalidation, deletion and privacy

| Event | Local consequence | Cross-project consequence |
| --- | --- | --- |
| Source memory invalidated | Hide it from ordinary active retrieval; mark dependent local advice unsupported or review-needed according to explicit policy | Do not change other projects' results using private invalidation data |
| Source memory deleted | Remove its content and incident links; tombstone relevant creation operations; detach or mark missing support in surviving local derived records | Existing published lesson keeps its own review lifecycle; no private IDs/sources appear in global history |
| Public knowledge version invalidated | Exclude from eligible advice; retain authorized history and reasons | Visible public status may affect projects that include global knowledge |
| Application evidence deleted | Preserve only the permitted minimal event/identity needed by policy; recompute utility if support disappeared | Project-local aggregate changes remain private |
| Strategy version superseded | Keep old version addressable for history; select the newer accepted revision for applicable future advice; rollback creates another new revision rather than resetting the head | Transfer only an explicitly reviewed public version |
| Draft rejected | Keep review result if retention policy permits; do not turn rejection into evidence that the underlying fact is false | No automatic publication |

Deletion of a source does not erase words already copied into a derived lesson or exported skill. Document that behavior and provide an explicit review/removal path for those derivative artifacts. Do not market source deletion as full erasure across independently published copies.

Expand `tombstoneCreationReceipts` and its operation lists for new records/events. A delayed retry must return the deleted-resource result rather than reconstructing content. Preserve deletion acknowledgments, while avoiding raw sensitive payloads in tombstones.

Keep “historical evidence as recorded” distinguishable from “currently eligible advice.” Provenance displays must apply scope checks even when their purpose is debugging.

## 6. Embeddings, caches and budgets

The graph is authoritative. New advice eligibility cannot depend on stale vector-cache membership. Reuse the existing encoder fingerprint and scoped namespace mechanism; do not add an independent vector database.

Changing metadata only, such as a qualification flag, should not require re-encoding unchanged text. Changing searchable advice text creates or invalidates its embedding under the appropriate scope/version. Changing cosine cutoff reuses existing vectors. A model switch must continue to keep query and candidate vectors in the same encoder space.

Audit the explicit operation switch in `Store.write`: new text/status/scope changes must invalidate the correct in-memory indexes. Deletion and invalidation must clear or render inaccessible all affected cached versions. A failed cache cleanup cannot resurrect graph-ineligible advice.

Source code already keeps four recently **created** encoder namespaces per scope. This is not LRU by last retrieval. Do not change retention as incidental intelligence work. [Vector cache](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/internal/store/vector_cache.go)

Start the explicit advice packet within the existing 8,192-byte/five-item envelope. Preserve UTF-8 boundaries and source attribution. If exact safety/applicability conditions do not fit, skip the item and record the omission reason; do not truncate away the qualification that makes the advice valid. Byte counts and token estimates must remain separately labeled.

## 7. Upgrade and rollback validation

A safe release sequence is: stop the old daemon cleanly, retain a verified backup/export or offline copy appropriate to the engine, install the complete matching binary/native-library package, start the new daemon, validate migration and read-only compatibility, then enable new write paths.

Transactional migration rollback covers a failed migration. It does not mean an old binary can safely open a successfully upgraded schema. Application rollback may require restoring the pre-upgrade database with the matching old runtime. Document the boundary and prevent old binaries from mutating an unsupported new schema.

Release acceptance must include:

- Old receipts replay before and after migration; deleted receipts stay deleted.
- Existing IDs, scopes, proposal/publication visibility and ordinary query outputs are preserved.
- New writes are atomic across crash-before-commit and lost-acknowledgment cases.
- New client/old daemon fails intelligibly without dropping fields or writing a weaker operation.
- Private outcomes in A cannot change B's ranking, counts or explanations.
- Stale synthesis cannot activate after source invalidation or a competing version commit.
- Source deletion, cached vectors, history and exported artifacts behave as documented.
- The chosen native package runs without Docker or a generative-model service.
- Host-free deterministic tests and host/model-dependent experiments are reported separately.

Run targeted tests while developing, then the repository's required release gates. Report failures and unexecuted environments honestly; a passing fixture test does not establish improved agent competence.

## Implemented v8 upgrade (BB-0069)

Schema v9 adds nullable origin, group, observation time and check receipt to `Memory`. It creates scoped episode, attempt, assessment and application tables, versioned knowledge heads/revisions and material support edges. Migration creates these structures in one transaction. Historical lessons retain their ordinary search and history. Learning tables start empty on upgrade.

A running daemon advertises registered versioned operations in sorted `capabilities.read` and `capabilities.write` lists. A stopped status omits capabilities. A client verifies daemon identity before dispatching a negotiated operation. Versioned requests enforce unique exact fields, valid Unicode and a 65,536-byte ceiling on both incoming and canonical JSON. Existing v1 operation encodings retain their receipt fingerprints.

For rollback, stop the daemon and restore the offline v8 backup with the matching binary. In the native two-binary check, the v8 executable refused a v9 database before a BigBrain mutation. Opening and closing the LadybugDB file changed its physical hash. Preserve the offline backup as the byte-for-byte reference.

## Structured candidates in schema v10 (BB-0075)

Schema v10 appends four nullable fields to `Memory` for a structured proposal's payload, source experience ID and two original citation counts. A candidate keeps its supporting and contrary sources in scoped edges. History reconstructs citations from the remaining edges after deletion. The original counts let a reviewer detect lost material. Old proposals retain their recorded extractive or external origin and existing write receipts.

Use `learning submit` for new structured candidates. The command saves a project proposal for review. The legacy `publish` operation continues to accept proposals created through `consolidate`. Prepare a stopped, offline backup before opening the database with the newer binary. Restoring that backup with the matching binary gives the rollback point.

## Scoped reviews in schema v11 (BB-0076)

Schema v11 adds `LearningReview` and a nullable review head on the project proposal. Existing candidates start without a review. Acceptance commits the review, first revision, head, support edges and receipt together. Review history records the standing grant in effect at the time. The database directory's `review-policy.json` controls future reviews.

Deleting the candidate removes unaccepted reviews and tombstones their receipts. An accepted revision retains its reviewed content, grant and receipt, and its decision loses the deleted proposal ID. Invalidating or deleting a supporting observation changes the revision's live support status. Knowledge reads can still inspect the reviewed content.

[Migration fixtures](../../../internal/store/learning_migration_test.go) · [Capability matrix](../../../internal/daemon/capabilities_test.go)

## Application attribution in schema v12 (BB-0077)

The v9 catalog reserved application identities and events. Schema v12 enables their writers and adds a nullable original utility evidence count to each assessment. Earlier assessments keep their historical payloads and fingerprints. A project application can cite previously attached attempt evidence or a subsequent observation explicitly grouped under its attempt ID. Deletion detaches erased references. Readers compare the surviving proof with its original cardinality before reporting effective utility.

A v11 writer omits application events and their assessments from episode deletion. Its schema check rejects the v12 catalog, protecting those records and their tombstones. Restore a stopped pre-upgrade backup to roll back.

## Searchable knowledge revisions in schema v13 (BB-0078)

Each revision stores the distinct search terms of its own statement. The upgrade derives them from existing stored revision payloads inside the schema transaction. The logical revision, review, source and historical receipt keep their identities. An incomplete historical payload supplies no inferred statement. Public revisions have terms derived only from public text. This representation works with the bundled LadybugDB library offline.

## Deleting a reviewed family (BB-0079)

The daemon negotiates `knowledge-delete-v1` for a saved request containing the owner scope, family ID and key. A single graph transaction removes its head, revisions, support edges and revision approvals. It clears candidate pointers to those approvals and tombstones each creation receipt using its original operation and scope. The deletion acknowledgment replays across restart. A project may delete its own family. A public family requires the global scope. Applications retain the historical identity and ordinal they used.

Source deletion detaches citations from local records. A surviving proposal has its own text and can be removed with the ordinary scoped `delete` command. An independent publication requires a separate deletion in its owning scope. Exported Markdown, saved CLI requests, backups and check artifacts are files under their owner's control. Remove those copies separately when required.

## Guarded revisions on schema v13 (BB-0066)

The revision writer uses the existing family head, per-ordinal payload, approval, support edges, search terms and receipt tables. Each restore adds its source ordinal to its own payload. Every application still identifies the ordinal its caller selected. Deleting a family tombstones its qualification and revision receipts together. Deleting a source proposal clears its approval link and prevents a later restore that depends on that proposal.

The pre-revision v13 daemon can read the new current ordinal. Its older response shape omits the restore provenance. A client that needs to write a revision checks for `knowledge-revise-v1` before sending its saved request. The native compatibility check reopened a restored family with both binaries and replayed the original edit and restore IDs on the newer daemon.

## Reviewed public projections in schema v14 (BB-0072)

The migration adds `LearningPublication`, an origin-project relationship from an independent public revision to the exact private revision approved for transfer. A new public family has its own ID, search terms and public citation. Its head, revision and the origin-owned write receipt commit together. Removing the private endpoint detaches the derivation. Public reads, advice and fingerprints continue to use the approved public fields. Explicitly deleting the public family tombstones the publication receipt in its original scope.

Existing text lessons and receipts keep their original representation. A recognized historical global revision with incomplete guidance can expose its public text, citation and reviewer with unknown support. A public row whose payload declares a different owner yields only its graph identity and lifecycle. An older binary requires its matching offline backup after the v14 upgrade. The database owner configures transfer grants in `publication-policy.json`. A source project's local qualification policy continues to govern local revision writes.

## Exact reconciliation endpoints in schema v15 (BB-0081)

`LearningClaim` links a project-owned reconciliation to each reviewed revision by its physical ID and side. Legacy reviews continue to use their original `Evidence` relationships. The new operation creates the review, both links and its receipt in one transaction. Source observations and prior ordinals remain available in history. Deleting an endpoint detaches its link. Deleting the review erases both links and tombstones its creation receipt. A binary that supports v14 can reopen its matching pre-upgrade backup.

## Local material dependencies in schema v16 (BB-0082)

Qualification freezes the cited supporting and contrary originals. It also binds the effective assessments of the source experience whose verification or utility evidence intersects those citations. Each bound dimension retains its original evidence count. Invalidating a source, erasing a proof or correcting the bound assessment makes the affected private revision stale. Other trials have their own execution IDs. A read checks the surviving edges, current status and effective judgments before advice can recommend the revision.

An evidence change and the originating project's publication notices commit together. There is one notice per affected public artifact. The record stores the origin scope, public ID and publication kind. It survives deletion of the private evidence. Deleting the public artifact removes its notice. `knowledge notices --project ID` lists the owner's notices. Target projects continue to read the independent public revision, including its original citation and applicability.

The migration recovers dependencies from surviving qualification and assessment history. Unrecoverable material yields unknown support. Known source loss yields stale support. Restoring a matching pre-upgrade database permits rollback to v15. Revision embeddings share the four-fingerprint retention policy with ordinary memories and use a separate bucket per model and scope. The current graph selects the revision. The encoder and exact current text identify a reusable vector.

## Project-owned transfer applications in schema v17 (BB-0086)

An application stores the target knowledge scope with its immutable family and ordinal. A null scope on pre-v17 rows identifies the private knowledge of the owning project. Existing application receipts, historical events and reads preserve their original bytes. Use `knowledge_scope:"global"` in the saved request when the target is a reviewed public revision. The CLI negotiates `application-transfer-record-v1`. Local and public decisions share the existing receipt operation and idempotency keys. Replay checks the owning project and canonical request, including after deletion. The target retains its own application history after public withdrawal. Restore a matching v16 backup to reopen the catalog with a v16 binary.

## Explicit declarations in schema v18 (BB-0084)

The migration adds empty preference head and revision tables. Existing raw preference memories retain their IDs, receipt hashes, search entries and history. New declarations use an exact scope, user and topic lookup. They enter a task briefing through the negotiated preference capability. Schema v17 binaries reject the upgraded catalog. A new client negotiating a preference operation with a v17 daemon receives `UNSUPPORTED_CAPABILITY`. [Preference wire contract](../contracts/learning-wire-v1.md#explicit-user-preferences)

A current family requires consecutive ordinals through its head and a live declaration receipt for each revision. A damaged imported family with a missing intermediate revision yields a withheld preference decision. Erasure of that incomplete history fails before committing a deletion receipt. This prevents a later retry from appearing to replay a successfully erased revision. The graph checks identities and counts before transferring bounded values to the Go reader.

## Reviewed procedures in schema v19 (BB-0085)

A revision carries an `is_procedure` marker so the database can select only supported kinds before applying a client's inspection and result budgets. Older revisions retain their payloads, search terms and receipt fingerprints. New reviews and restores set the marker, store the full procedure and bind both the canonical revision and its approval, including the source snapshot, with a SHA-256 digest in the acceptance record in the same transaction. An exact read or briefing checks that digest even after the originating proposal is erased. The scoped index represents the statement. Every returned procedure reads its step data from the exact revision selected by the graph. [Procedure wire contract](../contracts/learning-wire-v1.md#reviewed-procedures)

## Independent public procedure approval in schema v20 (BB-0090)

Schema v20 adds `LearningPublicApproval`. A new procedure publication stores its grant and the digest of the complete approved public revision in the same transaction as the revision and receipt. Existing lessons, warnings, private reviews and receipt fingerprints retain their prior representations. Erasing private material preserves the public grant. Withdrawing the public family removes its grant and tombstones the originating publication receipt. A v19 daemon declines the new operations during negotiation. Reopening the catalog with v19 requires its matching pre-upgrade backup. [Publication and export contract](../contracts/learning-wire-v1.md#portable-procedure-drafts)
