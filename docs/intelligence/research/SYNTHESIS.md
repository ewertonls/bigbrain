# Research synthesis: a defensible learning loop for BigBrain

**Historical comparative synthesis, 2026-11-30.** The five studies and the recommendations below explain the original design. The [architecture decisions](../architecture/DECISIONS.md) and [Kadai execution order](../README.md#execution-order) incorporate the later source reconciliation.

**Decision:** build an outcome-aware guidance loop on the existing local engine. The first milestone is a later task receiving applicable, evidence-backed guidance before repeating an earlier failure, followed by a record of what actually happened.

This is an original product and engineering synthesis. The five research notes contain the primary-source details, pinned versions and qualified benchmark results. This document selects ideas for BigBrain; it does not claim that combining those ideas reproduces the papers or guarantees improvement.

## 1. How the five works inform different decisions

| Work | Mechanism to study | Proposed BigBrain artifact | Most relevant capabilities | Main adoption constraint |
| --- | --- | --- | --- | --- |
| [ExpeL](EXPEL.md) | Comparing experiences to derive reusable insights | Attempts, outcome evidence and qualified lesson proposals | F01, F02, F04 | A successful alternative does not prove a single cause. |
| [ACE](ACE.md) | Incremental playbook updates | Small validated changes to identified knowledge revisions | F05, F07, F09 | Model feedback and popularity are not empirical correctness. |
| [MemP](MEMP.md) | Building, retrieving and updating procedures | Procedure applications with outcome attribution | F01, F05, F08 | Fast completion can still violate a hard requirement. |
| [Agent Workflow Memory](AGENT-WORKFLOW-MEMORY.md) | Inducing reusable subroutines | Parameterized procedures with checkpoints | F03, F05, F08 | Parameters must not erase essential environmental assumptions. |
| [Hindsight](HINDSIGHT.md) | Retention, recall and reflection | Evidence-dependent derived knowledge and uncertainty | F06, F07, F09 | A linked source is not a proof of the derived assertion. |

Primary support is recorded in each linked note: EXPEL-01/02/04, ACE-02/04/05, MEMP-01/03, AWM-01/03/04, and HS-01/02/03/07. The artifact choices and adoption constraints in the table are our recommendations.

The works are complementary design references, not interchangeable modules. Recreating five frameworks inside BigBrain would add overlapping storage, inference and lifecycle machinery. Select their useful mechanisms and implement one coherent set of state transitions.

## 2. What the research does and does not settle

The evidence supports investigating external experience as a way to influence later behavior. It does not establish that a graph automatically reasons, that a stronger embedding model validates a claim, or that every new memory improves performance. It also does not settle the correct product review policy, data schema, release gates, or context budget for BigBrain.

The detailed notes document important counterexamples and measurement limits: ExpeL's token overhead, MemP's constraint regression, AWM's metric distinctions, ACE's difference between adaptation and serving costs, and Hindsight's reporting limitations. Do not aggregate their headline percentages into one expected BigBrain uplift. Their environments, models, baselines, metrics and feedback sources differ.

Three claims need independent BigBrain evidence:

1. **Task benefit:** an accumulated lesson changes a later decision in a useful way.
2. **Transfer:** the benefit survives a relevant change of task, project, environment, or consumer model.
3. **Net value:** the benefit outweighs capture, synthesis, context and review overhead.

These claims should remain separate. A system can retrieve accurately without improving a task, or improve a task while making it more expensive.

## 3. The existing source changes the implementation plan

Use [CURRENT-BASELINE.md](../architecture/CURRENT-BASELINE.md) as the implementation map. The reviewed source is `4baf1c02472d497e6cd87ef82991387d99bb06f3`; the planning and implementation agents must re-check their actual checkout.

| Existing behavior | Consequence for the new layer |
| --- | --- |
| `feedback` increases use-related priority and activation | Add outcome/application records; do not migrate old uses into successes. |
| Native `consolidate` is extractive; external producers can supply proposals | Use connected agents for semantic synthesis while retaining local validation. |
| `publish` creates a narrow independent global record and omits structured applicability | Extend the reviewed public payload explicitly; preserve private provenance boundaries. |
| `reconcile` records a review without changing source lifecycles | Add a recommendation policy that interprets relevant reviews without changing ordinary history/query semantics. |
| Active proposals can appear in general retrieval | Give task guidance its own qualification gate; active is not equivalent to approved advice. |
| Context assembly already has byte bounds and receipts | Reuse the bounded delivery concept, preserving the distinction between returned receipt data and an explicit persisted event. |
| Model directory, inheritance and cutoff work already exists | Reconcile existing tasks instead of recreating an embeddings roadmap. |

These are source-backed baseline findings, not new discoveries by the research papers. Follow the linked baseline for code references and limitations.

## 4. Build the smallest complete vertical loop

### Step 1: capture an experience and an assessment

Capture a bounded task checkpoint: goal, constraints, environment, attempts, observations and an outcome assessment. Keep verified, reported, partial, blocked and unknown information distinguishable. Multiple records from the same incident retain a shared identity so they cannot masquerade as independent corroboration.

An experience must remain useful before any model has summarized it. The engine should never require a synthesis provider just to record or retrieve evidence.

### Step 2: produce a qualified lesson

A connected agent proposes a narrow lesson or hazard. It cites source attempts, states applicability and exclusions, and labels unsupported causal explanations as hypotheses. Structural validation checks visibility, identity, lifecycle, limits and expected revisions. It does not prove the natural-language conclusion.

The lesson becomes eligible under an explicit review policy. The first slice should support a straightforward reviewed path, not depend on an autonomous judge whose reliability has not been measured.

### Step 3: deliver pre-task guidance

After the agent understands the current request, it supplies task intent and relevant context facts. BigBrain discovers candidate lessons with its existing search stack, then checks qualification, applicability and conflicts before final ranking and truncation.

Unknown conditions are not matching wildcards. A result can be applicable, inapplicable, or missing required context. Provide concise missing-condition information instead of inventing a fit. If no reliable guidance exists, return an empty or uncertain briefing and let normal work proceed.

### Step 4: record an application

The consuming agent explicitly records whether it applied a specific lesson revision. Packet inclusion and application are different events. The engine can return a deterministic packet identity from a read operation without implicitly creating success credit or mutating the knowledge graph.

Application records carry project-local context. A target project must not expose the source project's private evidence or modify another project's utility merely by using a global lesson.

### Step 5: attach an observed outcome

Record the check performed, its source, its result and what it establishes. An overall successful task is not automatic proof that every included lesson helped. An unrelated failure is not automatic proof that the guidance was harmful.

The complete loop is demonstrated only when the same lesson lineage can be followed from evidence to qualified guidance to application to result. A graph view helps inspect that lineage; the user should experience its benefit through better guidance first.

## 5. Add evolution after the loop is observable

The first slice needs stable identities and references sufficient to attribute applications. Broader adaptive revision and delta machinery comes next, once outcomes exist to drive meaningful changes.

### Incremental changes

Represent candidate changes to a known base revision. A single transaction commits accepted changes and their receipt. Synthesis happens outside database locks. Stale proposals produce a conflict or require re-evaluation; they cannot silently overwrite newer accepted knowledge.

Keep source evidence separate from the current interpretation. A correction can narrow an applicability condition, replace a step, preserve a local exception, or retire a recommendation. It must not rewrite the historical attempt or silently erase the counterexample.

### Local conflicts and global publication

Use current scope semantics deliberately. A project-local conflict can make advice disputed in that project without globally invalidating it. A global publication contains the exact reviewed fields intended for other projects, including newly structured conditions. Legacy publications with unknown conditions stay unknown.

Preserve the established independence of a reviewed global lesson from its private origin. Deleting private evidence does not automatically delete the published record. A private review-needed notice, a reviewed global revision and a deliberate global withdrawal are different operations.

### Procedures and skill drafts

Once experience and lesson use are measured, add bounded procedures with preconditions, ordered steps, expected observations and validation. Record the exact procedure revision used. A fixed workflow that ignores a changed environment can be worse than no guidance.

Skill distillation follows this foundation. Export a reviewable draft from a supported procedure. Keep export separate from installation and execution; do not turn arbitrary recorded commands into executable automation.

## 6. Decisions to adopt, adapt, or defer

| Idea | Decision | Reason for BigBrain |
| --- | --- | --- |
| Preserve unsuccessful and successful attempts | Adopt now | Enables useful comparison and prevents loss of failure knowledge. |
| Independent outcome assessments | Adopt now | Makes learning claims inspectable. |
| Explicit applicability and exclusions | Adopt now | Prevents a relevant-looking memory from becoming wrong-context advice. |
| Read-only, bounded task guidance | Adopt now | Fits existing retrieval and predictable agent latency. |
| Separate use, relevance, confidence and utility | Adopt now | Prevents misleading reinforcement and migration assumptions. |
| Incremental, revision-aware proposals | Add after the first loop | Supports correction without whole-store rewriting. |
| Automatic synthesis | Add bounded opt-in triggers | First measure useful output and overhead; support a pending state. |
| Generalization across projects | Add through reviewed publication | Existing visibility boundaries should remain intact. |
| Explicit user preferences | Add within the same model | Helpful defaults need precedence and correction, not personality inference. |
| Semantic contradiction/dedup discovery | Candidate discovery later | Similarity is insufficient to adjudicate meaning. |
| Adaptive ranking from outcomes | Defer until attributable data exists | Avoid rewarding popularity or confounded results. |
| Procedures and skill drafts | Later slice | Need reliable provenance, applicability and revision handling. |
| Autonomous macro execution or workflow orchestration | Defer | Adds a different execution and verification problem. |
| Internal LLM daemon, new vector service or framework rewrite | Reject for this plan | Not needed for the requested local architecture. |
| Fine-tuning model weights | Separate future decision | The proposed behavior is external adaptation, not weight training. |

## 7. Cover all nine capabilities without nine subsystems

| Feature | Earliest useful behavior | Later extension |
| --- | --- | --- |
| F01 Experience learning | Experience plus assessed outcome | Supported capture adapters |
| F02 Negative knowledge | Qualified warning linked to a failed attempt | Evidence-backed narrowing of failure conditions |
| F03 Anticipatory recall | Intent-based guidance before a decision | Supported host checkpoints |
| F04 Cross-project learning | Reviewed applicable lesson transfer | Controlled transfer evaluation and broader publication |
| F05 Adaptive strategies | Review candidate from a counterexample | Versioned procedures and measured revision selection |
| F06 User modeling | Explicit scoped preference | Reviewable inferred preference candidate |
| F07 Knowledge reconciliation | Interpret explicit relevant conflicts | Automatic conflict-pair discovery |
| F08 Skill distillation | Deferred until procedures are supported | Deterministic export-only drafts |
| F09 Uncertainty and knowledge gaps | Missing conditions, unsupported claims and disputed status | Calibrated estimates only if justified by data |

The canonical behavioral definitions are in [FEATURES.md](../product/FEATURES.md). These features share experience, evidence, knowledge, applicability, application and outcome objects. Avoid separate stores or one autonomous agent service per feature.

## 8. A practical evaluation ladder

**Contract validation:** verify retries, lifecycle, scope, migrations, expected revisions, conflicting submissions, receipts and cache authority. These checks establish a dependable engine, not an intelligence improvement.

**Guidance validation:** use fixtures where advice should apply, must not apply, or lacks a required fact. Include an attractive unreviewed proposal and a superseded lesson so qualification cannot be replaced by vector ranking. Check total UTF-8 bytes, not an assumed token equivalence.

**Task evaluation:** compare no-memory, ordinary retrieval, static maintained instructions and qualified guidance under matched conditions. Keep the agent/model, tools, task set and execution limits controlled. Evaluate task correctness, hard constraints, repeated known failures, human corrections and total cost separately.

**Learning evaluation:** freeze one store and let another adapt to a chronological stream. Score each task before learning from that task. Hold out task families and publish stream order. Prevent test results, near-duplicate incidents and copied solution patches from leaking into the starting store.

**Transfer evaluation:** change one dimension at a time: task, project, environment, or consumer model. Include incompatible conditions. Useful refusal to apply a misleading lesson is part of success.

Numeric release thresholds in this package are proposed product gates. They are not measured BigBrain results and should be adjusted from a recorded pilot rather than presented as research-derived constants.

## 9. Decision boundaries for the Codex planning pass

The package is sufficiently concrete to generate tasks, but the checked-out source remains authoritative about what is already implemented. Reconcile the research-derived target with current HEAD, the Kadai tree, existing issue scope and repository instructions before assigning work.

Do not create duplicate tasks for shipped foundations. Split remaining work by demonstrable behavior, identify data migrations and protocol compatibility early, and keep the first learning loop independent of optional future embedding formats or autonomous workflow execution.

The intended result is a small local engine that preserves and applies accumulated expertise with visible evidence and limits. Whether it makes the next agent more effective must be demonstrated, not inferred from the presence of a memory graph.
