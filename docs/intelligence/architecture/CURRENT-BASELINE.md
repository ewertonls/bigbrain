# Current BigBrain baseline and implementation seams

**Historical source audit.** Every statement of “current” behavior, task status and proposed next step below refers to `4baf1c0` on 2026-11-30. For implementation use the [reconciled baseline and source links](../README.md#reviewed-checkout) and the [native task map](../README.md#task-map). The [47-file inventory](SOURCE-BASELINE.json) records the exact Git blobs inspected.

**Reviewed snapshot:** `ewertonls/bigbrain` `main` at [`4baf1c02472d497e6cd87ef82991387d99bb06f3`](https://github.com/ewertonls/bigbrain/commit/4baf1c02472d497e6cd87ef82991387d99bb06f3), committed 2026-11-30 14:39:35 UTC. **Review date:** 2026-11-30.

This is a read-only source review for planning. It inspected the repository tree, 47 selected source/documentation/task files, and the contracts below. It did not build BigBrain, run tests, install a model, exercise a host integration, or verify the repository's historical test logs. “Implemented” below means supported by the inspected code, not independently reproduced in this review. Re-check the checkout and commit before creating implementation tasks.

## 1. What to preserve

BigBrain already has the foundation required for an intelligence layer: a local graph, provenance, stable IDs, explicit writes, scoped retrieval, proposal/publication workflows, feedback, reconciliation, offline embeddings, and agent integration. Extend these components. A new graph database, microservice architecture, mandatory LLM daemon, or broad rewrite is not justified by this review.

The runtime is a Go executable with CLI and daemon entry points. LadybugDB is an embedded native dependency; the source uses its Go binding through CGO. Packaging includes the adjacent native library. The database is authoritative, while the bbolt vector cache is derived state. The existing Makefile builds with `system_ladybug`, CGO include/library paths, and a runtime library path. A Docker packaging recipe is optional tooling, not an inherent runtime dependency. [Build](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/Makefile) · [Dependencies](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/go.mod) · [Store](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/internal/store/store.go)

The current architecture already distinguishes retrieval priority from evidential confidence and says that reads must not reinforce knowledge. It also specifies that the operating-system account is the access boundary: project scopes prevent accidental mixing within a request, but are not multi-tenant authorization. Preserve that distinction in documentation and tests. [Architecture](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/docs/ARCHITECTURE.md)

## 2. Feature-by-feature baseline

| Desired capability | Existing foundation, confirmed in source | Missing or materially incomplete for the proposed product |
| --- | --- | --- |
| Experience learning | `episodic`, `decision`, `observation` memories; source references; external lesson proposals | Task/attempt identity, structured context, explicit outcome, independent verifier, and an application-to-outcome learning loop |
| Negative knowledge | Arbitrary typed relationships; sourced observations; contrary claims in reconciliation | Scoped failure lessons with prerequisites, exclusion conditions, observed failure mechanism, and bounded preventive warnings |
| Anticipatory recall | Hybrid search; bounded `context` packets; startup/resume/compaction recall | Task-intent input, pre-decision retrieval, applicability gates, rationale for inclusion, and justified abstention |
| Cross-project learning | Reviewed publication creates a global lesson; private evidence remains project-owned | Rich approved applicability in the published record, explicit transfer verification, and project-local application/outcome receipts |
| Adaptive strategies | Procedural memory; relationship priority changes; local draft revisions | Stable strategy identity with immutable versions, outcome attribution by version, competing revisions, comparison, promotion and rollback |
| User modeling | Generic `preference` memory type; explicitly requested global records | Structured preference source/authority, confirmation status, exceptions, scoped precedence and correction lifecycle |
| Knowledge reconciliation | `different_contexts`, `disputed`, `supersedes` review records | Automatic candidate discovery and deterministic recommendation behavior around disputed/superseded knowledge |
| Skill distillation | Existing hand-written plugin skills | Generated skill proposal/export workflow, provenance manifest, applicability and dependencies, evaluation and explicit activation |
| Metacognition / uncertainty | Optional relationship confidence; retrieval fallback reason; open handoff questions | Evidence sufficiency, unknown applicability, unresolved contradictions, unsupported inference labels and explicit “no reliable advice” output |

These gaps refer to the inspected canonical protocol/schema/CLI and source tree. They do not claim that a future branch or an external agent cannot emulate some behavior with free-form text.

## 3. Exact implementation seams

| Area | File and relevant symbols | How to extend without bypassing invariants |
| --- | --- | --- |
| CLI dispatch and flags | [`cmd/bigbrain/main.go`](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/cmd/bigbrain/main.go): `execute`, `dataCommand`, `parseDataRequest`, `callDaemon` | Add narrowly scoped command handlers. Keep scope resolution, JSON envelopes and retry behavior consistent. Update help routing for any nested commands. |
| Protocol | [`internal/protocol/protocol.go`](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/internal/protocol/protocol.go): `RecordRequest`, `QueryRequest`, `Response`, `WriteResult` | Define explicit validated types for new domain operations. Avoid encoding essential contracts solely into memory prose or arbitrary edge strings. |
| Schema | [`internal/store/schema.go`](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/internal/store/schema.go): `migrations`, `openSchema`, `checkSchema` | Append migrations after current version 8. Do not rewrite applied migration entries. Extend catalog checks and old-database fixtures. |
| Transaction/idempotency | [`internal/store/store.go`](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/internal/store/store.go): `Store.write`, `Record`, `Link` | Reuse atomic mutation plus receipt semantics. Audit cache invalidation switches for every newly introduced operation. |
| Daemon | [`internal/daemon/server.go`](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/internal/daemon/server.go): `serverState.routes`, `operation`, `requestOperation`, `verifyRequest` | Keep graph mutations behind `databaseMu`. Perform agent synthesis outside the transaction and lock, then validate and commit a bounded request. |
| Retrieval | [`internal/store/retrieval.go`](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/internal/store/retrieval.go): `QueryWithProgress`, `visibleMemories`, `scopeParameters`; [`search.go`](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/internal/store/search.go): `visibleIndexes` | Reuse candidate generation, but apply structured scope/qualification/applicability checks before final task-advice ranking and truncation. Keep ordinary `query` semantics stable. |
| Hybrid/graph ranking | [`hybrid.go`](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/internal/store/hybrid.go): `hybrid`, `queryVector`; [`propagation.go`](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/internal/store/propagation.go): `linkPriority`, `propagate`, `walk` | Treat existing scores as retrieval signals, not probabilities of truth or task success. Do not turn an arbitrary edge label into a verified causal assertion. |
| Context packets | [`cmd/bigbrain/context.go`](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/cmd/bigbrain/context.go): `projectContext`, `recallMatches`, `contextCommand` | Reuse explicit budgets, receipt hashes and preview behavior. Add applicability and unknown-state explanations in a separate advice contract. |
| Host integration | [`cmd/bigbrain/hook.go`](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/cmd/bigbrain/hook.go): `runPluginHook`, `handlePluginHook`, `hookRecall` | Keep hooks bounded and nonblocking. Use agent skills/CLI as the portable path for task intent; do not assume a host supplies unverified pre-tool hooks. |
| Review/retry UI | [`handoff.go`](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/cmd/bigbrain/handoff.go): `handoffDraft`, `changeDraft`; [`handoff_save.go`](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/cmd/bigbrain/handoff_save.go): `freeze`, `saveHandoff` | Reuse review revision checking and frozen retry manifests where appropriate, but do not confuse session-draft revisions with persisted strategy versions. |
| Optional MCP | [`internal/mcp/server.go`](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/internal/mcp/server.go): `NewServer`, `addTool`, `decodeArguments` | Mirror a stable CLI/daemon contract after it works. Keep MCP optional and avoid implementing separate learning semantics in the adapter. |

## 4. Learning behavior that must not be overstated

### 4.1 Consolidation is extractive or externally supplied

[`Store.Consolidate`](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/internal/store/consolidation.go) accepts 1–100 distinct active project evidence IDs. The `originalEvidence` predicate excludes `lesson_proposal` and `reconciliation`. Canonicalization sorts/deduplicates IDs for stable retries.

Without an external proposal, `synthesize` takes the first sentence/line of each memory, capped at 240 UTF-8 bytes, groups normalized identical wording, and orders groups by occurrence count. This is useful evidence packaging, but it does not discover a causal mechanism or generalize a procedure semantically. The external mode is the natural seam for a connected agent to supply `text`, `applies_when`, `rationale` and `producer`. The engine validates identity/scope/structure, not the truth of the generated conclusion.

A new synthesis workflow should explicitly distinguish observed facts, proposed explanations, generalized advice and tested procedures. Repeated paraphrases of one run are not independent support.

### 4.2 Publication currently drops structured applicability

[`Store.Publish`](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/internal/store/publication.go) creates a new global `lesson` with its own ID, text, source, timestamp and active lifecycle. Its `published_from` edge is owned by the originating project. The global record does **not** copy `proposal_applies_when`, `proposal_rationale`, `proposal_origin` or `proposal_producer`. The public payload is deliberately narrow.

Therefore transferable structured conditions require an explicit new reviewed publication contract. Do not silently expose the private rationale or evidence IDs. Do not infer missing applicability for existing global lessons. Legacy records should be represented as unqualified/conditions-unknown until reviewed. A publication review must cover exactly the public text and structured fields that other projects will receive.

### 4.3 Feedback records use, not verified effectiveness

[`Store.Feedback`](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/internal/store/feedback.go) increments weight and activation count and sets the last activation time. Optional confidence changes require a visible active evidence ID. The request has no success/failure/partial/unknown outcome field and no independent verification contract.

Keep this behavior compatible. Add separate application and outcome records instead of interpreting old feedback events as successes. A retrieved, emitted or selected item is not necessarily applied, and an applied item is not necessarily helpful. Even a successful task does not establish that every included lesson caused the success.

For global relationships, project use writes `EdgeAdjustment` in that project. Another project's queries cannot inherit its private adjustments. This is a useful model for project-local strategy utility.

### 4.4 Reconciliation is a sourced review record

[`Store.Reconcile`](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/internal/store/reconciliation.go) records a local review with `supporting_claim` and `contrary_claim` links. Outcomes are `different_contexts`, `disputed` or `supersedes`, with a named superseding side where required. It does not change either claim's lifecycle or automatically remove the superseded claim from retrieval.

The proposed intelligence layer needs an explicit, scope-local policy for using these reviews in recommendations. Do not reinterpret all old reviews as global invalidations. A local exception should not silently disable global advice for unrelated projects.

### 4.5 Existing active status does not mean reviewed knowledge

A consolidation proposal is stored as an active `Memory`; `visibleMemories` filters by lifecycle and scope, not by “approved advice” status. Ordinary queries can therefore retrieve proposals. `protocol.Memory` exposes type, ID, scope, text, source and time; proposal metadata is read through `History`, not the basic query projection.

Keep general retrieval useful for investigation. Add explicit qualification gates to the task-advice path so a proposed or disputed claim is not emitted as established guidance. This must be covered by a test where an attractive unreviewed proposal outranks the accepted lesson in raw semantic similarity.

## 5. Context and integration baseline

The current `projectContext` has an **8,192 UTF-8 byte** total cap, not an 8,192-token cap. It emits at most five memories. Each memory text excerpt is capped at 1,200 bytes and source excerpt at 350 bytes. The receipt contains emitted IDs/hashes, exact byte count, duplicates, budget skips and fallback. Preview avoids updating recall state. These are implementation facts, not optimal future tuning claims.

Startup, resume and post-compaction hooks recover selected IDs or the latest confirmed handoff. They do not currently inspect the incoming task's intent. The hook command has a two-second deadline and limits host input to 64 KiB. Automatic recall uses a running daemon and skips unavailable state. Stop/PreCompact handling retries a previously frozen reviewed save; it is not a background reflection engine.

The existing checkpoint skill distinguishes explicit user requests from automatic capture. It can save an explicitly requested global preference, stages automatic handoffs for review, and requires review of the exact global lesson text/source. These are current integration behaviors that the new policy must deliberately preserve or supersede with a documented user-controlled policy, not accidentally bypass. [Checkpoint skill](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/plugins/bigbrain/skills/checkpoint/SKILL.md) · [Recall skill](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/plugins/bigbrain/skills/recall/SKILL.md)

## 6. Schema and compatibility constraints

The inspected `migrations` array has eight entries, so the current stored schema version is **8**:

| Version | Change |
| --- | --- |
| 1 | `BigBrainSchema`, `Memory`, `Receipt`, `Evidence` |
| 2 | Memory type |
| 3 | Relationship owner scope |
| 4 | Active/invalidated lifecycle and receipt deletion state |
| 5 | Repair missing defaults after exports/imports |
| 6 | Confidence, activation count, last activation and creation time |
| 7 | Proposal origin, producer, applicability and rationale |
| 8 | `EdgeAdjustment`, `FeedbackEvent` and reconciliation metadata |

There is no canonical task-experience, outcome, strategy-version or skill-artifact table in this schema. Memory type validation accepts the seven public original types; `lesson_proposal`, `lesson` and `reconciliation` are created by dedicated domain operations. Generic `Link` blocks the reserved derivation/publication/reconciliation relationships for those special records. Extend that protection to any new derived entity, rather than allowing callers to forge reviewed provenance through generic links.

The following compatibility work is essential:

1. **Protocol negotiation.** Protocol version is currently 1. Daemon and MCP decoding reject unknown fields. New client payloads are not automatically accepted by old daemons merely because added fields are optional on the new struct. Decide whether to add capabilities, distinct operations or a protocol bump. Unsupported advice operations must return an intelligible “upgrade/restart required” outcome.
2. **Receipt stability.** `Store.write` hashes JSON of the canonical request, commits the mutation and receipt atomically, and replays the original result ID. Introducing defaulted fields can change the fingerprint of old requests. Preserve old canonical forms or version operations explicitly.
3. **Multiple records per transaction.** A task-experience write may create one parent and multiple attempts/evidence links. Choose a stable receipt root and response representation; do not leave partial graph writes behind and “repair” by inventing new idempotency keys.
4. **Cache invalidation.** `Store.write` currently invalidates indexes through an operation-name switch. Every new mutation that changes candidate text, scope, status or eligibility needs explicit invalidation. The graph remains the authority when cache cleanup fails.
5. **Deletion.** `tombstoneCreationReceipts` enumerates existing creation/event operations. Add new operation families to deletion/tombstone handling, and define whether derived records become unsupported, require review, retain sanitized evidence summaries, or are deleted. Never recreate a deleted resource on a delayed retry.
6. **Concurrency.** The daemon serializes normal store operations. A slow external LLM call or whole-corpus reflection pass must not hold `databaseMu` or a write transaction. Read a bounded evidence snapshot, synthesize outside the critical section, then verify expected revisions and commit.
7. **Scope and statistics.** Filter before candidate limits and graph expansion. Private usage, success counts, negative examples and applicability evidence from A must not alter B's output/order unless explicitly published.
8. **Legacy migration.** Preserve unknown values as unknown. Old usage count cannot become success count; old confidence is not calibrated probability; old proposals cannot become validated strategies; unqualified global lessons cannot acquire fabricated prerequisites.
9. **Version history.** Handoff draft `Revision` is local review state, not a general persistent knowledge-version mechanism. Implement stable strategy identity and immutable versions explicitly if the new design requires them.
10. **Evaluation provenance.** A test process exit code, reviewer assertion and model self-evaluation are different evidence sources. Store this distinction so the learning loop cannot promote its own claims just by repeating them.

## 7. Embedding/settings work already landed

Do not recreate the earlier “add model directory / global-project model settings / cutoff UI” tasks. This snapshot includes:

- Built-in verified multilingual catalog entry and explicit install.
- Global/project selection, inheritance and reset.
- Configurable shared model directory.
- Minimum cosine resolved independently from model selection.
- Daemon-effective model status separated from local configured intent.
- Four recently created encoder namespaces retained per scope in the vector cache.
- Existing Explorer and plugin surfaces exposing these settings.

The catalog contains one built-in verified model, `blink-multilingual`, pinned to Hugging Face revision `de97a396996d93b039aa48463ab34f5459657529`. Additional formats are still separate work. The intelligence proposal should depend on the embedding abstraction, not on imaginary model support or on a new inference service. [Catalog](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/internal/modelcatalog/catalog.go) · [Settings](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/internal/modelsettings/settings.go) · [Current README](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/README.md)

## 8. Kadai integration based on the actual repository

[`.kadai.yaml`](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/.kadai.yaml) contains:

```yaml
schema_version: 1
tasks:
  root: tasks
ids:
  prefix: "BB"
timezone: "America/Maceio"
```

An existing child task uses this frontmatter shape:

```yaml
---
kadai: task
id: "BB-0055"
title: "Show effective daemon settings and provenance in the CLI and GUI"
status: "done"
parent: BB-0052
depends_on: [BB-0054, BB-0056]
---
```

This is an observed example, **not a new task to import**. Body content includes rationale, criteria, links and optional `<!-- kadai:log:start -->` / `<!-- kadai:log:end -->` log sections.

At this snapshot:

- Learning milestone `BB-0005` and consolidation task `BB-0027` are marked done. Do not recreate their shipped behavior as new unfinished work.
- Embedding-model milestone `BB-0052` is marked todo even though daemon-status task `BB-0055` is done.
- Deferred format investigation `BB-0060` is marked todo.
- `tasks/07-embedding-models/` exists, while `ROADMAP.md` still lists only phases 00–06. Treat the task tree as evidence that the roadmap needs reconciliation.
- No tracked `AGENTS.md` appears in the inspected recursive tree. A later/local checkout can add instructions, so read those before modifying files.

For the Codex planning pass:

1. Read the checkout's current instruction files, `.kadai.yaml`, existing task tree and relevant issue/PR state. Record the new baseline SHA and differences from this packet.
2. Run installed Kadai help and inspect its actual supported creation/edit/validation commands. The README documents `kadai ready`, `kadai show ID` and `kadai tree`; this review did not verify a creation-command syntax.
3. Use this package's logical task identifiers as a mapping source, not as final `BB-xxxx` IDs. Allocate IDs through the current CLI/convention after discovering occupied IDs. Do not assume the next ID is 0061.
4. Reuse/update overlapping tasks when appropriate. Add new milestones after existing scope, with dependencies on the specific capabilities actually required. Do not make all intelligence work wait on unrelated later embedding formats.
5. Preserve existing IDs, states, dependency meaning, task bodies and logs. Record logical-to-native mappings in the planning output.
6. Validate hierarchy, dependency acyclicity, missing references and readiness with the installed tool. Report task counts and new/updated/skipped mappings.
7. This packet authorizes planning guidance; the user's requested ZIP does not itself require making tasks or commits in the live repository during this research turn.

## 9. Validation reuse and limits

Existing relevant suites include `internal/store/consolidate_test.go`, `publication_test.go`, `feedback_test.go`, `reconciliation_test.go`, `migration_test.go`, `lifecycle_test.go`, `hybrid_test.go`, `propagation_test.go`, the protocol tests, and `tests/acceptance/learning.go`. File existence was verified in the tree; the learning acceptance implementation was read. This review did not inspect every test assertion or run these suites.

The learning acceptance path already checks scoped publication, feedback attribution, cross-project visibility and reconciliation. Extend it with genuinely new behavioral assertions: verified versus unknown outcomes, wrong-context abstention, independent-evidence counting, version attribution, stale proposal rejection, and deletion/retry behavior. Do not substitute “the new struct round-trips” tests for a demonstrated reduction in repeated task errors.

Existing Makefile targets `make test`, `make test-learning`, `make test-integration` and `make evaluate-memory` are verified. Run targeted suites during implementation, then the required release gates. Record runtime tests separately from paper-inspired experimental evaluation. This document reports no new benchmark result.

