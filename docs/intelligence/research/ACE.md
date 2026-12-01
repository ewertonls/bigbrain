# ACE: incremental knowledge updates without prompt collapse

**Research date:** 2026-11-30. **Status:** research interpretation and BigBrain design recommendations, not an implementation or reproduced benchmark. **Priority:** adopt the update discipline in the first learning release; defer heavyweight autonomous optimization.

## 1. Source identity and inspected material

| ID | Primary source | Inspection |
| --- | --- | --- |
| ACE-01 | [Paper, arXiv:2510.04618v3](https://arxiv.org/html/2510.04618v3) | Method, benchmark protocol, Tables 1, 3–4, cost analysis and selected appendices. Version dated 2026-03-29; arXiv identifies ICLR 2026. |
| ACE-02 | [Official project](https://ace-agent.github.io/) | Project description and official code/paper links. |
| ACE-03 | [Official reference README](https://github.com/ace-agent/ace/blob/82709de050e1db6e6ef2f07bcb0393560b94992a/README.md) | Usage, configuration, documented playbook format and dependencies. |
| ACE-04 | [playbook_utils.py](https://github.com/ace-agent/ace/blob/82709de050e1db6e6ef2f07bcb0393560b94992a/playbook_utils.py) | Counter updates and curator operation application. |
| ACE-05 | [curator.py](https://github.com/ace-agent/ace/blob/82709de050e1db6e6ef2f07bcb0393560b94992a/ace/core/curator.py) | Proposal parsing, operation validation, batched proposal/reducer interface. |
| ACE-06 | [reflector.py](https://github.com/ace-agent/ace/blob/82709de050e1db6e6ef2f07bcb0393560b94992a/ace/core/reflector.py) | Feedback inputs and bullet tagging. |

**Pinned repository commit:** `82709de050e1db6e6ef2f07bcb0393560b94992a`, reported by GitHub as 2026-08-24. This commit postdates the paper; implementation observations below are not assumed to describe the precise experimental code used for every paper result.

## 2. What the research establishes

ACE adapts the context supplied to a model, without updating its weights. Its paper evaluates offline optimization and sequential online adaptation. In online evaluation, prediction precedes the update from that example. AppWorld measures task and scenario completion across normal and challenge splits. [ACE-01]

| One verified paper comparison | Base | ACE | Interpretation |
| --- | --- | --- | --- |
| AppWorld, DeepSeek-V3.1, Table 1; offline adaptation without ground-truth labels | 42.4 | 57.2 | Mean of four reported completion metrics; +14.8 percentage points. This is not a general software-engineering success rate. |

The paper also reports costs separately for adaptation and evaluation; a richer playbook can consume more raw evaluation input tokens. Its leaderboard comparison refers to a historical snapshot. None of these experiments establish the expected gain for BigBrain, Astra 6.2, CPU-only execution, or a particular user's projects. [ACE-01]

## 3. Mechanism and reference implementation

The official project separates three functions: producing task attempts, extracting lessons from outcomes, and curating an accumulating playbook. This division is useful because selecting a lesson and committing a durable change are different responsibilities. [ACE-02]

The README documents identified playbook entries with helpful/harmful counters and an 80,000-token example playbook budget. That is a reference configuration, not a suitable default for BigBrain's per-task packet. [ACE-03]

<a id="implementation-caveat"></a>

**Implementation caveat:** `playbook_utils.py` applies additions and updates feedback counters separately. Its own TODO explicitly lists rewriting, merging, metadata creation, and deletion as unimplemented curator operations. `curator.py` validates candidate operations and its batched proposal/reducer path filters to additions. Thus the current reference must not be treated as a complete implementation of every lifecycle operation discussed conceptually. [ACE-04, ACE-05]

`reflector.py` accepts task output, optional ground truth, execution feedback, and referenced entries, then tags entries helpful, harmful, or neutral. Those tags are judgments produced by a model; their existence does not prove a causal contribution to the task result. [ACE-06]

## 4. Proposed BigBrain interpretation

Everything from this section onward is an original engineering proposal for BigBrain. Field and operation names illustrate responsibilities; the main package's architecture and contracts take precedence.

### 4.1 Store small durable knowledge units; compile task packets separately

Maintain distinct records for source evidence, attempted application, proposed lesson, accepted lesson revision, and the packet that presented that revision to an agent. A knowledge unit should contain one actionable assertion or procedure with an explicit context, not an entire session summary.

For a Go project with a native library, a useful candidate is:

> Before promising relocatable installation, verify the packaged executable on a clean target machine after moving the package directory. Record the library resolution behavior observed there.

This candidate needs applicability such as operating system, packaging style, relevant build configuration, and whether relocation is actually a product requirement. It should not become “always static-link everything,” which overgeneralizes a single failure.

Compile a bounded packet for the current task from accepted, applicable units. Preserve complete evidence in storage. A smaller context packet must not destructively replace the durable knowledge it summarizes.

### 4.2 Treat generated changes as proposals

A connected agent can generate candidate changes after a meaningful outcome. The deterministic engine should check:

1. Source and target objects exist and are visible in the selected scope.
2. Referenced evidence identifies observable inputs, actions, outputs, or assessments.
3. The proposal states its intended change and the revision on which it was based.
4. Its applicability, uncertainty, and supersession relationships are explicit.
5. Retrying the same submission cannot apply the change twice.
6. Conflicting concurrent submissions cannot silently overwrite one another.

The agent can propose a new lesson, a narrower applicability condition, a replacement revision, or a conflict relationship. The engine should commit accepted changes transactionally through its existing write ownership model. Do not let an LLM directly edit the whole knowledge graph or rewrite all accepted lessons.

Keep proposal generation, validation, acceptance, and application visible as separate events. Deterministic validation proves structural correctness and policy compliance, not factual truth. Acceptance rules must retain that distinction.

### 4.3 Separate retrieval, application, attribution, and outcome

An entry can be retrieved without being read, read without being used, used without causing a benefit, and useful even when an unrelated failure ends the task.

Recommended event separation:

| Event | What it establishes | What it does not establish |
| --- | --- | --- |
| Included in packet | The integration supplied a particular revision | The agent used it |
| Agent reports application | The agent says it followed the advice | The advice was correct |
| Check passed or failed | An observable check produced a result | A single lesson caused that result |
| User accepted or corrected | A user assessment occurred | Universal validity in other projects |
| Reviewer attributes benefit/harm | A reasoned attribution exists | Controlled causal evidence |

Use evidence-backed counters as descriptive aggregates. Never present `helpful / applications` as a calibrated probability that the lesson is true. Retain unknown and mixed outcomes. Count independent task executions, not repeated retries or multiple reports about the same run.

### 4.4 Revision discipline protects accumulated expertise

Store a new revision when the actionable meaning changes. Preserve the prior revision, the reason for change, and the evidence behind it. Updating popularity or a retrieval statistic should not change the semantic revision.

Recommended invariants:

- Replaying a proposal is idempotent.
- A stale expected revision produces a conflict that requires re-evaluation.
- A rejected proposal cannot affect ordinary task guidance.
- Invalidation and deletion propagate to derived packets and indexes according to the main lifecycle policy.
- A merge retains independent evidence identities; it cannot manufacture extra confirmations.
- A failed curation batch leaves the accepted view unchanged.

For concurrent agents, one can draft while another records outcomes. The engine owns the serial commit order. An LLM reducer may suggest how to combine proposals, but is unnecessary for the first release and must not bypass conflict checks.

### 4.5 Refine when there is evidence or a bounded maintenance need

Useful triggers include a corrected user preference, a failed application of a previously successful procedure, a contradictory observation, or several independently repeated experiences. A queue can collect candidates until an eligible connected agent is available.

Avoid calling a model after every tool invocation. Start with an explicit end-of-task learning operation, then add narrow automatic triggers after measuring value and overhead. If no synthesis agent is connected, record evidence and keep the queue pending; retrieval remains available.

Do not collect hidden model reasoning. Observable execution traces, selected diffs, check results, and short agent-authored rationales are sufficient inputs for this design.

## 5. What to adopt, adapt, and defer

| Decision | Recommendation for BigBrain | Reason |
| --- | --- | --- |
| Incremental entries | Adopt | Makes changes inspectable and preserves unrelated knowledge. |
| Generated proposals plus deterministic application | Adopt | Fits a local engine whose callers provide reasoning. |
| Helpful/harmful feedback | Adapt | Require attribution and source records; separate it from truth/confidence. |
| Whole playbook injection | Replace with budgeted selection | The user's tasks span projects, environments, and models. |
| Semantic duplicate detection | Candidate discovery only | Similar wording can hide different platform or version constraints. |
| Multi-epoch autonomous optimization | Defer | Needs a representative evaluation set and a defined budget. |
| Parallel LLM reducers | Defer | Adds cost and coordination before the local lifecycle is validated. |
| Model-specific prompt adaptation | Optional later layer | Durable knowledge should survive a change of agent or model. |

## 6. Acceptance scenarios inspired by this analysis

1. **Accumulation:** after twenty unrelated accepted additions, all prior valid lessons remain addressable with unchanged IDs and evidence.
2. **Targeted correction:** new evidence narrows a Linux-specific lesson; an unrelated macOS lesson remains unchanged.
3. **Counter accuracy:** duplicate feedback delivery changes an aggregate only once; retrieval alone changes no correctness measure.
4. **Stale writer:** two agents base proposals on the same revision; accepting one makes the other's incompatible replacement stale.
5. **Curation failure:** malformed or unsupported operations fail with a stable error and no partial accepted-state mutation.
6. **Context pressure:** a packet stays within its budget while omitted lessons remain intact in the database.
7. **Negative transfer:** a semantically similar lesson with incompatible applicability is excluded and the exclusion is explainable.
8. **Attribution uncertainty:** an overall failed task can record a useful lesson application alongside an unrelated infrastructure failure.

These are behavior checks to fold into the corresponding implementation tasks, not an instruction to add a separate generic test framework.

## 7. Evaluation and unresolved questions

Compare a frozen accumulated store against no memory, raw history retrieval, and a plain maintained instruction file under matched agent/task budgets. Then compare an adapting store against a frozen store on a chronological stream. Score the attempt before learning from its result.

Report task success, hard-constraint violations, repeated failure patterns, useful applications, contradictory guidance, packet size, synthesis cost, and wall time separately. A lower synthesis bill is not sufficient if downstream tasks become slower or less correct.

Open engineering questions include the smallest useful synthesis interval, the cost of checking applicability, and whether outcome attribution can be reliable enough to drive ranking automatically. Treat these as measured decisions rather than copying another project's constants.

**Conclusion for implementation:** ACE supplies a strong rationale for incremental, auditable knowledge changes. BigBrain's additional work is trustworthy outcome attribution, explicit scope and applicability, revision concurrency, and a bounded integration path. Those are product and engineering requirements proposed here, not features proven by the ACE experiments.
