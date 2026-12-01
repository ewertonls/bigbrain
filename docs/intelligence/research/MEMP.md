# MemP: procedural knowledge with an explicit outcome loop

**Research date:** 2026-11-30. **Status:** primary-source review and BigBrain recommendations; benchmark results were inspected, not reproduced. **Priority:** use for procedure representation and outcome-driven revision; do not import the research runtime.

## 1. Source identity and inspected material

The original link is correct: **MemP / Memᵖ, Exploring Agent Procedural Memory**, arXiv `2508.06433v4`, dated 2026-04-15. The arXiv record identifies ACL 2026 Findings. [MEMP-01]

| ID | Primary source | Inspection |
| --- | --- | --- |
| MEMP-01 | [Versioned paper](https://arxiv.org/html/2508.06433v4) | Construction, retrieval, updating, Tables 1–2, transfer analysis and limitations. |
| MEMP-02 | [Official README](https://github.com/zjunlp/MemP/blob/3066a1b280a39c7433ae37d9a745861903a5d3c4/README.md) | Offline/online entry points and dependency setup. |
| MEMP-03 | [memory.py](https://github.com/zjunlp/MemP/blob/3066a1b280a39c7433ae37d9a745861903a5d3c4/ProcedureMem/memory.py) | Stored documents, retrieval policies, update branches and pruning. |
| MEMP-04 | [memory_adjust.py](https://github.com/zjunlp/MemP/blob/3066a1b280a39c7433ae37d9a745861903a5d3c4/ProcedureMem/memory_adjust.py) | Inputs and parsing of proposed workflow revisions. |
| MEMP-05 | [run_memp_online.py](https://github.com/zjunlp/MemP/blob/3066a1b280a39c7433ae37d9a745861903a5d3c4/ProcedureMem/run_memp_online.py) | ALFWorld execution, reward collection and update call. |

**Pinned repository commit:** `3066a1b280a39c7433ae37d9a745861903a5d3c4`, GitHub commit date 2026-01-30. This predates paper v4. No claim is made that the repository reproduces every result of that paper version without changes.

## 2. Research finding, including its counterexample

MemP investigates building, retrieving, and updating procedural memory. It compares full trajectories, abstract scripts, and their combination; retrieval uses vector keys. Online variants append experiences, select successful ones, or revise procedures after failures. Its experiments concern TravelPlanner and ALFWorld. [MEMP-01]

| GPT-4o, paper Table 1 | No memory | Combined proceduralization |
| --- | --- | --- |
| ALFWorld test score | 42.14 | 77.86 |
| ALFWorld steps | 23.76 | 15.01 |
| TravelPlanner hard-constraint score | 12.88 | 9.76 |

The last row matters: the table does not support a blanket claim that every metric improves. The paper also identifies dependence on benchmark rewards and limited retrieval methods as limitations. Transfer experiments motivate investigating portability; they do not prove equivalent benefit across arbitrary agents, models, or coding tasks. [MEMP-01]

## 3. What the inspected code actually does

The README exposes separate offline and online runners and external model/embedding configuration. It is a research integration, not a lightweight Go engine. [MEMP-02]

`memory.py` keeps query/workflow metadata in JSON-backed documents, builds a FAISS index through LangChain, and supports query, facts, random, and averaged-fact retrieval paths. Its update path records hits/successes and removes entries after at least three hits when their success fraction is below one half. These are implementation constants, not validated thresholds for BigBrain. [MEMP-03]

`memory_adjust.py` asks a model to revise a workflow using its previous content, the reward, and the trajectory. It extracts the new text from tagged output. That demonstrates a revision mechanism, not a guarantee that the diagnosis is correct or that the replacement is safe. [MEMP-04]

The online runner takes a success signal from ALFWorld's environment, adds retrieved guidance to the task input, and passes collected results to the memory updater. This closes a loop inside that benchmark. Real repository work needs an independently defined assessment contract. [MEMP-05]

## 4. Proposed representation for BigBrain

The remainder is an original design proposal. Prefer the package's canonical contracts if names differ.

### 4.1 A procedure is more than an ordered list of steps

Represent a reusable procedure with:

| Field | Purpose |
| --- | --- |
| Goal and problem family | Explains the outcome the procedure supports. |
| Applicability | Scope, environment, tool versions and assumptions required for use. |
| Preconditions | Facts that must be checked before following the procedure. |
| Steps | Small observable actions or checks, with parameters instead of copied local values. |
| Decision points | Conditions that choose a branch or stop the procedure. |
| Expected observations | What would support continuing after a step. |
| Known failure modes | Specific symptoms, failed approaches and contextual limits. |
| Recovery guidance | Bounded diagnostic or rollback options within normal task permissions. |
| Validation | Checks that demonstrate whether this application worked. |
| Provenance | Supporting episodes, outcomes, reviewers and prior revisions. |
| Portability | Required capabilities and environmental limits, distinct from model identity. |

For the first release, this can be a small structured object with natural-language steps. Do not build a workflow execution language, scheduler, or autonomous shell runner before evaluating whether the procedures improve agent decisions.

### 4.2 Retain concise evidence examples alongside the abstraction

A generalized procedure can explain what to do, while a selected example demonstrates why it applies. Keep the original episode in storage, but include only the smallest useful evidence excerpt in a task packet. A procedure's abstract text and its cited examples must retain their own identities and lifecycle.

Example:

**Procedure:** validate relocatable packaging of an application that loads a native library.

**Preconditions:** the target operating system is known, the package layout is defined, and installation is expected to work after relocation.

**Steps:** build the package; copy it to a clean target environment; move the installation directory; invoke the executable through the supported entry point; inspect loader resolution and run a representative storage operation.

**Evidence:** a source episode describes a successful development build that failed after relocation because it retained a checkout-specific library path.

**Boundary:** the example does not establish the right loader flags for every platform. The new agent must inspect its current platform and toolchain.

This makes the remembered lesson actionable without treating an old command as timeless truth.

## 5. Outcome semantics before adaptive ranking

### 5.1 Preserve unknown, partial, and confounded results

The critical missing product abstraction is an outcome assessment. For coding work, possible evidence includes a build exit status, a regression test, a clean-install check, a user correction, or an accepted review. Each covers a different claim.

Recommended statuses include verified success, verified failure, partial, unknown, and blocked, with an assessment source and scope. The precise names can follow existing BigBrain conventions. Do not equate a zero exit code with overall task success or a stopped session with failure.

A procedure application must record its exact revision, context, evidence, and observed result. Keep the broader task result separately. If a correct procedure is followed but an unrelated network outage stops the run, the procedure's utility should remain uncertain instead of receiving automatic negative credit.

### 5.2 Failure attribution needs a category

Before revising guidance, distinguish:

- An invalid procedure or incorrect assertion.
- A correct procedure applied outside its conditions.
- A correct procedure executed incorrectly.
- A changed environment that invalidates an earlier assumption.
- An external failure unrelated to the guidance.
- Insufficient evidence to decide.

These categories can initially be agent-authored proposals supported by observable evidence. They must not be silently inferred from the final task status alone.

### 5.3 Revision should be reversible

When an application fails, propose a new revision or a narrower applicability condition. Preserve the old version and the contrary outcome. A single failure can be enough to flag a real defect, but should not automatically erase all historical support or publish a universal replacement.

Use an evidence-backed lifecycle such as candidate, accepted, disputed, superseded, and retired. The main architecture may use different terms. All normal reads should respect that lifecycle; history should explain transitions.

Do not copy an arbitrary hit-count threshold. At low sample sizes, report the actual count and uncertainty. A repeatedly retrieved procedure that has never been applied has no outcome evidence.

## 6. Retrieval and transfer recommendations

### 6.1 Select by intention and conditions

The integration should supply the current goal and relevant environment facts. Use existing BigBrain lexical/vector/graph retrieval to discover candidates, then filter or annotate applicability before ranking. Consider error signatures and required capabilities in addition to topic similarity.

Do not invent a second vector subsystem just to imitate a research implementation. Preserve fallback retrieval when the optional local embedding model is unavailable.

### 6.2 Model portability is a testable property

Store procedures in provider-neutral data and text. At application time, check whether the receiving agent can use the required tools and follow the necessary structure. Model identity can be recorded for evaluation and diagnosis, but should not become the fundamental knowledge scope.

Test a stronger producer and a weaker consumer separately from a same-model baseline. A procedure that depends on unusually strong reasoning may not help a weaker consumer. Conversely, well-chosen examples may matter more than a long abstract policy.

### 6.3 Cross-project transfer requires an additional gate

Success in one repository does not make a lesson global. Build a sanitized generalization with explicit applicability and link it to permitted evidence. Keep private paths, identifiers, and project assumptions out of the shared text.

Apply the generalized lesson in a different eligible project and record an independent outcome there. Cross-project reuse is an additional experiment, not evidence automatically created by publishing a record.

## 7. Mapping to the nine desired capabilities

| Capability | Concrete contribution proposed here |
| --- | --- |
| Experience Learning | Link an attempted procedure to an independently assessed result. |
| Negative Knowledge | Preserve failed alternatives and the conditions under which they failed. |
| Anticipatory Recall | Retrieve applicable procedures before planning or repeating a failure. |
| Cross-project Learning | Publish scoped generalizations and validate them in a second project. |
| Adaptive Strategies | Version procedures after evidence-backed corrections. |
| User Modeling | Keep user preferences as constraints, separate from factual procedure effectiveness. |
| Knowledge Reconciliation | Preserve contrary applications and explain differing contexts. |
| Skill Distillation | Export a sufficiently supported procedure into a reviewable skill draft. |
| Metacognition | Surface missing preconditions, sparse outcome evidence, and unresolved conflicts. |

These are BigBrain proposals. MemP does not establish all nine as implemented product features.

## 8. Evaluation requirements and acceptance cases

Compare abstract guidance alone, selected examples alone, and their combination at matched packet budgets. Add a no-memory baseline and the existing BigBrain retrieval baseline. Split episodes chronologically and hold out task families to prevent replaying the same answer from masquerading as transferable expertise.

Measure task correctness and hard constraints separately from efficiency. A shorter execution that violates a required property is a regression. Include deliberate negative-transfer cases: familiar wording with a different operating system, an incompatible library version, or a changed user requirement.

Required behavioral cases:

1. **Unknown outcome:** an interrupted task creates no success or failure credit.
2. **Incorrect attribution:** a network outage does not automatically condemn a packaging procedure.
3. **Context mismatch:** a Linux-only procedure is excluded from macOS guidance with a reason.
4. **Narrowed lesson:** a counterexample changes applicability without erasing original evidence.
5. **Stable history:** packets and application records identify the exact revision originally used.
6. **Constrained improvement:** a faster path that breaks a hard requirement fails the release gate.
7. **Transfer:** a second project applies sanitized knowledge without accessing the first project's private evidence.
8. **Skill export:** an exported draft contains preconditions and validation, retains provenance, and is never silently installed as an instruction.

## 9. Practical sequencing

First introduce trustworthy experience/outcome records. Next make procedure revisions and applicability queryable. Then add one explicit pre-task guidance and post-task assessment path. Only after the loop works should feedback affect ranking automatically, cross-project generalization broaden, or skill drafts be generated.

The main architectural decision is to preserve BigBrain as the engine of durable state and evidence. Connected agents perform synthesis; the local engine validates structure, manages lifecycle, retrieves appropriate knowledge, and records outcomes. A separate inference server or fine-tuning job is not required by this proposal.
