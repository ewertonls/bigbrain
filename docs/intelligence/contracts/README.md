# Proposed contracts and worked example

These JSON files are **design records**. `contract_version: 1` versions the examples independently of BigBrain's protocol `version: 1`. BB-0067 maps record fields to requests, caller correlations and engine-assigned IDs. The implementing tasks deliver the CLI commands. [First-loop wire contract](learning-wire-v1.md) · [Storage decision and fixture checks](../architecture/LEARNING-STORAGE-AND-WIRE.md)

The authoritative design vocabulary is:

| Dimension | Proposed values |
| --- | --- |
| Task or attempt result | `success`, `failure`, `partial`, `unknown`, `blocked` |
| Verification kind | `deterministic_check`, `user_attestation`, `agent_assertion` |
| Application state | `seen`, `applied`, `skipped` |
| Assessed usefulness | `helpful`, `harmful`, `neutral`, `unknown` |
| Knowledge kind | `lesson`, `warning`, `preference`, `procedure` |
| Knowledge lifecycle | `candidate`, `qualified`, `disputed`, `superseded`, `retired` |
| Applicability result | `match`, `mismatch`, `unknown` |

Research notes may use synonyms from the source systems; map them to these terms in implementation. In particular, `failure` plus `deterministic_check` is not a distinct `verified_failure` enum, and `seen` is not `helpful`.

## Files

- [learning-contract.schema.json](schemas/learning-contract.schema.json): JSON Schema for proposed design records, with a tagged union and local definitions.
- [relocatable-package.json](examples/relocatable-package.json): fictional source experience, task result and a narrow learning proposal.
- [target-task.json](examples/target-task.json): fictional later task context with a matching general condition.
- [application-result.json](examples/application-result.json): application of an explicitly identified revision and its separate result.
- [invalid-examples.json](examples/invalid-examples.json): examples that must fail structural validation, with expected explanations.

`relocatable-package.json` and `application-result.json` are arrays of design records. Validate each record against the schema. The invalid examples are negative fixtures, not malformed JSON files.

Local procedure proposals and revisions carry a `procedure` object alongside their statement, evidence and machine-evaluated prerequisites. The object holds up to 12 typed parameters, 1–12 ordered steps, a concrete source example and 1–12 exit checks. Each step declares an action, an expected observation, a stopping condition and a response to failure. Every declared parameter must appear in a step as `{{name}}`. The statement, descriptions, verification recipe and exit checks can reference those same names. The protocol bounds the encoded object at 16 KiB. [Procedure schema](schemas/procedure.schema.json) · [Worked procedure](examples/procedure.json)

To include procedures in an advice request, send `procedure_parameters` as an object, including `{}` when no values are known. A task can supply up to 64 named bindings across procedures. Values are plain strings of up to 512 UTF-8 bytes, booleans or signed 64-bit integers written without a fraction or exponent. Names match exactly. The response reports missing parameters and withholds ready steps on a type or prerequisite mismatch. Steps, examples and exit checks are data for the connected agent. [Wire operations](learning-wire-v1.md)

An explicit preference has its own wire contract. A declaration binds an exact user and topic to one scope and cites the user's statement. Creation sends `expected_revision: 0`. A correction supplies the server-assigned `preference_id` and the current positive ordinal. An explicit `applies_when: null` makes the default unconditional, subject to every listed exception. A missing fact needed to rule out an exception leaves eligibility unknown. The protocol enforces UTF-8 byte limits in addition to the schema's structural checks. [Declaration example](examples/preference-declaration.json) · [Declaration schema](schemas/preference-declaration.schema.json)

Advice requests a preference by adding a `preference` object with `user_id` and `topic`. For the same topic, the caller can supply `current_instruction` and `repository_constraint` for this task. The CLI negotiates `task-preference-advice-v1` for these requests and retains the original advice route when the preference object is absent. Use `preference read` with the family ID and ordinal to retrieve the full declaration and source for any retained revision. [Wire operations](learning-wire-v1.md)

The application fixture starts with an independently reviewed **public** revision. Its `approved_source` represents approved public evidence. Phase 08 applies a **local** revision whose qualification and continued eligibility depend on visible material support. Phase 09 adds the reviewed projection. BB-0067 exercises both boundaries before fixing the storage and wire representation. [Scope and retraction](../architecture/TARGET-ARCHITECTURE.md#10-scope-transfer-and-retraction)

## Semantic checks beyond JSON Schema

The schema cannot verify that an evidence ID exists, that it is visible in a scope, that its source is truthful or that a check really ran. The daemon must verify referential integrity and lifecycle. The host adapter must supply trustworthy execution receipts when available. The reviewer must assess whether the proposed claim is actually supported.

The application example references a separately qualified knowledge ID/revision; it does not claim that merely saving the proposal created qualified knowledge. The synthetic IDs are readable planning identifiers, not a decision to change the repository's actual ID format.

The following domain checks are required in addition to the field-level schema:

- **Execution versus correction:** every actual rerun has a new `execution_id`. `supersedes_assessment_id` can correct or retract only the current effective assessment of the same target and execution. Preserve the failure/pass sequence across genuine reruns; duplicate transport delivery creates no new observation. Different execution IDs do not by themselves establish statistically independent episodes.
- **Application identity:** `application_id` identifies one consideration/use of an exact knowledge revision in an attempt. Each transition has its own event `id`; `previous_event_id` is null initially and otherwise names the expected current event. Validate that identity, scope, attempt and revision remain consistent. Application-target outcomes refer to the stable `application_id`. Derive state once per application, then group support by episode; `seen` plus `applied` is not two uses.
- **Exposure and utility:** `seen` proves only delivery/exposure. Only an actual `applied` event can support a use-related result. Non-unknown utility requires a separate assessor, concise rationale and supporting evidence; success of the containing task alone does not prove helpfulness.
- **Conditions:** missing context is unknown. Observed absence uses an explicitly supplied documented boolean with `eq: false`; `exists` is deferred. A definite exclusion wins over an unknown prerequisite. An empty `excluded_when` list means no recorded exclusions; required applicability must still be valid and non-empty. Recursive conditions need a domain-wide depth and predicate count limit. Reject unsupported keys, types and oversized values. BB-0070 exercises these limits, while BB-0067 fixes the total wire payload cap.
- **Revision and source checks:** a knowledge rollback creates a new monotonically increasing revision with earlier content, revalidated support and revert provenance. Material fingerprints cover relied-upon visible content/revision, lifecycle, scope and effective assessment/review state; usage counters, caches and inaccessible data cannot make a proposal stale.
- **Public independence:** independently published global knowledge relies on its public review and approved public evidence. Private source invalidation or deletion can create a local review notice without changing another project's public selection, ranking, counts, reasons or fingerprints.

Implement these as focused domain validations using the existing transaction and write-receipt patterns. The proposal does not require a general event-sourcing framework or a new multi-user authentication system. Existing user authorization and configured review policy apply without a separate confirmation for each routine record.

## Proposed operation map

| Operation family | Existing foundation | Proposed extension |
| --- | --- | --- |
| Experience capture | `record`, `link`, saved write keys | Task/attempt metadata and result assessment |
| Candidate synthesis | `consolidate` with external proposal | Prepared evidence snapshot and typed conditions |
| Qualification/revision | Provenance and idempotent writes | Review policy and expected base revision |
| Task advice | `query`, `context`, scoped hybrid search | Eligibility, task context, bounded briefing and gaps |
| Application/outcome | Existing graph relationships | Revision-specific application and assessment receipts |
| Transfer | `publish` with explicit review | Approved structured conditions and verification |
| Reconciliation | `reconcile` | Eligibility effects for the new advice path |
| Skill draft | Existing CLI/package infrastructure | Deterministic export from a reviewed procedure revision |

See [MIGRATION-AND-COMPATIBILITY.md](../implementation/MIGRATION-AND-COMPATIBILITY.md) before mapping these designs onto wire requests.
