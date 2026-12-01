# Learning loop implementation

This design reuses the existing record, consolidation, publication, feedback and reconciliation primitives. Its new requirement is a complete path from experience to qualified advice and back to an attributable result. Research rationale is in the [comparative synthesis](../research/SYNTHESIS.md); proposed data shapes are in [contracts/README.md](../contracts/README.md).

[Learning cycle diagram](../diagrams/02-learning-cycle.svg) · [Connected-agent producer templates](../prompts/LEARNING-PRODUCER.md)

## 1. Capture an experience

Start an experience when the adapter has a stable task goal and project. Record only context likely to affect transfer: target environment, constraints, relevant tool versions and the task identity. Do not record a hidden chain of thought. Capture observable actions, concise decision summaries, checks and corrections.

Each attempt records the approach, intended hypothesis or strategy, relevant evidence IDs and its own outcome. A later attempt may reference the earlier one it repairs. Task completion summarizes the episode; it must not erase earlier failures.

Use the caller's existing persistent write-manifest mechanism to retain idempotency keys before a CLI write. Correlate native host events into an experience, but do not assume that host session IDs and task IDs are interchangeable. A session can contain several tasks and a task can span sessions.

If the host only exposes session-end events, save a checkpoint with `unknown` completion unless the agent has explicit task result evidence. Compaction is not task completion. A killed process is not verified failure of every approach in the session.

## 2. Record evidence and result quality

Use one append-only outcome-assessment model containing a target, `execution_id`, result, verification kind, assessor, evidence references and observation time. Use a source receipt from the tool runner where available: exit code, test selection, environment and output digest/reference. Preserve what the check actually establishes.

A zero exit code from a formatter verifies that the formatter ran successfully. It does not verify the feature. A unit test can verify one behavior without proving deployment works. Human acceptance can be useful evidence while remaining distinguishable from a machine check.

For a genuine rerun, allocate a new `execution_id` and preserve the earlier execution's result. A failure followed by a passing rerun is evidence of that sequence, not a correction that erases the failure. Use `supersedes_assessment_id` only to correct or retract an assessment of the same target and execution. Validate that it names the current effective assessment; keep the earlier record in history. Reports use one effective assessment per execution and distinguish a latest result from the full sequence. A replay is not a new execution, and several executions within one task are not automatically independent episodes.

An `evidence_group_id` is a correlation marker for one independent source event or test episode. Producer-generated grouping is imperfect; store it with origin and avoid claiming statistical independence merely because two strings differ. For release evaluation, independent episodes come from the controlled experiment manifest.

## 3. Prepare a synthesis bundle

The engine reads a selected set of experiences and relevant existing lessons into a bounded bundle. Include failed and successful attempts when available, exact evidence references, evidence status, existing candidate IDs/revisions and known visible recorded conflicts. Include the selected project and a snapshot fingerprint.

Build that fingerprint from the visible inputs actually relied upon: content/revision identity, lifecycle, scope, effective outcome assessments and relevant review state. Exclude activation counters, vector-cache state, unrelated graph changes and inaccessible data. Reading or using a source must not invalidate an otherwise unchanged proposal merely by incrementing existing feedback metadata.

Start with an explicit request for a completed or diagnostically useful episode. Later triggers can include a user correction, repeated failure signature or a new contradictory result. Do not continuously resynthesize unchanged records.

Bundle preparation is read-only. It does not qualify a lesson or spend model tokens. Return the bundle to the active agent, which may synthesize within its normal task context. An optional queue can schedule this later, but it must remain visible when no agent is available.

## 4. Request a bounded semantic proposal

The agent should answer four practical questions:

1. What specific behavior or check is supported by the observations?
2. Under which conditions should another task use it?
3. What failed, what remains uncertain, and which alternative explanations survive?
4. What concrete check would verify application in the next task?

A proposal includes original evidence IDs, a concise rationale, applicability and exclusions, knowledge kind, producer descriptor and the source snapshot. A producer descriptor can record agent adapter, model identifier as reported by the host, prompt-template version and generation timestamp. Do not guess a model identity that the host does not expose.

For a revision, include the logical knowledge ID and expected current revision. Supported initial changes should be small: add a candidate, propose a replacement revision, add a contextual exception or nominate a reconciliation pair. Avoid free-form graph mutations and arbitrary Cypher in generated output.

Do not require the synthesis agent to write long explanations. It should produce a short rationale grounded in observable facts. Raw thoughts and speculative narratives add storage and can make a candidate look more authoritative than its evidence.

## 5. Validate a submitted proposal

The daemon performs checks in this order:

1. Validate shape, version, field limits and allowed operation.
2. Resolve scope and verify all referenced records are visible.
3. Check evidence lifecycle, source snapshot and base revision.
4. Check that every cited ID was present in the prepared bundle or explicitly permitted supplemental evidence.
5. Validate condition syntax and procedure structure.
6. Reject duplicate operations or contradictory revision requests within the batch.
7. Persist the candidate and its provenance with its write receipt atomically.

No external generation runs within this transaction. Reference validation is not semantic entailment validation. Return a clear status such as `candidate_saved`; do not return `knowledge_verified` simply because these checks passed.

When evidence changed since preparation, reject with a stable error and a concise list of visible reasons. The caller prepares again and uses a fresh key for a genuinely changed proposal. The current source's write-receipt canonicalization must remain compatible for existing commands.

## 6. Qualify a lesson

Qualification means the item is approved as usable guidance under specified conditions; it does not mean universal truth. In phase 08, the reviewer is a human or an explicitly authorized agent acting under scoped policy. A future automatic verification rule requires evaluation of erroneous promotion and abstention before activation. Record reviewer identity and policy version.

The default first-release policy is assisted qualification. It allows routine evidence recording and candidate drafting without repeated human prompts. Broad auto-qualification, cross-project publication and generated script execution are distinct controls, not consequences of enabling capture.

Qualification checks should require non-empty applicability, valid support under the relevant local or public publication contract, a verification recipe, no known visible recorded unresolved same-context contradiction, and no implicit promotion from usage frequency. Local dependent knowledge needs at least one valid supporting evidence reference. Independent global knowledge relies on its public review and approved public evidence; qualification must not reach back into inaccessible private sources. This checks recorded conflicts rather than proving that no contradiction exists anywhere. A single strong reproducible finding can support a narrow lesson. Ten duplicate summaries cannot support a broad one.

A review can accept, reject, request narrower scope or mark the claim disputed. Rejection preserves the candidate and reason for inspection while excluding it from advice.

## 7. Apply guidance to another task

Task-aware recall is read-only. The adapter separately records whether a returned revision was `seen`, `applied` or `skipped`. `seen` means delivered or exposed through the integration, not proof that the model read or followed it. An application points to the actual task/attempt and the exact knowledge revision. If the agent changes the procedure, record that deviation; do not attribute the outcome to unmodified execution.

Use a stable `application_id` for that consideration/use and a unique `id` for each append-only transition. The first event has `previous_event_id: null`; later transitions name the current event and include a reason. Preserve the task, attempt and knowledge revision across that application. Enforce the expected previous event atomically to reject competing transitions. A real use in another attempt receives a new application ID. An outcome targeting an application references its stable application ID, not the ID of its `seen` event. Direct recording of an observed application can begin with `applied`; it need not fabricate an earlier exposure.

Derive current application state once per stable ID. Aggregate observed support by the documented episode/evidence grouping, not by counting transition rows: `seen` followed by `applied` is one application, and several applications within one task are not automatically independent supporting episodes. Corrections retain history and must explain the attribution change. Do not introduce a generic event-processing framework for these few transitions.

After a relevant check, attach an outcome assessment and, where justified, a usefulness assessment. For `helpful`, `harmful` or `neutral`, require `utility_assessor`, a concise `utility_rationale` and `utility_evidence_ids`; otherwise record `unknown`. A lesson can be applied with an unknown result if the task is interrupted. A failed task may still have a helpful lesson if an unrelated dependency blocked completion; the evidence must make this distinction explicit. Seen or skipped guidance receives no success credit from the task's outcome.

## 8. Revise from outcomes

The first automatic response to a relevant failure is to prepare a review candidate, not to delete or invert the lesson. A candidate revision can narrow an applicability condition, add a prerequisite, alter a procedure step or retire it for a specific version.

Revisions are immutable. The current head advances atomically with an expected revision. Two agents proposing changes to revision 2 cannot both overwrite it. The losing writer receives a conflict and can inspect revision 3 before preparing a new proposal.

A rollback creates revision 4 using selected earlier content; it does not reset the head to revision 2. Retain the revert origin, revalidate current support and applicability, and apply the same review and compare-and-set gates as any revision. This prevents a stale writer expecting revision 2 from becoming valid after a rollback. A copied procedure has a new identity for application attribution even when its text matches an earlier revision.

A prior revision's outcomes remain attached to that revision. The UI may show historical evidence for the logical knowledge item, but must separate evidence that actually tests the new text from evidence inherited only as background.

## 9. Reconciliation behavior

Use the existing `different_contexts`, `disputed` and `supersedes` concepts. In the new advice path:

- different contexts require explicit conditions for selecting each claim;
- disputed claims are withheld from direct recommendations or shown together as unresolved;
- superseded revisions do not appear as current guidance.

Before selecting a candidate, follow its known visible reconciliation links, including links to another logical knowledge ID that lexical/vector retrieval did not return. Apply the same scope boundary to both records and the relation; do not reveal a hidden counterpart or let inaccessible private metadata affect another project's advice. If bounded conflict expansion cannot establish a safe selection, withhold that candidate with a visible limit reason rather than presenting one side as uncontested.

Leave ordinary record invalidation and existing raw-query semantics unchanged. A new relevance rule must not silently mutate the two source memories when a reconciliation is read.

## 10. Optional resumable learning jobs

Introduce this only after the explicit loop works. One job identifies its input snapshot, scope, requested synthesis type and maximum bundle size. Its states are queued, leased, submitted, completed, failed or cancelled. A lease has an expiry and fencing token; a stale worker cannot commit after the job was reclaimed.

Workers are external agents. They request a bundle, generate a proposal outside the daemon and submit it with the lease token, base revisions and a saved idempotency key. Completion is a receipt from the store, not a worker's local message.

On cancellation, preserve committed evidence and accepted proposals. On restart, reclaim expired leases. At-least-once delivery is acceptable with idempotent writes; do not claim exactly-once network execution. Bound retries and show exhausted jobs. Start with one synthesis job concurrently per configured worker and avoid a new queue service.

## 11. Cross-project release

Publish a separately reviewed global projection containing text, applicability, exclusions, verification recipe, kind and an approved public source. Do not serialize a whole private candidate then redact a few known fields; construct the public payload from an allowlist.

The published revision's eligibility and explanation depend only on that public review and approved public support. A later private source invalidation or deletion can create an origin-local review notice, but cannot change another project's public selection, ranking, counts, reasons or fingerprints. A separately authorized public revision or withdrawal is required to change global advice. Test private deletion and invalidation against an unchanged target-project query.

Target-project validation starts independently. Mark a newly imported procedure as transfer-untested in that context until an application produces evidence. A transferable principle can be offered with a target-specific check before any blanket endorsement of its implementation details.

Legacy global lessons lack structured conditions. Keep them searchable, identify them as unqualified for the new recommendation path and provide an explicit enrichment operation. Do not infer missing conditions during a database migration.

## 12. What constitutes completion

The first learning slice is complete when an independent later session can use a qualified lesson, cite its applicable conditions, record a revision-specific result and show a counterexample without breaking current handoffs or retrieval. A new table, a context prompt or a successful synthesis call alone is not sufficient.
