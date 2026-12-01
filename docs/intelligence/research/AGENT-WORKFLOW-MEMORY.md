# Agent Workflow Memory: distilling reusable procedures

**Research status:** primary-source review, 2026-11-30. This is a design analysis for BigBrain. No upstream benchmark was executed, and the proposed BigBrain behavior is not reported as implemented.

## 1. Identity and reviewed material

| Item | Verified reference |
| --- | --- |
| Work | *Agent Workflow Memory*, Zora Zhiruo Wang, Jiayuan Mao, Daniel Fried, Graham Neubig |
| Paper | [AWM-01: arXiv:2409.07429v1](https://arxiv.org/html/2409.07429v1), 2024-09-11 |
| Official repository snapshot | [AWM-02](https://github.com/zorazrw/agent-workflow-memory/tree/8c0ff8cd11d648c8fceb99e4e42f37e3b75381b1) |
| Execution/learning loop | [AWM-03: webarena/pipeline.py](https://github.com/zorazrw/agent-workflow-memory/blob/8c0ff8cd11d648c8fceb99e4e42f37e3b75381b1/webarena/pipeline.py) |
| Workflow induction | [AWM-04: webarena/induce_prompt.py](https://github.com/zorazrw/agent-workflow-memory/blob/8c0ff8cd11d648c8fceb99e4e42f37e3b75381b1/webarena/induce_prompt.py) |
| Other implementation paths inspected | [AWM-05: mind2web/online_induction.py](https://github.com/zorazrw/agent-workflow-memory/blob/8c0ff8cd11d648c8fceb99e4e42f37e3b75381b1/mind2web/online_induction.py), [AWM-06: mind2web/workflow/retrieve.py](https://github.com/zorazrw/agent-workflow-memory/blob/8c0ff8cd11d648c8fceb99e4e42f37e3b75381b1/mind2web/workflow/retrieve.py) |

The source snapshot is newer than the paper. Treat code defaults as implementation observations, not a reconstruction of the exact published experiment. No upstream source or figures are included in this package.

## 2. What the evidence says

AWM extracts reusable subroutines from trajectories and abstracts example-specific values into parameters. Offline mode learns before evaluation; online mode learns after completing earlier tasks, using predicted-success trajectories. It evaluates web agents, not coding agents. [AWM-01]

| Paper result | Baseline | AWM | Correct reading |
| --- | ---: | ---: | --- |
| WebArena task success, Table 1 | BrowserGym: 23.5% | 35.5% | +12.0 percentage points; +51.1% relative |
| Mind2Web cross-task step success, Table 3 | MindAct GPT-4: 36.2% | 45.1% | +8.9 points; +24.6% relative |
| Mind2Web cross-task task success, Table 3 | MindAct GPT-4: 2.0% | 4.8% | Different metric from the headline |

The paper uses GPT-4/GPT-3.5-era agents. Workflow guidance sometimes reduces action F1; fixed macro-actions can miss changing intermediate states. Online results depend on task order and success classification. [AWM-01]

The repository README instead advertises 35.6% WebArena success. This document uses the paper's 35.5% table value and does not silently combine the two. [AWM-02]

## 3. What the code reveals about an implementation

### 3.1 An explicit post-task learning boundary

The inspected WebArena pipeline selects tasks for a website and processes them in order. For each task, it invokes inference, invokes an evaluator, then invokes workflow induction. A website-specific workflow file is supplied to future tasks. This is a concrete example of learning that changes a subsequent task's context, rather than merely recalling the previous task's status. [AWM-03]

**BigBrain interpretation:** choose a similarly clear completion boundary, but implement it with durable events and idempotent work items. A transient subprocess exit or missing session-end hook should not silently discard a valuable result or corrupt the current knowledge revision.

### 3.2 Success selection and deduplication are visible policy choices

`induce_prompt.py` can select records using environment reward or an automatic evaluator. It groups selected examples by task template and samples a bounded number per template before asking a model to produce workflows. It then writes the workflow output. The code has model and output-size settings and uses log parsing tied to its research environment. [AWM-04]

**BigBrain interpretation:** task-family grouping is useful to avoid learning the same routine from many near-duplicate episodes. However, real projects rarely provide a clean template ID. Begin with explicit task/incident identity and only add similarity-based clustering when its false merges are measurable. Automated success judgments must retain their evaluator identity and evidence quality.

### 3.3 A research memory file is not a production lifecycle

The inspected Mind2Web induction script formats prior predictions, calls an LLM, filters the output, and writes a workflow file. The retrieval experiment builds embeddings from workflow names and descriptions and selects workflows for an output file. These are inspectable research mechanisms; they do not establish BigBrain-style transactional provenance, per-project publication, idempotent mutation, revision history, or model-independent capability checks. [AWM-05, AWM-06]

**BigBrain interpretation:** borrow the representation idea, then use BigBrain's durable graph and command conventions for lifecycle and visibility. Do not add FAISS, Python services, or the web benchmark infrastructure merely because upstream experiments used them.

## 4. Proposed BigBrain procedure model

The following contract is an original proposal. Reconcile names with BigBrain's implementation rather than adopting a separate framework.

A procedure should describe an achievable subgoal, conditions for using it, and checks during execution. It should carry the knowledge needed to adapt to the current project.

| Field group | Recommended meaning |
| --- | --- |
| Identity | Stable procedure ID, immutable revision, creation source, producer, originating project |
| Intent | Short objective plus situations in which the procedure is useful |
| Parameters | Named inputs with plain descriptions and basic types where useful |
| Preconditions | Tool capabilities, platform, dependency constraints, repository state, and required observations |
| Steps | A bounded ordered list of actions or checks, each with an expected observation |
| Divergence handling | Stop/recheck conditions, known exceptions, and a limited fallback description |
| Postconditions | What must be observed before reporting success |
| Evidence | Source attempts, successful applications, counterexamples, and verification references |
| Lifecycle | Candidate, usable revision, disputed/review-needed status, superseded/retracted status |
| Execution boundary | Advisory by default; a procedure does not grant permissions or execute itself |

Use public task evidence and concise action rationales when needed. Do not require agents to disclose private chain-of-thought, provider-specific hidden traces, or an entire conversation transcript.

### Why parameterization needs validation

Replacing a project name with `{project}` is insufficient. Some constants are accidental details; others are critical operating constraints. A synthesis agent should explicitly identify which values became parameters and why. A verifier should reject unresolved placeholders and references to private paths in a cross-project export.

For example, a library packaging workflow might allow `{binary}` and `{library_directory}` parameters, while retaining the target operating system as a precondition. The platform-specific loader mechanism should not become a vaguely named parameter that an agent fills blindly.

## 5. Proposed learning and retrieval behavior

### 5.1 Begin with a procedure candidate, not a fully installed skill

Allow a single verified attempt to suggest a useful routine, but label the support accurately. Multiple independent applications can strengthen the case for a stable procedure. Do not select a universal fixed count as proof; the independence and coverage of the examples matter more than a raw total.

A candidate can cite both the task-level result and the intermediate observations it needs. If the observed successful outcome does not establish a claimed step, retain that step as a hypothesis or remove it from the proposed routine.

### 5.2 Retrieve by intent, then check applicability

Use existing BigBrain retrieval mechanisms to generate candidates. Before selecting one for the agent's context, evaluate explicit preconditions against available task context. Separate these outcomes:

- Applicable with known evidence.
- Potentially relevant, but missing a required observation.
- Inapplicable because a known condition conflicts.
- Excluded because the revision is disputed, superseded, or outside the selected scope.

Return only a bounded set, including concise reasons. If the relevant routine requires a tool unavailable to the consumer agent, return a missing-capability note rather than the procedure as if it were executable. A context packet should identify the exact procedure revision and preserve essential exceptions when shortened.

### 5.3 Keep the current environment in control

At each procedure checkpoint, the agent should compare the expected condition with the actual state. A mismatch can cause ordinary replanning or an explicit request for missing information. It should not force the agent to continue because the stored routine once worked.

Start with declarative procedural guidance. Export to an Agent Skill only after the knowledge representation and provenance are stable. Automatic executable macro generation is a separate product decision with a different test surface.

### 5.4 Compose procedures conservatively

A useful later feature is a procedure that refers to a smaller procedure. This should use explicit dependency IDs and revision semantics, not recursively expand arbitrary text. Detect cycles, enforce a depth bound, and surface dependency changes that can invalidate a parent.

Composition belongs after reliable single-procedure behavior. Implementing a graph of executable workflows, a planner, and a new scripting language at once would substantially expand the initial release without proving the desired learning effect.

### 5.5 Maintain procedure-specific feedback

Record whether a procedure was shown, selected, partially followed, completed, rejected as inapplicable, or associated with a failed outcome. These are distinct events. Capture the observed mismatch when possible.

A failed task does not necessarily refute the routine: the failure may be elsewhere. Conversely, completing the task does not prove every prescribed step was useful. Keep attribution modest and make it inspectable.

## 6. Concrete example: native dependency release verification

**Fictional procedure objective:** verify that a release bundle containing a native dependency works outside its build checkout.

| Step | Expected observation | If the observation differs |
| --- | --- | --- |
| Inspect package contents | Binary, required library, and required notices exist | Fix packaging omissions before execution |
| Inspect dependency resolution using the platform's tools | Paths resolve within the intended installation layout | Investigate loader configuration or unresolved dependencies |
| Move or copy the bundle to a fresh location | No checkout-specific runtime path is required | Treat this as a distribution failure, not a source-build failure |
| Run a minimal native-library operation | The library loads and the operation succeeds | Capture the actual failure and environment |
| Exercise the supported installation target | Result matches the documented target platform | Narrow the supported target or repair the build |

This procedure is useful to a new project with a different C library because its objective and checks are portable. Its actual tool commands must remain platform-specific and must be observed or verified in the current environment.

The product can show: “A prior release failed only after relocation. This procedure checks that failure mode before publishing.” That connects the routine to an actual reason to use it, rather than presenting another generic checklist.

## 7. Candidate task slices and acceptance criteria

| Slice | Observable completion condition |
| --- | --- |
| Procedure representation | Required fields and bounded steps round-trip; unresolved placeholders are rejected |
| Evidence-based induction | A connected agent submits a candidate linked to available attempts; the database does not call an LLM to validate schema |
| Applicability evaluation | Known platform conflict excludes the candidate; missing information is represented explicitly |
| Context rendering | Selected revisions, conditions, checks, and source references fit a declared budget |
| Runtime feedback | Showing a routine has no success effect; execution feedback identifies the exact revision and attempt |
| Revision management | A changed step creates a reviewable revision; existing application records still refer to the old revision |
| Agent Skill export | Export is explicit, deterministic, provenance-linked, and contains no private source excerpts |
| Composition, later phase | Cyclic dependencies are rejected and outdated child revisions are visible |

These tasks should extend existing procedural memory, learning, and context paths. Verify the current repository before choosing files or adding command groups.

## 8. How to evaluate transfer and avoid misleading gains

Use held-out task families rather than only renamed copies of the training task. Include at least one changed platform, one missing capability, one version-specific exception, and one superficially similar task for which the routine is inappropriate.

For a frozen-memory evaluation, build the procedure collection from the training partition and freeze it before running evaluation tasks. For a streaming evaluation, score each task before making its experience available to later tasks, publish the task order, and reset memory between independent runs. Do not describe these two protocols as the same experiment.

Compare raw-episode retrieval, short lessons, procedures, and a bounded combination. Track task completion as the main outcome, plus known failure recurrence, harmful workflow adherence, inappropriate activation, steps, context size, and total learning cost. Report easy and difficult transfer cases separately so favorable template overlap cannot hide weak generalization.

A successful demonstration should show a new task receiving a useful routine before encountering the earlier failure, and an incompatible task correctly rejecting that routine. Both behaviors contribute to the product's intelligence claim.

## 9. Assessment

**Adopt first:** abstracted subroutines, explicit post-task learning, source attempts, applicability conditions, and expected observations.

**Adapt carefully:** automatic success judging, cross-project parameterization, and workflow composition.

**Defer:** generated macro execution, unrestricted skill installation, and independent workflow orchestration services.

**Confidence:** high that reusable procedures are a well-matched research direction; medium for the proposed representation choices until tested against BigBrain tasks; unmeasured for coding productivity or token savings.

## Sources

- **AWM-01:** [Agent Workflow Memory, arXiv:2409.07429v1](https://arxiv.org/html/2409.07429v1), §§2–5, Tables 1 and 3; accessed 2026-11-30.
- **AWM-02:** [Official repository at the reviewed commit](https://github.com/zorazrw/agent-workflow-memory/tree/8c0ff8cd11d648c8fceb99e4e42f37e3b75381b1), README and repository identity; accessed 2026-11-30.
- **AWM-03:** [WebArena pipeline](https://github.com/zorazrw/agent-workflow-memory/blob/8c0ff8cd11d648c8fceb99e4e42f37e3b75381b1/webarena/pipeline.py), accessed 2026-11-30.
- **AWM-04:** [WebArena induction](https://github.com/zorazrw/agent-workflow-memory/blob/8c0ff8cd11d648c8fceb99e4e42f37e3b75381b1/webarena/induce_prompt.py), accessed 2026-11-30.
- **AWM-05:** [Mind2Web online induction](https://github.com/zorazrw/agent-workflow-memory/blob/8c0ff8cd11d648c8fceb99e4e42f37e3b75381b1/mind2web/online_induction.py), accessed 2026-11-30.
- **AWM-06:** [Mind2Web workflow retrieval experiment](https://github.com/zorazrw/agent-workflow-memory/blob/8c0ff8cd11d648c8fceb99e4e42f37e3b75381b1/mind2web/workflow/retrieve.py), accessed 2026-11-30.
