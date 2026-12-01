# Feature contracts

All behavior below is proposed unless marked as an existing foundation in the [reviewed checkout](../README.md#reviewed-checkout). The IDs are planning references, not production APIs or Kadai IDs.

## F01 Experience learning

**User outcome:** the next task benefits from what was attempted and verified in earlier work.

An experience groups a task goal, relevant environment, attempts, observed results and source references. Capture an explicit task checkpoint rather than every command output by default. Record failed, successful, partial and unknown outcomes. Preserve multiple attempts so that the final successful patch does not erase the unsuccessful approach that motivated it.

The existing generic memory record is the evidence substrate. Add typed experience metadata and result receipts. A genuine rerun records a new execution; correcting an incorrectly recorded result supersedes only the assessment of that same execution. The connected agent can propose a lesson from evidence; the store validates reference visibility and lifecycle, but does not claim to prove the prose logically follows from it.

**Accept when:** two sessions can reconstruct the same experience and its original verification; duplicate delivery does not create duplicate support; an interrupted task has unknown outcome; an unverified “fixed it” sentence cannot count as a verified pass. **Dependencies:** provenance, migrations, outcome model. **First cut:** one-project manual or assisted capture. **Later:** native hook adapters for task completion.

## F02 Negative knowledge

**User outcome:** the agent is warned about a known failure path under the conditions where it failed.

Represent a failed approach together with trigger conditions, observed symptom, attempted mitigation, excluded conditions and verification method. A failure may reflect a version, environment, prerequisite or transient outage. It does not establish a universal prohibition.

Use qualified statements such as “this package failed relocation on this target when the native library was absent” rather than “never use CGO.” A suggested causal explanation is stored as a hypothesis unless a diagnostic test supports it. An application failure can contradict a strategy even if the overall task later succeeds by another route.

**Accept when:** a matching case receives a warning; a counterexample preserves both contexts; a fixed upstream version can narrow or supersede the warning; missing environment data produces an uncertainty flag rather than a false match. **Dependencies:** F01 and task applicability. **First cut:** explicit warnings attached to reviewed lessons.

## F03 Anticipatory recall

**User outcome:** useful experience arrives before the agent commits to a known problematic approach.

The trigger is a declared task intent or a specific checkpoint before a consequential implementation choice. `SessionStart` alone cannot know a task that has not been asked yet. Use the existing recall skill to request a briefing after the task is understood, and add richer hooks only where the actual host exposes supported events.

Combine the declared goal with scoped, explicit context facts such as target OS, runtime version, package layout and relevant repository rules. Resolve eligibility before final ranking, using bounded candidate refill when higher-ranked records are ineligible. Return a byte-bounded briefing with lessons, hazards, procedures, unresolved conflicts and source IDs. Do not wait for a background synthesis job to serve recall.

**Accept when:** the briefing arrives before the relevant decision, is deterministic for a fixed snapshot, respects the byte budget and explains matches; no matches yields an explicit empty result within the searched scope; exhausted candidate budgets are reported separately from no-match results; a timeout allows the underlying agent to continue. **Dependencies:** F01/F02, structured lesson conditions. **First cut:** phase 08 explicit skill or CLI call after intent. Phase 11 BB-0088 verifies opt-in automatic triggers on each host.

## F04 Cross-project learning

**User outcome:** a general lesson learned in one project can help another without moving private context with it.

Reuse the reviewed publication boundary. The origin keeps its raw experience and private rationale. The global record contains only reviewed text, a public source/reference, approved applicability and a transferable verification recipe. A target project owns its own application and outcome records. Its failures must not silently rewrite the global lesson or another project's ranking.

The current implementation does not publish the proposal's structured `applies_when`. Extend the publication payload explicitly; do not assume the field already travels. Treat older lessons as unqualified until enriched, while preserving ordinary historical search.

**Accept when:** a fresh target project uses the lesson with target-specific checks; private paths/IDs/counters remain absent; a missing target prerequisite is not guessed; private invalidation or deletion preserves independent global publication and cannot change another project's public selection, ranking, explanations or fingerprints. **Dependencies:** structured publications, F03 and provenance policy. **First cut:** reviewed transfers within the same local user's database.

## F05 Adaptive strategies

**User outcome:** procedures improve or narrow as their actual results accumulate.

Store an ordered procedure, prerequisites, exit criteria, known hazards and revision. Each application refers to the exact revision it used. Subsequent edits create a new revision; outcomes from an old revision must not automatically become evidence that the new one works.

The first adaptation policy should be simple and observable: a counterexample opens a review candidate; a reviewer can narrow conditions, revise a step, deprecate or supersede. Do not implement reinforcement learning, exploration bandits or a synthetic success reward before enough validated usage exists.

**Accept when:** version A and B have separate result summaries; stale writes fail with a revision conflict; a rollback creates a new monotonic revision using earlier content after rechecking support and applicability; a repeatedly retrieved but unused strategy gets no success credit. **Dependencies:** F01–F03 and revisions. **First cut:** versioned strategies and assisted review.

## F06 User modeling

**User outcome:** the agent honors established preferences without forcing the user to repeat them.

Distinguish an explicit declaration from an inferred pattern. Scope it to the person and relevant project or domain. Store supporting references, exceptions and supersession. Current task instructions and project constraints outrank remembered defaults. A preference is about the user's choice; it is not evidence of technical superiority.

Suggested first-class fields are preference topic, value, applicability, origin kind, review status and revision. Avoid personality inference and sensitive profiling. Inferred defaults can be surfaced for correction without generating frequent approval prompts; promotion follows the user's configured policy.

**Accept when:** “prefer Go” does not override a request to edit an existing Rust project; a project-level default beats an incompatible global default; a user correction updates the active preference and retains history. **Dependencies:** scope and lifecycle. **First cut:** phase 10 explicit preferences. BB-0089 defers inferred candidates until explicit preferences, evidence and product demand exist.

## F07 Knowledge reconciliation

**User outcome:** contradictory guidance is explained and resolved in context instead of arbitrarily selecting one assertion.

Reuse existing reconciliation records and outcomes. Add a task-time applicability effect for the new knowledge path. Current `reconcile` does not automatically invalidate the two source memories; preserve that behavior for ordinary query/history.

Classify a conflict as different contexts, unresolved dispute or supersession with a named side. New synthesis must retain both evidence sets. A semantically similar statement with a changed number or negation cannot be merged by cosine similarity alone.

**Accept when:** different-context claims can both remain active with disjoint conditions; known visible conflict edges are checked even when the claims have different logical IDs; unresolved disputes are shown together or withheld from automatic advice; superseded knowledge stays in history but is not selected for new recommendations. **Dependencies:** existing reconciliation, typed eligibility. **First cut:** explicitly supplied conflict pairs; automatic pair discovery later.

## F08 Skill distillation

**User outcome:** repeated successful procedures can become reusable instructions that another agent can inspect and apply.

Export a versioned skill draft with scope, trigger conditions, steps, verification, hazards and provenance. A valid export may remain an ordinary Markdown package if a host's Agent Skills format cannot express needed metadata. Rendering the draft is a local reversible operation; installation or execution is a separate host action under existing authorization.

The first export contains instructions and placeholders, not executable scripts generated from arbitrary tool output. Redact private project paths from portable variants. Distillation must not convert one accidental successful trajectory into a universal workflow.

**Accept when:** the artifact identifies the exact strategy revision, retains constraints and evidence links, contains no private source content in a shared export, and can be regenerated deterministically. **Dependencies:** F05, F04 for portable exports, evaluation. **First cut:** export-only drafts. **Later:** host-specific installation adapters if requested.

## F09 Uncertainty and knowledge gaps

**User outcome:** the agent can see what is unverified before trusting a learned recommendation.

Use operational uncertainty: missing context, unsupported claim, stale evidence, unresolved conflict, untested transfer and unavailable verification. Provide specific next checks. This is not a claim that the engine has human-like self-awareness.

Keep relevance, evidence support, observed utility, freshness and usage separate. An embedding similarity score measures retrieval affinity. A confidence value written by an agent records that agent's judgment. Neither is a calibrated probability of correctness.

**Accept when:** no fabricated evidence is returned, unknown is a stable result state, conflicts are not hidden by context truncation, and insufficient data prevents automatic promotion. **Dependencies:** all other features expose their own uncertainty. **First cut:** reason codes and missing-condition reporting in F03.

## Priority and dependency summary

| Feature | Initial delivery | Expanded delivery | Main success signal |
| --- | --- | --- | --- |
| F01 | Core vertical slice | Capture adapters | Attributable outcome coverage |
| F02 | Core vertical slice | Counterexample-driven narrowing | Fewer repeated known failure paths |
| F03 | Core vertical slice | Supported intent hooks | Relevant guidance before action |
| F04 | Next release slice | Broader transfer evaluation | Target-project benefit without leakage |
| F05 | Next release slice | Validated adaptation policies | Better revision outcomes without regressions |
| F06 | Explicit declarations in phase 10 | Inferred candidates deferred (BB-0089) | Fewer repeated preference corrections |
| F07 | Explicit pairs early | Automatic candidate detection later | Lower contradictory-guidance rate |
| F08 | After procedure evidence exists | Optional adapters | Reusable verified procedure drafts |
| F09 | Core vertical slice | Calibrated models only if justified | Correct abstention and useful next checks |

See the [native task map](../README.md#task-map) and the [evaluation protocol](../evals/EVALUATION-PLAN.md). Numeric improvement targets there are proposed acceptance targets, never reported BigBrain results.
