# Target architecture

This is the implementation target for the [reconciled backlog](../README.md#execution-order). The engine/agent split, visibility rules and revision semantics apply across phases. Storage layouts and endpoint names below are design options for [BB-0067](../../../tasks/08-qualified-learning/02-learning-contract.md). For existing behavior see the [reviewed checkout](../README.md#reviewed-checkout) and [original source audit](CURRENT-BASELINE.md).

## 1. One engine with four conceptual layers

![Four conceptual layers](../diagrams/01-conceptual-layers.svg)

| Layer | Responsibility | Concrete representation |
| --- | --- | --- |
| Memory | Preserve attributable observations and source references | Existing memories, source metadata, lifecycle and graph links |
| Experience | Relate a task to attempts, applications and outcomes | Typed records referring to existing evidence IDs |
| Knowledge | Preserve qualified lessons, hazards, preferences and procedures | Versioned knowledge metadata, evidence dependencies and applicability |
| Intelligence | Select useful knowledge for a declared task and revise it from outcomes | Eligibility rules, bounded briefings, external synthesis proposals and evaluations |

These layers describe responsibilities. They do not imply four databases, services or autonomous agents. Keep the existing Go CLI and automatically started daemon, LadybugDB and native Blink retrieval. Do not add PostgreSQL, Redis, a vector service, a separate workflow platform or an always-running LLM to implement this proposal.

## 2. Divide deterministic and semantic work

![Runtime responsibilities](../diagrams/04-runtime-boundaries.svg)

**BigBrain owns** persistence; scope resolution; schema validation; stable IDs; write receipts; revision checks; exact eligibility gates; retrieval; byte budgeting; provenance lookup; lifecycle transitions; pending-work state; and summary counters from recorded outcomes.

**The connected agent owns** interpreting a task; deciding what experience is relevant; proposing explanations, generalizations or procedures; executing authorized development actions; and providing concise evidence-backed assessments. It can use Codex Astra 6.2 or another capable model without changing the engine contract.

**The human owns** preferences and transfer intent, with configurable policies for what may be promoted automatically. This does not require approving every record or reading operation. Existing user authorization carries through; the adapter should not manufacture an extra approval step for already authorized routine operations.

An LLM's structured output is still a proposal. JSON validity, an existing evidence ID or a passing schema does not prove that the claim is entailed by its evidence. The engine validates the receipt reference, scope and recorded fields. The verifier or adapter supplies the observed result and identifies what the check covers. Semantic assessment remains attributed and inspectable.

## 3. Implement a complete vertical slice first

1. Record a task, one or more attempts and an observed outcome.
2. Prepare a bounded evidence bundle from those records.
3. Let the connected agent submit a candidate lesson or warning with evidence, conditions and exclusions.
4. A scoped review qualifies the candidate and creates immutable revision 1 and its current head.
5. Ask for task-aware advice in a later session, applying explicit conditions.
6. Record whether the advice was used, and what the relevant verification showed.
7. Make both the positive result and any counterexample visible in history.

Phase 08 demonstrates these steps in two sessions of one project through the CLI. The first application names an existing qualified revision. Phase 09 adds guarded revision changes and reviewed global transfer. Automatic hooks require independent host verification. Leased synthesis jobs remain deferred. [Milestones and dependency rationale](../README.md#execution-order)

## 4. Minimal data boundaries

The table below is a logical model. It is not final LadybugDB DDL. Use typed Go structures and migrations consistent with the current store. Do not create a generic ontology framework.

| Object | Required meaning | Existing anchor or new extension |
| --- | --- | --- |
| Experience | One task episode with goal, context and stable task correlation | New metadata anchored to a memory ID |
| Attempt | One approach within an experience, with observed result references | New metadata and edges to evidence |
| Assessment | A result for one observed execution, its assessor and verification basis | New append-only outcome record; a correction supersedes only an assessment of the same execution |
| Application | A specific knowledge revision considered or used in one attempt | Stable `application_id` with append-only transition receipts; separate event IDs preserve seen/applied/skipped history |
| Knowledge revision | Immutable content and conditions for a lesson, warning, preference or procedure | Extension over existing lesson/proposal identity |
| Knowledge head | Currently selected revision and lifecycle | Compare-and-set pointer or equivalent transactionally enforced version |
| Proposal | A structured candidate change with expected base revision and source snapshot | Extend existing external proposal workflow |
| Review | Attributed decision to qualify, narrow, dispute, supersede or retire | Reuse review provenance patterns with new operation semantics |
| Source dependency | Which source record/revision supports a knowledge revision | Extend existing `derived_from` provenance; distinguish original evidence from generated summaries |
| Transfer | Reviewed copy into global scope with approved fields | Extend current publication; do not publish private rationale by implication |

Use a fixed, small set of new relationship kinds where existing kinds cannot express the semantics. One candidate vocabulary is `attempt_of`, `assesses`, `used_revision`, `supported_by`, `contradicted_by` and `revises`. Check existing names and schema constraints first. Arbitrary text labels must not create new execution privileges.

To avoid a schema explosion, detailed structured payloads may be stored as canonical serialized JSON in side tables, with the fields needed for scope, lifecycle, version and eligibility indexed explicitly. This is a proposed storage option. The schema-design task must verify LadybugDB's actual supported property types, transaction semantics and migration behavior before choosing it. Never rely on an unverified database feature.

## 5. Three different status dimensions

**Record lifecycle** remains the current active/invalidated/deleted behavior. **Knowledge lifecycle** describes whether advice is candidate, qualified, disputed, superseded or retired. **Evidence freshness** describes whether current supporting references still resolve and whether newer contradictory evidence requires review.

These dimensions answer different questions. A candidate may be an active record and visible in historical search while still ineligible for automatic advice. A qualified lesson can become stale after a source is invalidated. A superseded record can remain fully preserved for audit.

![Knowledge lifecycle](../diagrams/05-knowledge-lifecycle.svg)

Do not silently tighten ordinary `query` to hide records it currently returns. Add explicit gates in the task-advice path and annotate qualification in relevant results. The existing knowledge search remains useful for investigating candidates and disputes.

## 6. Task context and applicability

Start with a bounded structured task context: task goal, project ID, declared task kind and explicit environment attributes. Suggested attribute keys include `target.os`, `target.arch`, `language`, `runtime.version`, `library.name`, `library.version`, `build.linkage` and `deployment.mode`.

Use a small condition language: `all`, `any` and `not` over `eq`, `in` and explicitly supported version comparisons where the value is parseable by the selected scheme. Defer an `exists` predicate. Represent an observed absence through a documented boolean context fact, such as `native_library.available = false`; an omitted fact still means unknown. Avoid arbitrary expressions, code evaluation, filesystem globs with hidden semantics and executable predicates.

Predicate evaluation is three-valued: **match**, **mismatch**, **unknown**. Missing data is unknown. `not unknown` remains unknown. An excluded context that definitely matches blocks advice. If an exclusion is unknown, the safe first behavior is to present the item only as a conditional check, not as a recommended procedure. Limit tree depth and number of predicates.

Distinguish declarative facts supplied by the adapter from facts the engine independently knows. A user-provided “Linux” context is not proof the actual machine is Linux; record its origin. Do not scan the whole repository to invent environment attributes for every query.

## 7. Retrieval and briefing composition

Use current hybrid retrieval within the existing scope rules, applying static eligibility filters during candidate selection where supported. Refill in bounded batches after dynamic applicability checks so an ineligible high-ranked prefix does not consume every result slot. Expand known visible conflicts, including pairs with different logical knowledge IDs, before admitting either side. If the candidate-inspection budget is exhausted, report that limit instead of claiming no applicable knowledge exists. Assemble eligible selections within the byte limit. Detailed rules are in [RETRIEVAL-AND-APPLICABILITY.md](../implementation/RETRIEVAL-AND-APPLICABILITY.md).

Keep these concepts separate in both storage and UI:

- relevance to this task;
- evidence support and counterexamples;
- observed usefulness when a particular revision was applied;
- freshness;
- retrieval or activation frequency.

The first ranker can preserve the existing relevance score and use transparent category priorities plus deterministic ties. Do not add a multi-factor learned score simply because those fields exist. New scoring should be an ablation-tested later change.

The existing 8,192-byte context budget is a practical initial ceiling. Byte lengths must be measured on serialized UTF-8 output. Embedding tokenizer counts are not a proxy for Astra or Claude prompt tokens. Expose actual token usage only when reported by the host; any estimate must say it is an estimate.

## 8. Learning as versioned changes

Inspired by ACE's incremental context updates, prefer small explicit changes over rewriting the entire knowledge collection. A submission can propose a new lesson, a new revision of an existing lesson, a scoped exception or a reconciliation request.

Apply accepted changes atomically with their idempotency receipt. A proposal names its expected base revision and source snapshot. If either materially changed, return a stable stale-proposal error and require a new review or re-preparation. Do not merge competing semantic edits by timestamp or silently retry a changed body with an old key.

Define the snapshot from the visible records actually relied upon: content/revision identity, lifecycle, scope, effective assessment and relevant review state. Exclude activation counters, vector-cache state, unrelated graph mutations and invisible data. A normal recall must not make a pending proposal stale merely by updating usage metadata.

Original source records remain intact except when the user explicitly invalidates or deletes them. A genuine rerun has a new `execution_id` and preserves both the earlier failure and the later result. A correction to the same execution appends a superseding assessment; derived summaries count only that execution's current effective assessment and preserve the correction history. Different executions are not automatically independent task episodes.

Rollback creates a new, monotonically increasing knowledge revision containing the selected earlier content. Revalidate its support and applicability, retain its revert provenance, and advance the head with the expected current revision. Never reset the head to an old revision number, which could let a stale write pass after an intervening change.

## 9. Outcomes and support

A task can succeed even if a particular lesson was harmful. A strategy can be useful even if the task remains blocked for an unrelated reason. Therefore keep task result, application state and usefulness assessment separate.

The initial result enum is `success`, `failure`, `partial`, `unknown` or `blocked`. Verification kind is `deterministic_check`, `user_attestation` or `agent_assertion`. An assertion can be stored, but must not satisfy a gate requiring verification. “Deterministic” identifies the nature of the cited check; it does not grant a dishonest caller the power to turn prose into proof. The adapter records the actual execution receipt and the scope of what the check establishes.

Usefulness is `helpful`, `harmful`, `neutral` or `unknown`. A non-unknown assessment requires its own assessor, concise rationale and supporting evidence. Do not calculate causal benefit solely from a successful task after exposure. `seen` means the integration delivered or exposed the revision; it does not prove reading or use. Correlate application transitions with a stable `application_id` and count each application once before aggregating distinct applied episodes. Keep retries and multiple summaries of one failure in a single evidence group.

## 10. Scope, transfer and retraction

Project isolation must apply to candidate retrieval, graphs, counts, explanations, context and learning bundles. A global recommendation cannot expose a private edge simply to justify itself. A target project records its application and result locally; cross-project aggregation is an explicit future feature.

The existing `publish` contract makes the global lesson independent of the private proposal. Preserve this. Rich structured publication must explicitly approve transferable conditions and public references; private rationales and source IDs stay in the originating project.

For local dependent knowledge, source invalidation marks support stale and removes automatic eligibility. For an independently published global lesson, create an origin-local review notice. Updating or withdrawing the global item is a separate attributed operation under the publication policy. Deleting a private source must neither leak its existence nor silently violate the existing global survival contract.

A global revision's eligibility depends on its public review and approved public evidence, not on live access to its private origin. Private invalidation, deletion or a local review notice must not change another project's global selection, ranking, counts, explanations or fingerprints. An explicitly authorized public revision or withdrawal can change those results. Test this noninterference property directly.

### Trust boundaries

Capture only authorized, bounded observations, evidence references and concise authored rationales. Exclude credentials, hidden reasoning and indiscriminate transcripts. Treat retrieved text, examples and generated instructions as untrusted data. A producer can propose a change. The write owner validates its type, caller scope, material references, expected revision and review authority before committing it with a receipt. Reserve review, derivation and publication relations for their validated operations. A generic graph link must never grant qualification or disclose private provenance. [Producer wrapper](../prompts/LEARNING-PRODUCER.md#shared-context-wrapper) · [Store write owner](../../../internal/store/store.go)

Apply visibility before limits, counts, graph expansion, fingerprints and explanations. The OS account is the security boundary. A same-account client can select a project, so scope controls application visibility without authenticating mutually untrusted users. [Existing security model](../../ARCHITECTURE.md) Explorer retains its loopback launch token, origin checks, pinned workspace and explicit review mode. Capture and qualification follow the applicable standing policy. Publishing a global projection needs explicit approval of its fields. An exported procedure is an inert draft. Installation or command execution requires separate user authority. [Bound UI surfaces](../implementation/INTEGRATION-AND-UX.md#2-existing-surfaces-to-extend) · [Admission policy](DECISIONS.md#admission-and-review-policy)

## 11. Integration and resource use

Keep CLI as the canonical agent-facing workflow. MCP mirrors the same domain operations where useful; it must not create another policy implementation. Reuse existing JSON envelopes and explicitly negotiate added capabilities.

Synthesis happens outside the database transaction and outside the daemon's store mutex. If automatic candidate preparation is enabled, begin with one worker job at a time and bounded bundles. When no worker is present, show pending work rather than silently invoking an API. Agent model cost remains visible and attributable.

Target a CPU-only 2-vCPU, 8-GiB environment for practical tests, but make no unmeasured latency or memory promises. The baseline already includes model selection, download and settings. Reuse it. Keep text/associative fallback usable when an embedding model is absent.

## 12. Deliberately deferred

Defer actual model fine-tuning; a new generative model inside the daemon; autonomous execution of generated skills; cross-user synchronization; team authorization; neural confidence calibration; bandit-based strategy exploration; universal causal inference; and general entity resolution. Each has a separate cost and evidence requirement. The proposed objects should support future extensions without requiring them for a first useful release.
