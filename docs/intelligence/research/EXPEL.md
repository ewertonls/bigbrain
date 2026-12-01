# ExpeL: experience comparison as a source of reusable knowledge

**Research status:** primary-source review, 2026-11-30. This document informs a proposed BigBrain design. It does not claim that BigBrain already implements the proposals or that the experiments were reproduced.

## 1. Identity and reproducibility boundary

| Item | Verified reference |
| --- | --- |
| Work | *ExpeL: LLM Agents Are Experiential Learners*, Andrew Zhao and colleagues |
| Publication | AAAI 2024; arXiv `2308.10144v3`, revised 2024-12-20 |
| Official project | [EXPEL-01](https://andrewzh112.github.io/expel/) |
| Full paper reviewed | [EXPEL-02](https://arxiv.org/html/2308.10144v3), especially §§4–6 and Appendix J |
| Official implementation snapshot | [EXPEL-03](https://github.com/LeapLabTHU/ExpeL/tree/e41ec9a24823e7b560c561ab191441b56d9bcefc) |
| Code inspected | [EXPEL-04: agent/expel.py](https://github.com/LeapLabTHU/ExpeL/blob/e41ec9a24823e7b560c561ab191441b56d9bcefc/agent/expel.py), [EXPEL-05: configs/agent/expel.yaml](https://github.com/LeapLabTHU/ExpeL/blob/e41ec9a24823e7b560c561ab191441b56d9bcefc/configs/agent/expel.yaml) |

The commit is an observed upstream snapshot, not a claim that every paper result was produced from that commit. No upstream environment or benchmark was run for this package. No upstream source code or paper figures are redistributed.

## 2. What the primary sources establish

The project describes a three-stage method: collect successes and failures, extract natural-language insights, then combine those insights with successful examples on new tasks. It targets learning across tasks without updating model weights. Its cross-domain demonstration adapts source insights using target examples, rather than transferring unmodified knowledge indiscriminately. [EXPEL-01]

The paper compares failed and successful attempts at the same task and also groups successes from different tasks. An LLM revises an insight collection; inference combines that collection with retrieved successful trajectories. Experiments use text environments and older API models. The main action model is `gpt-3.5-turbo-0613`; insight extraction normally uses `gpt-4-0613`. Reported uncertainty below is standard error over four folds. [EXPEL-02]

| Paper result | Baseline | ExpeL | Interpretation |
| --- | ---: | ---: | --- |
| HotpotQA success, Table 3 | ReAct: 28.0 ± 1.4% | 39.0 ± 1.7% | 11 percentage points higher in this setup |
| ALFWorld success, Table 3 | ReAct: 40.0 ± 0.3% | 59.0 ± 0.3% | 19 percentage points higher in this setup |
| HotpotQA reflection ablation, Table 3 | Insights with reflections: 29.0 ± 0.4% | Standard ExpeL: 39.0 ± 1.7% | Adding reflections hurt this configuration |

The paper's Table 6 also reports higher token counts for ExpeL than ReAct in all three main environments. Improvement is not equivalent to token savings. These experiments provide no measured BigBrain, software-development, or Astra 6.2 effect. [EXPEL-02]

## 3. Implementation mechanisms worth understanding

The following observations come from the inspected official code, rather than an assumption that the paper fully specifies a production system. [EXPEL-04, EXPEL-05]

### 3.1 Separate observations from reusable rules

`ExpelAgent` maintains successful and failed histories indexed by task, plus a distinct list of rule texts and importance counts. This separation makes it possible to preserve an individual attempt while replacing a generalized instruction. In `create_rules`, successful trajectories are paired with failures of their task. A later pass processes chunks of successful trajectories. Checkpoints record progress so extraction can resume.

**BigBrain interpretation:** preserve attempts as immutable experience evidence; make lessons separate, versioned objects with derivation links. An edited lesson must not rewrite the historical attempt that motivated it.

### 3.2 A structured update language, with a fragile text parser

The source parses `ADD`, `EDIT`, `AGREE`, and `REMOVE` operations. New rules receive a count of two; agreeing or editing increments it; removal decrements it, more strongly when the list is full. Nonpositive rules leave the active list, and rules sort by count. The parser relies on regular expressions, sentence punctuation, and text matching. These are observable implementation details, not recommended BigBrain contracts.

**BigBrain interpretation:** adopt explicit, validated update proposals and stable IDs. Do not inherit text matching as identity. Do not interpret an LLM's agreement count as empirical reliability. A successful task, a retrieved item, and a synthesis model's vote require different event types.

### 3.3 Retrieval has bounded examples, but the bound is not the whole context budget

The code indexes task and trajectory information, filters by environment, chooses a short successful trajectory for a selected task, skips repeated tasks, and enforces `max_fewshot_tokens` while filling the example slots. The configuration exposes retrieval strategy, rule count, sample count, and a retrieval buffer multiplier.

**BigBrain interpretation:** budget the complete context packet, including lesson conditions, sources, counterexamples, and explanations. A cap on each example alone does not establish a cap on all injected context. Stable task-oriented retrieval should be the initial baseline; adaptive mid-task retrieval needs its own evaluation.

### 3.4 Portability is a representation property, not an automatic performance guarantee

Natural-language lessons are easier to share across tools than an agent's hidden state. BigBrain should still record the originating model, tool capabilities, environment, language, platform, dependency versions, and evidence revision when relevant. A consumer can then distinguish a portable procedure from one tied to a specific execution environment.

## 4. Proposed BigBrain adaptation

Everything in this section is an original design recommendation, not a feature claim about ExpeL or the current BigBrain.

### 4.1 Make an attempt a first-class evidence container

Represent a task's attempts separately, including abandoned and inconclusive attempts. A minimal learning record needs:

| Information | Purpose |
| --- | --- |
| Task and attempt IDs | Join retries without treating them as independent corroborations |
| Goal and constraints | Describe what success actually meant |
| Environment fingerprint | Keep applicability tied to known conditions |
| Relevant observable actions | Preserve what the agent did, without requiring private reasoning traces |
| Failure symptom or result | Retain the problem that a later intervention addressed |
| Verification artifacts | Attach tests, logs, user corrections, or other observations |
| Outcome status and evaluator | Distinguish verified, reported, failed, and inconclusive results |
| Applied lesson IDs and revisions | Support later attribution to the exact knowledge used |

The record should be useful even if no lesson is ever synthesized. Storing only the final successful command destroys the comparison needed to explain why an earlier approach failed.

### 4.2 Prioritize contrastive evidence

When a failed attempt is followed by a successful attempt at the same task, enqueue a bounded synthesis candidate. Ask the connected agent to identify the smallest supported difference between attempts. The proposed lesson should name:

1. The observed failure.
2. The changed action or condition.
3. The observable result.
4. Conditions under which the recommendation might apply again.
5. Plausible alternative explanations or missing evidence.

This is a better starting point than asking for general wisdom from an entire session. A fix can succeed for several simultaneous reasons, so a comparison alone must not create a causal claim stronger than the evidence allows.

### 4.3 Use evidence-backed proposals rather than unrestricted self-editing

The connected agent drafts a proposal. BigBrain checks its referenced IDs, visibility, content limits, provenance, expected revision, and evidence availability. The proposal can become usable project knowledge under the user's configured review policy. Cross-project publication should retain the existing explicit publication boundary and deliberately selected public text.

Suggested logical operations are create candidate, revise candidate, attach corroboration, attach counterexample, and retire a revision. These are conceptual operations; integrate them with existing BigBrain commands and schema conventions rather than creating parallel storage for every name in this document.

### 4.4 Separate four kinds of score

| Signal | Example | What it must not mean |
| --- | --- | --- |
| Retrieval relevance | Same platform and similar goal | The advice is correct |
| Evidence strength | Reproduced result with a referenced test | The advice helps all projects |
| Observed usefulness | Applied lesson associated with a verified successful outcome | The lesson caused the success by itself |
| Access frequency | Frequently requested or displayed | Independent corroboration |

Initially expose counts and evidence categories, not an unexplained confidence percentage. A high-level reliability estimate requires a defined estimator, independence rules, and evaluation. Repeated retries from one incident should not look like many unrelated successes.

### 4.5 Keep synthesis outside the storage engine

Go and LadybugDB can handle selection, lifecycle rules, transactions, indexing, scope filtering, provenance, and bounded retrieval. A connected coding agent can perform comparison and abstraction. Persist a small pending-work record if that agent is unavailable; normal queries should continue. This keeps BigBrain useful without a permanently configured LLM or background inference service.

A later optional local synthesis worker can implement the same contract. Its absence must not make the database unavailable, and its output should pass the same validation as any other producer.

## 5. Concrete example for the intended product

**Fictional scenario:** a Go application with a dynamically linked C dependency runs in a checkout but fails after its release directory moves. One attempt fixes the launch using a path tied to that checkout. A later attempt bundles the native library and uses a loader path relative to the installed executable; a clean-machine verification then succeeds.

A narrow lesson can recommend testing the relocated package when distributing dynamically linked native dependencies. It should attach the original failure and clean-machine result. It should not claim that every CGO program requires the same loader flag, that Linux and macOS use identical mechanisms, or that static linking never works.

In a new project, retrieval can recognize a distribution task with a native dependency and return the lesson before packaging begins. A different platform should trigger a compatibility note and a request to validate the platform-specific mechanism, rather than silently importing an old command.

This is the intended behavioral difference: prior experience changes the next plan before the familiar failure happens.

## 6. Candidate task slices and acceptance criteria

These are planning inputs, not preassigned Kadai IDs.

| Slice | Observable completion condition |
| --- | --- |
| Attempt/outcome capture | Two retries retain separate evidence and share a task identity; an inconclusive attempt cannot count as verified success |
| Comparison candidate selection | A resolved failure yields one idempotent candidate; replaying the completion event adds no duplicate |
| Proposal contract | Unknown evidence, inaccessible evidence, excessive content, and stale revisions produce explicit errors without partial writes |
| Revision/provenance handling | The previous lesson revision and its supporting sources remain inspectable after an edit |
| Bounded context use | The exact selected revisions and omission reasons are returned within a declared packet budget |
| Outcome attribution | Displaying a lesson never records successful use; an application event names the attempt and revision |
| Contradictory evidence | A counterexample changes review state or eligibility according to policy without deleting earlier evidence |
| Cross-project transfer | Only approved, applicable knowledge reaches another project; private source excerpts are absent |

## 7. Validation that would demonstrate value

Construct task families with a known failure mode and at least two changed surface forms. Use one set for experience gathering and hold out another set before any synthesis. Include changes that preserve the lesson's applicability and changes that invalidate it.

Compare the same agent with no accumulated knowledge, raw experience retrieval, lessons only, and lessons plus a small number of examples. Freeze model and tool versions, context budget, repository state, and task order. Report successful completion, repeated known failures, unnecessary interventions, context overhead, and synthesis cost separately.

Also test a polished but unsupported explanation, repeated copies of the same incident, a valid local exception, and a broken verification artifact. A system that performs better only when given the answer as a lesson has not established useful experience learning.

Do not require the exact research dependency stack as part of BigBrain. Do not turn the research's trial-and-error collection into autonomous experimentation against user projects without a bounded task and normal execution permissions.

## 8. Assessment

**Adopt first:** outcome-linked attempts, comparison-based lesson proposals, source links, revisions, and a controlled ablation that measures whether previous failures stop recurring.

**Adapt carefully:** score updates, cross-domain transfer, and automatic extraction triggers.

**Do not copy directly:** free-form parser identities, whole-history prompts, blanket injection of every lesson, or model votes presented as factual confidence.

**Confidence:** high that these mechanisms are relevant design precedents; medium that the proposed integration is feasible within BigBrain's existing primitives; unmeasured for improvement on the user's coding workflows. The final two judgments require implementation-specific review and evaluation.

## Sources

- **EXPEL-01:** [Official ExpeL project page](https://andrewzh112.github.io/expel/), accessed 2026-11-30.
- **EXPEL-02:** [ExpeL, arXiv:2308.10144v3](https://arxiv.org/html/2308.10144v3), §§4–6, Tables 3 and 6; accessed 2026-11-30.
- **EXPEL-03:** [Official repository at the reviewed commit](https://github.com/LeapLabTHU/ExpeL/tree/e41ec9a24823e7b560c561ab191441b56d9bcefc), accessed 2026-11-30.
- **EXPEL-04:** [Agent implementation at the reviewed commit](https://github.com/LeapLabTHU/ExpeL/blob/e41ec9a24823e7b560c561ab191441b56d9bcefc/agent/expel.py), especially `create_rules`, retrieval construction, `parse_rules`, and `update_rules`; accessed 2026-11-30.
- **EXPEL-05:** [Agent configuration at the reviewed commit](https://github.com/LeapLabTHU/ExpeL/blob/e41ec9a24823e7b560c561ab191441b56d9bcefc/configs/agent/expel.yaml), accessed 2026-11-30.
