# Architecture decisions and open checks

D01–D15 record the rationale for the target architecture. The table gives the implementation defaults and the evidence needed to revisit them. The open checks below belong to named tasks. Versioned research findings and the original source audit are historical evidence. [Native task map](../README.md#task-map) · [Historical baseline](CURRENT-BASELINE.md)

| ID | Decision | Why | Revisit when |
| --- | --- | --- | --- |
| D01 | Preserve Go, LadybugDB and one CLI/daemon executable | Matches the existing architecture and user's direction | A concrete native-library failure blocks a supported target |
| D02 | Connected agents perform synthesis | Keeps installation and runtime small; avoids managing another model | A measured offline use case justifies an optional local generator |
| D03 | Store experiences and outcome receipts before adaptive scoring | Learning needs attributable results | Initial result coverage is established |
| D04 | Preserve existing `feedback` semantics | Usage is not equivalent to success; migration cannot invent results | A future version explicitly deprecates it with a migration plan |
| D05 | Add a task-advice path instead of changing raw query semantics | Historical inspection and qualified advice serve different needs | Evidence supports convergence without breaking clients |
| D06 | Conditions are structured and three-valued; observed absence uses an explicit boolean fact | Missing context remains unknown, including under negation | A richer predicate is required by a concrete task family |
| D07 | Preserve records; advance knowledge revisions monotonically, including rollback | Enables correction and exact attribution without making stale writes valid again | Storage measurements justify compaction without losing required history |
| D08 | Automatic capture/proposals can be configured; promotion obeys policy | Avoids both noisy manual administration and unreviewed generalization | Paired evals support broader local automatic qualification |
| D09 | Global publication is an explicit reviewed projection | Protects project boundaries and existing publication semantics | User explicitly requests a broader sharing model |
| D10 | Export skill drafts without an execution engine | Delivers reusable procedures without expanding runtime authority | Users request supported host installation or execution |
| D11 | Separate correctness, relevance, use and utility | Prevents feedback loops that amplify popular mistakes | A calibrated model demonstrably improves a defined metric |
| D12 | Evaluate matched budgets and negative transfer | Raw recall metrics cannot prove useful adaptation | Every release still needs this check |
| D13 | Render context by a byte ceiling; expose token measures separately | Current engine caps UTF-8 bytes; different host tokenizers differ | A host provides a verified exact tokenizer/count contract |
| D14 | Use task-family and temporal holdouts | Prevents measuring recall of the answer as generalization | Every evaluation update |
| D15 | Preserve existing model settings and fallbacks | Model management is already implemented at the baseline | A specific missing capability is verified |

## Implementation decisions that need source-backed spikes

### Storage representation

BB-0067 selected typed identity, scope, head and material support, with bounded canonical JSON for descriptive fields. A disposable v8 database verified rollback, replay, one-winner revision updates, scoped support and independent public copies. [Decision, object map and reproduction](LEARNING-STORAGE-AND-WIRE.md)

### Protocol evolution

The daemon and MCP reject unknown request fields. Successful daemon responses tolerate added fields. BB-0067 specifies read and write capability lists on status, distinct operation names and a 65,536-byte learning request ceiling. BB-0069 implements negotiation and verifies the old/new client pairs. [First-loop wire contract](../contracts/learning-wire-v1.md) · [Compatibility rules](../implementation/MIGRATION-AND-COMPATIBILITY.md#2-capability-handshake-before-new-operations)

### Host hooks

The local Codex and Claude plugins preserve SessionStart, PreCompact and Stop. Their authorized UserPromptSubmit hook uses the host's turn or prompt ID and an explicit structured task or verified-result reference. The native selector and evidence bundle determine what reaches the next turn. The explicit skill and CLI remain available after a skipped delivery. The tested builds, trust modes and first model inputs for the original adapter are recorded in the [BB-0088 host evidence](../evals/evidence/BB-0088-hosts.md).

### Admission and review policy

Use an initial policy with automatic evidence capture only when configured, candidate drafting by a connected producer, and assisted qualification by an authorized scoped reviewer. A future deterministic promotion rule requires evidence of appropriate error and abstention rates plus explicit policy. The first loop has no worker prerequisite. Ordinary capture, reads and draft creation do not need interactive approval. Global transfer retains its existing explicit review boundary.

Honor standing authorization already granted by the user. Reviewer IDs and policy records describe attributable workflow decisions within the current local trust model; they do not create a new authentication or multi-user authorization system. Qualification checks known, visible, recorded conflicts, not an impossible proof that no contradiction exists anywhere.

### Identity, revisions and snapshots

Keep one outcome model with an `execution_id`: a rerun is a new execution, while correcting the same execution supersedes its prior assessment. Give one application a stable `application_id` and each transition its own event ID. Compute effective state and episode summaries without counting transport replays or transitions as new independent support. These are small domain-specific records, not a general event-sourcing framework.

Rollback copies selected earlier content into a new revision, revalidates support and applicability, and advances the head with a compare-and-set check. Material proposal fingerprints include only relied-upon visible content, revisions, lifecycle, scope and effective assessment/review state. Exclude activation counts, caches, unrelated changes and inaccessible records.

### Independent public knowledge

An independently published global revision uses its public review and approved public evidence for eligibility. Private source invalidation creates an origin-local review notice; it does not alter another project's selection or explanations until a separate authorized public update occurs. Test this at the retrieval, counts and fingerprint boundaries as well as in displayed text.

### Performance envelope

Measure cold and warm retrieval separately, and measure synthesis costs outside the engine. Define a small supported corpus before making a latency target a release gate. Test candidate and payload limits as deterministic invariants even when performance targets remain provisional.

## Questions Codex can answer without user interruption

Use the existing Go packages, envelope and key types where their behavior fits the required contract. Record storage and wire decisions with the real-binding spike and keep the native IDs and prerequisites in the [task map](../README.md#task-map).

## Questions requiring a real product decision if encountered

Ask only if implementation would add a required external service, replace LadybugDB, enable execution of generated commands, share private project data across users, or make an irreversible migration that cannot preserve the established contract. First provide the concrete technical options and evidence. None of these changes is part of the initial plan.
