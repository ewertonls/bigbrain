# BB-0067 · First learning loop

**Decision.** Store the fields used for identity, visibility, head comparison and live support as typed LadybugDB properties and relationships. Store bounded, validated descriptive fields as canonical JSON in a `STRING`. Use a distinct capability per operation on protocol v1. This is the contract for subsequent implementations. The experimental tables live only in disposable test databases. [Wire contract](../contracts/learning-wire-v1.md) · [Native card](../../../tasks/08-qualified-learning/02-learning-contract.md)

## Object map

| Object | Storage and identity |
| --- | --- |
| Evidence | Keep the original `Memory` ID, scope, text, source and lifecycle. New capture can atomically attach origin, evidence-group ID and observation time as metadata. An adapter identifies the tool receipt or user statement. A generated summary remains attributed to its producer. |
| Experience and attempt | Give each a native result ID. Anchor the experience to a scoped memory and store the task correlation, goal, supplied context and origins beside it. An attempt stores its owning experience ID, optional previous attempt, approach and typed references to original evidence. A session ID is optional correlation. |
| Outcome assessment | Append a scoped record per assessment. Index the effective assessment by (scope, target kind, target ID, execution ID). Store the predecessor, observed result, verifier and distinct utility assessment. Keep evidence references resolvable for lifecycle checks. |
| Application | One project-owned identity binds an experience, attempt and exact (knowledge ID, revision). Append events with native IDs, state, expected previous event and reason. Update the current-event pointer in the event's transaction. |
| Proposal and preparation | Keep a project `Memory` of type `lesson_proposal`, with new structured candidate metadata, expected base, material snapshot and typed supporting/contrary references. A prepared bundle is a read result. A candidate stays inspectable through ordinary history. |
| Knowledge head and revision | `LearningHead(knowledge_id PK, scope, revision INT64)`. `LearningRevision(id PK, knowledge_id, scope, revision INT64, lifecycle, required_support INT64, payload STRING)`. The first accepted write's result ID identifies both family and revision 1. Every later revision has its own write result ID. Resolve an exact revision by family, scope and ordinal. |
| Review and conflict | Store an immutable attributed review with decision, policy version, allowed scope and kinds, rationale and expected candidate/head. Accepting creates revision 1 and its head atomically. Retain non-accepting reviews for history. Reuse visible reconciliation provenance for known disputes across families. Ordinary reconciliation retains its existing meaning. |
| Source dependency | Reserved `LearningSupport` edges from revision to original memory have an owning scope. Store the number of distinct required sources with the immutable revision. Resolve all required sources as active and visible before admission and on selection. Keep contrary references and the reviewed material snapshot separately. Generic `link` cannot grant support or qualification. |
| Transfer | Create an independently identified global head and revision from the reviewed public projection below. Keep private derivation and any review notice in the origin project. Target applications, outcomes and adjustments belong to the target. |
| Advice and derived data | Advice, briefing bytes, read descriptor, reasons, counts and fingerprints are projections. Reuse scoped retrieval and optional Blink for candidates. Read authoritative head, support and conflict state before ranking, counts or truncation. No application or assessment is implied by reading. |

The real binding can check the expected head inside the same transaction as the new revision and its receipt. It can count scoped live endpoints after a source is detached. **A test for at least one surviving source is insufficient** when a reviewer relied on two. Storing support IDs only inside JSON would require parsing every candidate and separately maintaining deletion information. Normalizing recipe steps and condition branches into graph nodes would add writes without aiding either check. Procedure and preference extensions belong to BB-0085 and BB-0084.

## Admission and state changes

The OS account is the access-control boundary. Scope restricts which records an operation may use or return. A reviewer ID attributes a decision under the configured local policy. Standing authorization can cover routine capture and scoped review.

- **Assessment.** Use a fresh execution ID for a real rerun. A correction must name the current assessment of the identical target and execution. Preserve both rows and count only the effective one for that execution. Group evidence by attributable episode across adapters. Success, failure, partial, blocked and unknown retain separate meanings. An interrupted task with no assessment remains unknown. A deterministic check needs a resolvable receipt for the actual check and target. A user attestation and an agent assertion retain their respective origins. An asserted confidence or similarity score supplies no calibrated probability.
- **Application.** Initial states are `seen`, `applied` or `skipped`, with null predecessor. From `seen`, allow `applied` or `skipped`; both are terminal for that decision. A repeated exposure has no new state. Reject a competing predecessor or a change to the bound attempt/revision. A separate real decision gets its own identity. Require an applied event, assessor, concise rationale and evidence for non-unknown utility. A successful task can have harmful or unknown utility. Count the stable application once.
- **Qualification.** Only a scoped, authorized review can qualify a candidate. Verify current original support, source snapshot, expected base, a nonempty condition, verification recipe and known visible conflicts. Reject, narrow and dispute leave the candidate outside direct advice until a valid acceptance. Source invalidation, a lost dependency, a changed effective assessment or an unresolved same-context conflict withholds affected local guidance. Revisions advance monotonically. Rollback creates a new reviewed revision from earlier content with revalidated support and revert provenance.
- **Applicability.** Evaluate `eq` and `in` with types preserved. Missing context is unknown, including under `not`. For `all`, any mismatch wins, otherwise any unknown yields unknown. For `any`, any match wins, otherwise any unknown yields unknown. Apply `any` to exclusions, with an empty list yielding mismatch. A matching exclusion or mismatched prerequisite blocks selection. Recommend only a matching prerequisite with all exclusions ruled out. Return conditional checks or abstain for unknowns. Observed absence requires an explicit boolean fact. An unresolved visible dispute, including one outside the initial candidate page, withholds direct advice. [Predicate contract](../implementation/RETRIEVAL-AND-APPLICABILITY.md#applicability-rules)

**Public projection.** Construct exactly `knowledge_kind`, `statement`, `applies_when`, `excluded_when`, `verification_recipe`, `approved_source` and `review{reviewer,policy_version,reviewed_at}` from the explicitly approved public values. Display them all for transfer review. The engine supplies public identity, scope, revision, lifecycle and record kind/version. The approved source is a public citation. Global eligibility depends on this review and public evidence. Private source edits, invalidation, deletion, counts, paths and notices cannot affect another project's public result or its explanation. A new authorized public revision or withdrawal can. Old `publish` receipts and text/source copies keep their independent lifecycle. [Worked public revision](../contracts/examples/application-result.json)

**Portable procedures (BB-0090).** The negotiated procedure publication extends the public projection with the explicitly reviewed `procedure` object. This includes public parameter declarations, steps, expected observations, failure and stop conditions, source example and exit checks. Reads check those fields against the digest stored with the public approval. The consuming project supplies its task and receives its own application counts. The exported Markdown retains the approved placeholders and exact public identity. [Wire operations and visibility](../contracts/learning-wire-v1.md#portable-procedure-drafts)

**Migration and deletion.** BB-0069 appends a migration at the then-current version inside `openSchema` and extends `checkSchema`. Preserve prior IDs, receipt hashes, raw query/history and nullable attributes. Legacy feedback records use. Absent conditions, verification, utility and outcomes stay unknown. Historical lessons and active proposals need review before qualified advice. Delete content and tombstone its creation receipts atomically, retaining the deletion acknowledgment. Explicit deletion of a public revision must find the publication receipt by result ID and use its **origin** scope in the tombstone hash. Purge scoped indexes for changed searchable content and vectors for erased content. Recheck eligibility against the graph even if cache cleanup fails. A local review notice cannot invalidate the global namespace. [Migration and deletion plan](../implementation/MIGRATION-AND-COMPATIBILITY.md)

## Reproduce the decision

From the repository root, with the pinned Go binding and native library:

```sh
make setup
CGO_ENABLED=1 CGO_CFLAGS="-I$PWD/lib-ladybug" CGO_LDFLAGS="-L$PWD/lib-ladybug" \
  go test -tags system_ladybug -ldflags "-r '$PWD/lib-ladybug'" -count=1 \
  -run 'TestLearning(Contract|Scope).*Spike' ./internal/store ./internal/daemon
```

The schema check uses test-only Node dependencies. An existing Ajv 8 installation with format validation also works.

```sh
scratch=$(mktemp -d)
npm install --prefix "$scratch" --no-save ajv@8.20.0 ajv-formats@3.0.1
NODE_PATH="$scratch/node_modules" node docs/intelligence/contracts/check-examples.cjs
```

| Check | Observed result on macOS arm64, Go 1.27.4, go-ladybug and LadybugDB 0.17.0 (source baseline `518bc98`) |
| --- | --- |
| [Atomicity and replay](../../../internal/store/learning_contract_spike_test.go) | Historical v8 `record` key `saved` replayed `D1` across reopens. An interruption immediately before commit left zero heads, revisions or new receipts. Retrying the saved create committed revision 1. Two writers expecting 1 yielded one revision 2 and one `STALE_REVISION`, with no losing receipt. After deletion and reopen, both create keys returned `RESOURCE_DELETED`, a changed payload conflicted, and the delete acknowledgment replayed. |
| [Scoped support](../../../internal/store/learning_scope_spike_test.go) | The origin saw two eligible rows after publication. The target saw zero with global inclusion off and one with it on. Foreign and absent evidence produced the same `NOT_FOUND`. Invalidating then deleting one of two material sources withdrew only the local row. Across reopen the target's fingerprint stayed identical and the publication key replayed. A separate explicit public deletion tombstoned that key. |
| [Wire seam](../../../internal/daemon/learning_wire_spike_test.go) | The current client read the identity from legacy and extended status replies. A reader of the proposed extension distinguished missing capabilities from the read/write lists. The v1 operation handler rejected an extra field on `record` before reaching the writer. |
| [Record examples](../contracts/check-examples.cjs) | Node 24.16.0, Ajv 8.20.0 and ajv-formats 3.0.1 accepted 8 origin records, 1 advice request and 6 target records. N01–N05 failed their individual constraints and an invalid timestamp failed format validation. A proposal citing the other project's `e-target-check` passed structural validation. Its material reference failed scoped lookup in the native spike. |

The runtime checks use the serialized write-owner model with two callers and one connection. They inject a rollback and reopen real files. Canonical JSON checks replayed reordered object keys and material IDs, accepted 65,536 encoded bytes and rejected 65,537. Process-kill recovery belongs to BB-0079, the production migration and client/daemon matrix to BB-0069, and agent-performance evaluation to BB-0096.
