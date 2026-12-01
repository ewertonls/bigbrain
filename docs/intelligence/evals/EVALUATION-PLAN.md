# Evaluation plan: demonstrate improved decisions, preserve trustworthy memory

**Status:** proposed implementation and research protocol, 2026-11-30. No tests or benchmarks in this document have been executed. Numerical budgets and improvement thresholds below are provisional planning targets, not measured BigBrain performance.

**Primary question:** does accumulated, evidence-backed knowledge help the same agent complete new tasks and avoid previously encountered failure modes, while respecting the task's constraints and a bounded context budget?

This evaluation must answer that question separately from whether BigBrain can retrieve a relevant sentence. A reliable retrieval engine is necessary, but successful retrieval alone does not demonstrate better decisions.

## 1. Two distinct forms of validation

### 1.1 Contract and lifecycle validation

These tests establish that storage, scope, publication, revisions, context construction, retries and integration behave correctly. They should be deterministic wherever possible, use a temporary database, and extend the existing appropriate suites. A fabricated or invalidated source must not become verified advice even when an LLM would find it persuasive.

Use [SCENARIOS.json](SCENARIOS.json) as the semantic acceptance catalog. It is a design fixture with `version: 1` and `cases[]`, **not a production CLI, protocol, or store payload**. A scenario ID is stable across task decomposition, so a Kadai task can reference `E12` without depending on a proposed API spelling.

### 1.2 Behavioral evaluation

These experiments measure agent outcomes on held-out work. They require model calls and controlled task environments. Run them after the core invariants work; do not require a large paid experiment for every low-impact refactor.

A behavioral result should include both gains and regressions. A system that avoids one old failure by ignoring the user's language, deployment, or privacy constraints has not succeeded.

## 2. Baseline to preserve

The reviewed implementation and limitations are recorded in [reviewed checkout](../README.md#reviewed-checkout). Re-pin the actual checkout before executing this plan.

For initial comparisons, preserve the existing context envelope: **8,192 UTF-8 bytes total, at most five memories, memory text excerpts up to 1,200 bytes, and source excerpts up to 350 bytes.** These are byte caps, not token caps. Measure the final emitted payload, including separators, labels, source references and receipt-visible content as applicable to the implementation.

The current automatic hook path has a two-second deadline. Its startup/resume/compaction events are not proof of task-intent or task-completion hook support. The portable anticipatory-recall experiment must invoke a supported skill or CLI path after the task is known and before the relevant decision.

An explicit CLI invocation can have different documented timeout behavior; report it separately. Automatic recall should degrade or skip without blocking the underlying task when the daemon or an optional component is unavailable.

## 3. Outcome and event semantics

Use the agreed proposed values consistently:

| Axis | Values | Interpretation |
| --- | --- | --- |
| Task result | `success`, `failure`, `partial`, `unknown`, `blocked` | What happened to the task's goal |
| Verification kind | `deterministic_check`, `user_attestation`, `agent_assertion` | Where the outcome claim came from |
| Application state | `seen`, `applied`, `skipped` | How a particular knowledge revision was used |
| Utility judgment | `helpful`, `harmful`, `neutral`, `unknown` | Whether a particular application was judged useful |

These are separate axes. A lesson can be seen but never applied. A task can succeed while a displayed lesson remains of unknown utility. A procedure can fail at one step before the task succeeds through a different approach. An interrupted session has an unknown result unless evidence later resolves it.

Give every genuine rerun a new `execution_id` and retain the earlier failure or other outcome. `supersedes_assessment_id` is reserved for correcting an assessment of the same `target_kind`, `target_id` and `execution_id`; it must not replace a failed execution with a later successful run. Summaries use one effective assessment per execution while retaining correction history. Different executions of one incident are not automatically independent evidence groups.

An application decision has a stable `application_id` for the attempt and exact knowledge revision. Append state transitions as separate event IDs with `previous_event_id` compare-and-set validation. Concurrent transitions cannot branch the effective history silently. Count the application once; neither transitions nor transport retries create additional successful uses. A `seen` event means exposure through the integration, not proof that the agent read or acted on the item.

The primary controlled benchmark should use deterministic checks for task success. Report user attestations separately for real-world pilots. An agent assertion can be retained as evidence of what the agent reported, but it must not enter the primary verified-success numerator by itself.

Keep the evaluator outside the agent's knowledge channel. Test criteria, hidden fixtures, expected final state, and holdout labels are available to the evaluator; they become outcome evidence only after the evaluated attempt is complete. The agent can know normal acceptance requirements without receiving the hidden answer.

### Result accounting

Record all assigned tasks. For the conservative overall rate, count `failure`, `partial`, `unknown`, and `blocked` as nonsuccesses. Also report a documented evaluable-task rate and a breakdown of why outcomes were missing or blocked. Exclusions must be preregistered and applied identically to all variants; memory-induced blocking is never an infrastructure exclusion.

A flaky external outage can justify a separate infrastructure analysis, but dropping it only from the learned-memory condition would bias the comparison. Save both the original observation and any rerun.

## 4. Comparison variants

| Variant | Available memory | Purpose |
| --- | --- | --- |
| A0: no accumulated memory | Normal task instructions and repository rules only | Establish the unchanged agent's task performance |
| A1: raw experience retrieval | Allowed training episodes/observations, same context cap | Measure benefit from remembering source experience |
| A2: curated knowledge | Human-curated lessons derived only from the same allowed training evidence | Measure whether a strong manually prepared collection already suffices |
| A3: learned lessons | Agent-produced, validated lesson revisions from the training partition | Test the proposed learning loop |
| A4: learned lessons and procedures | A3 plus evaluated procedural revisions, within the same cap | Test added value of distillation after the procedure feature exists |

Do not compare a larger or newer model in A3 against a weaker model in A0. Fix the action model, declared reasoning setting, tool availability, system/task instructions, repository revision, environment, execution timeout, and maximum output/action budget across a matched comparison. Record the synthesis model separately and include its cost.

The context budget is a maximum, not a requirement to add meaningless padding to A0. Record actual context usage for every run. If the learned variant needs extra retry, verification or tool calls, those calls consume its same task budget unless an explicitly separate cost-normalized experiment is being run.

A2 is not a free oracle. Curators may see only the permitted training evidence and development results, never held-out answers. Record curation time and provenance. A3 does not prove superiority simply by beating an intentionally poor or stale A2 collection.

### Focused ablations after the core comparison

Only add an ablation when it resolves a concrete product decision. Useful candidates are applicability filtering on/off, outcome-backed ranking versus usage-only ranking, negative knowledge included/excluded, and lessons versus procedures. Keep all other conditions fixed. Avoid a combinatorial sweep that consumes substantial budget without a decision to inform.

## 5. Data partitions and contamination control

### 5.1 Split by failure mechanism and task family

Renaming a repository or changing a filename does not create an independent test family. Group examples by underlying task template, failure mechanism, source incident and shared patch ancestry. Assign the group to one partition when simple overlap would reveal the answer.

A useful initial suite includes native packaging, configuration precedence, schema changes, concurrent retries, platform differences, and constrained refactoring. These are suggestions for BigBrain's developer audience, not a claim that they represent every future use case.

Include genuine transfer variations: a different library with the same packaging failure mechanism, a changed version where the old warning is inapplicable, a different operating system requiring different commands, and a superficially similar task with incompatible constraints.

### 5.2 Use training, development and frozen held-out partitions

- **Training:** may populate experiences, outcomes and knowledge candidates.
- **Development:** may guide prompt, ranking, schema and default-policy choices. Treat it as consumed development evidence after tuning.
- **Frozen held-out:** no task solution, outcome, source trajectory or tailored lesson may influence memory construction before evaluation.

Where timestamps matter, add a temporal cutoff: knowledge must have existed before the task it is used to answer. A later correction cannot leak backward into the earlier task's frozen briefing.

Run variants from separate database copies with identical allowed starting evidence. Save a manifest of corpus IDs/revisions, model artifact identity, settings, publication state and the time cutoff. Evaluate candidates against the same actual source snapshot, not two mutable branches called `main`.

### 5.3 Audit contamination directly

Before execution, inspect the permitted memory corpus for holdout task IDs, distinctive expected-answer strings, copied solution patches and source paths revealing hidden fixtures. Log the evaluator's data accesses and the context actually provided to the agent. Restrict hidden artifacts to the evaluation harness, without relying on a prompt saying not to read them.

After execution, check whether a learning update occurred before scoring, whether an outcome from one variant was reused by another, and whether the same generated proposal was counted as multiple independent supporting observations.

A contamination finding invalidates the affected comparison. Retain its record, repair the partition or harness, and rerun with clean state; do not merely remove the incriminating context from the report.

## 5A. Recommendation-selection and publication invariants

Before applying candidate limits, filter static qualification such as scope, lifecycle and review eligibility. Then evaluate dynamic applicability and refill from the remaining eligible candidates within a documented scan budget. A valid lesson behind inapplicable high-ranked results must remain discoverable while that budget permits. If scanning stops at the budget, report the conceptual coverage state `INCOMPLETE` with reason `CANDIDATE_BUDGET_EXHAUSTED`, rather than a completed `NO_APPLICABLE` state. The latter maps to reason `NO_APPLICABLE_KNOWLEDGE` and requires exhaustion of the eligible search space without a match. Reconcile final field names with the protocol-design task; these are distinct coverage states, not invented existing APIs. Report coverage and abstention metrics separately for these states so a limited search is not counted as correct knowledge absence. E07 exercises both paths.

An independently reviewed global publication must not depend on the live lifecycle of inaccessible private origin records. Invalidate and delete an origin-private source while holding the public revision, target context and target-visible state fixed. Another project's global advice bytes, ordering, diagnostics, counts and material fingerprints must remain unchanged. Only a separately authorized public revision or withdrawal can change those public-dependent outputs. Compare stable advice content rather than unrelated wall-clock/request telemetry. E10 and E21 cover this noninterference property.

For strategy rollback, create a new monotonic revision C containing the selected earlier A content and explicit revert provenance. Revalidate its support and applicability, then advance the head using compare-and-set against the current revision B. Preserve A/B outcomes without assigning them automatically to C. A stale expected-A writer must remain invalid after rollback; restoring A as the head would create an ABA-style concurrency error. E11 and E12 must check this behavior.

## 6. Frozen and online learning are different experiments

### 6.1 Frozen-memory protocol

1. Gather training experiences using an explicitly bounded collection process.
2. Build the A1/A2/A3/A4 collections using only permitted evidence.
3. Tune on development tasks, then freeze all collections and settings.
4. Run held-out tasks from reset environments, with no memory writes that affect subsequent held-out tasks.
5. Score independently and retain results before optionally ingesting them after the experiment.

This protocol measures whether past experience generalizes to new tasks. It does not measure online adaptation during the test stream.

### 6.2 Online-sequential protocol

1. Begin each run from the same declared initial memory state.
2. Supply the next task in a recorded order.
3. Complete and score it before exposing its outcome to the learning system.
4. Permit the documented learning update and record its cost and resulting revisions.
5. Move to the next task.

Publish the order and report per-position or per-block performance, not only the final cumulative average. Repeat a small set of preregistered task orders when feasible. Reset memory between orders. If order is randomized, retain its seed.

Do not compare the last few tasks of an online learner against the entire no-memory run and call it an overall gain. Include cold-start behavior, failed learning updates, and cumulative cost.

## 7. Metrics and their limits

| Metric | Operational definition | Important limit |
| --- | --- | --- |
| Verified task success | Assigned tasks satisfying all required oracle checks | Keep verification source and missing labels visible |
| Per-constraint pass rate | Pass/fail for each required task constraint | Overall success must not hide privacy, compatibility or scope regressions |
| Known-error recurrence | Eligible opportunities that reproduce a previously learned failure signature | Define eligibility before observing the result |
| Inappropriate advice rate | Emitted advice incompatible with known task conditions | Unknown applicability is a separate category |
| Correct abstention | Cases with insufficient/conflicting evidence that produce an accurate gap or withhold automatic advice | Empty output on every task is not success; report coverage |
| Evidence integrity | Selected claims whose cited IDs/revisions exist and are visible and eligible | Valid references do not prove the natural-language conclusion |
| Transfer success | Verified success in a new project/task family using approved transferable knowledge | Report changed-condition failures and negative transfer |
| Outcome coverage | Attempts with usable, attributable outcomes | Capture more assertions is not equivalent to better verification |
| Total task cost | Model usage, tools, wall time and attributable memory overhead | Include synthesis and verification, not only final answer tokens |
| Learning cost | Collection, synthesis, review and maintenance cost | Report one-time and recurring costs separately |

Knowledge access counts are diagnostics. They are not effectiveness scores. A `helpful` label records a judgment; it is not a causal estimate of improvement. Matched ablations provide stronger evidence for the feature's contribution than individual success anecdotes.

### Cost attribution

Record at least action-model input/output tokens, cached-input accounting when available, synthesis-model usage, verification-model usage if any, local CPU time, peak RSS, wall time, tool calls, retries, and bytes admitted into context. If provider token or monetary accounting is unavailable, mark it unavailable; do not estimate silently.

Report total experiment cost and amortized learning cost per later task under an explicit assumed reuse count. Do not present a break-even figure without stating that reuse count. Human review time belongs in the curated/assisted condition's cost record even if it has no API charge.

## 8. Sample size, uncertainty and decision rules

Begin with the deterministic scenario suite and a small behavioral pilot. A provisional pilot could contain 24–40 held-out task instances across several independent families, with a small number of repeated model runs where nondeterminism matters. This can expose failures and estimate costs; it cannot establish a precise broad productivity gain.

For a release claim, choose the sample size from the pilot's baseline rate, the smallest meaningful improvement, and task-family variation. Use paired comparisons where the task is identical across variants. Report numerator/denominator and confidence intervals; bootstrap by task family or use another method that respects dependence. Multiple retries from one task are not independent tasks.

Suggested provisional decision targets for the core learned-lesson slice:

- All applicable storage, publication, scope, retry and budget invariants pass.
- No critical constraint regression in the controlled acceptance suite.
- The behavioral pilot shows a useful direction of change in known-error recurrence without unacceptable inappropriate advice.
- A larger confirmatory experiment supports any numerical improvement claim made publicly.

If a numerical pilot target is desired, preregister one such as **at least a 20% relative reduction in eligible known-error recurrence with no more than a 2 percentage point reduction in overall verified task success**. These are suggested product decision thresholds, not expected results or statistically established tolerances. A small sample with broad intervals may be inconclusive even when point estimates meet them.

Choose the target before inspecting outcomes. Report all feature-specific regressions, including a loss hidden by an aggregate improvement.

## 9. Local performance and deployment measurements

Use the intended **2-vCPU, 8-GiB RAM, CPU-only** environment as a reproducible deployment profile. Record architecture, OS, filesystem, disk type, Go/native-library versions, memory limit, CPU quota, corpus size, model revision, vector dimensions, and configuration. A VM allocation alone does not establish reproducible hardware performance.

Separate these states:

1. Daemon stopped, no derived indexes loaded.
2. Daemon running, derived cache available on disk but not yet warm.
3. Warm daemon and warm selected scope/model.
4. Required model absent or unusable, with documented fallback.
5. Evidence/model change causing invalidation or rebuild.

Use at least small and growth corpora, for example 1,000 and 10,000 memories initially. These are workload suggestions. Scale only when a concrete operating need or measured limit requires it.

| Measure | Provisional initial target | Classification |
| --- | --- | --- |
| Emitted packet | Respect the 8,192-byte comparison envelope and valid UTF-8 | Hard contract for the initial comparison |
| Automatic-hook handling | Complete, skip or degrade within the existing two-second deadline | Existing integration constraint to preserve |
| Warm task briefing at 10,000 records | p95 at or below 500 ms excluding external model generation | Unverified planning target; measure first |
| Resident memory | Aim to keep BigBrain plus its local embedding/index working set below 4 GiB in the pilot profile | Unverified planning target; account for Ladybug configuration |
| Cold startup and rebuild | Report full wall time and peak resource use separately; define a gate after baseline measurement | No claimed target or result yet |
| Foreground operation during synthesis | Ordinary bounded reads remain responsive; no external inference holds the write lock | Architectural contract |

For meaningful percentiles, use repeated queries across representative intents, report sample count, and keep cold runs separate. Do not warm an index implicitly and label the following query cold. Do not omit slow fallback or rebuild operations from the only published latency chart.

Use local temporary fixtures for engine performance. Any external LLM involvement belongs to the agent/synthesis measurements and must not be described as offline local inference.

## 10. Scenario map and implementation staging

The 24 JSON cases are requirements scenarios. Implement focused test cases around them rather than a separate test framework that mirrors every field in this package.

| Area | Scenario IDs | Intended stage |
| --- | --- | --- |
| Core learning semantics | E01–E04, E19 | Phase 08 capture, application, evidence and conservative qualification. |
| Counterexample and supersession | E05 | Phase 08 withholds conflicting direct guidance. Phase 09 reviews the changed context and advances the revision. |
| Recall and byte accounting | E06–E07 | Phase 08, including explicit gaps and incomplete coverage. |
| Triggers and resource use | E08 | Phase 08 proves fallback and explicit intent delivery. Phase 11 measures host deadlines and resources. Exercise a leased worker only if its deferred track opens. |
| Eligibility and stale support | E23 | Phase 08 checks eligibility on read. Phase 09 exercises proactive local staleness and cache invalidation. |
| Cross-project publication/isolation | E09–E10 | Structured transfer slice |
| Strategy versioning/concurrency | E11–E12 | Versioned strategy slice |
| Preference handling | E13–E14 | Explicit preferences first; inferred candidates later |
| Reconciliation and deduplication | E15–E16 | Explicit reviews first; candidate discovery later |
| Skill export | E17 | After evaluated strategies |
| Composed procedures | E18 | Deferred; do not block the core release |
| Migration, deletion and transaction recovery | E20–E22 | Gate each relevant schema/operation change |
| Experiment validity | E24 | Gate every reported behavioral comparison |

Property-style variations can enrich E07 (UTF-8 boundaries), E12 (write interleavings), E20 (old optional fields) and E22 (crash points). Use them where they exercise a real invariant, not merely to increase test count.

## 11. What to produce when the evaluation is run

The implementing agent should produce a compact evidence bundle with:

- Actual repository SHA and changed task/feature IDs.
- Scenario coverage: passed, failed, deferred, not run, with reasons.
- Environment/model settings and exact memory snapshot identifiers.
- Partition manifests, contamination checks, seeds and task orders.
- Per-task, per-constraint outcomes with verification kind and source references.
- Context receipts and selected knowledge revisions.
- Full cost and cold/warm resource accounting.
- Aggregate comparisons, uncertainty, failures and limits of the claims.

Keep original unsuccessful attempts and failed evaluations. A rerun is another record, not a replacement for unfavorable evidence. Do not declare the intelligence layer complete solely because migrations pass or a demonstration looks convincing; the release decision needs both reliable contracts and observed benefit on an appropriately separated task set.

The [comparative synthesis](../research/SYNTHESIS.md) explains how the studies selected their metrics and where their results diverged. The [source ledger](../research/SOURCES.json) preserves the original paper versions, inspected repositories and limits of the five research studies. The scenarios and thresholds above are BigBrain proposals.

## Deterministic fixture gate (BB-0068)

Build the CLI with `make build`. With the same CGO flags as the Makefile, compile `./tests/acceptance`, then run the following from the repository root with fresh report directory names.

```sh
CGO_CFLAGS="-I$PWD/lib-ladybug" CGO_LDFLAGS="-L$PWD/lib-ladybug" \
  go build -tags system_ladybug -ldflags "-r '$PWD/lib-ladybug'" -o build/acceptance ./tests/acceptance
build/acceptance --learning-fixtures build/bigbrain tests/learning-fixtures build/clean
build/acceptance --learning-fixtures build/bigbrain tests/learning-fixtures build/rejected --inject-oracle
```

The second command using the harness exits 1 after recording contamination. Both runs keep their manifest. The tool-free adapter receives only the public task, linkage and retrieved training rows. Evaluator-only labels and signatures stay in the harness. Fixture tests cover cross-partition ancestry, cutoff, missing evidence, repeated support and incompatible linkage. The two protocols start with identical copies of a checkpointed database. The sequential dry run records the synthetic result only after persisting its score. These fixtures exercise the evaluation machinery. The held-out behavioral comparison in BB-0096 requires independent coding tasks and a separate protected oracle.

[Observed clean run](evidence/BB-0068-clean.json) · [Rejected contamination control](evidence/BB-0068-rejected.json)
