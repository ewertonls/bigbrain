# Hindsight research and BigBrain adaptation

Research date: 2026-11-30. Paper: **Hindsight is 20/20: Building Agent Memory that Retains, Recalls, and Reflects**, arXiv **2512.12818v1**, 2025-12-14. Current repository inspected at **2b59d116d3905182fe575d5ec9aaa2fbf216a520**. The paper and current implementation are separate evidence snapshots.

## What the primary evidence establishes

<a id="paper-synopsis"></a>

**Paper synopsis.** Hindsight separates external facts, agent experiences, derived observations and opinions. Its TEMPR component extracts temporal, entity-linked records and retrieves through semantic, lexical, graph and time-aware paths. CARA reasons using retrieved evidence and a configured profile. Table 3 reports LongMemEval-S accuracy of 39.0% for full-context GPT-OSS-20B and 83.6% with Hindsight using that backbone: **44.6 percentage points**, not a 44.6% relative gain. The study uses an LLM judge. Some competitor results come from other reports with different judging setups. Section 7.3 still contains unspecified retrieval budgets, written as `<add>`. Table 4 and introductory prose also differ in how they describe the LoCoMo 20B result. These reporting limits prevent a precise cost comparison from the paper alone. This evidence concerns conversational retrieval and answering, not a controlled proof of improved software engineering or causal skill learning. [HS-01]

<a id="current-observation-subsystem"></a>

**Current observation subsystem.** Documentation describes derived observations with source references, evidence quotes, proof counts, revision history and freshness checks. Removing source memories invalidates affected derived observations, with remaining evidence eligible for consolidation again. Consolidation is background work and can be explicitly controlled. These details are useful lifecycle precedents; they do not establish that every synthesized claim is true. [HS-02]

<a id="current-reflection-subsystem"></a>

**Current reflection subsystem.** The documented reasoning loop searches curated mental models, observations and raw records, then produces a cited answer. It validates cited IDs against retrieved records, has an iteration limit, and verifies stale observations against facts. This is an LLM-driven application loop, not a capability produced by graph storage alone. [HS-03]

<a id="current-deployment"></a>

**Current deployment.** The installation guide describes PostgreSQL with a vector extension, embedded PostgreSQL for development, and an LLM provider for extraction and generation. Docker is one deployment option; bare-metal and embedded options also exist. BigBrain should learn from the semantics without importing this infrastructure. [HS-04]

<a id="recent-optimization"></a>

**Recent optimization.** Optional decision models answer bounded classification questions while generation remains with an LLM. The triage source distinguishes restatement, change, novelty and chatter; inconsistent classifications fall back to the generation path. This suggests a future optimization seam, not a requirement to add another model now. [HS-05, HS-06]

<a id="retraction-implementation"></a>

**Retraction implementation.** The inspected `retractions.py` checks stored grounding references against live IDs. Its allowlist includes world, experience and observation, and deliberately excludes opinion because that fact type is not written to that table in the current implementation. Thus the paper's four-network taxonomy must not be treated as the literal current storage schema. [HS-07]

## Original design proposal for BigBrain

### 1. Separate origin from interpretation

Keep existing memory types and evidence IDs. Add explicit learning metadata rather than renaming every memory according to Hindsight's taxonomy. A command result belongs to an experience; a claim inferred from that result belongs to a candidate lesson. A user's stated preference has a different origin from an agent's inference about that user.

For example, “the clean-machine launch failed with a missing shared library” is observable. “Relative loader paths are the correct packaging strategy for this target” is a proposal requiring conditions and verification. Merely linking the two records does not establish cause. The field should be a `causal_hypothesis` until supporting checks distinguish alternatives.

This separation gives the recipient agent enough information to decide whether to follow a recommendation, investigate it or ignore it. It also makes errors repairable without rewriting the original account of the task.

### 2. Treat derived knowledge as dependent data

Store a revisioned provenance link from every candidate to the evidence used to produce it. On local evidence invalidation, mark dependent knowledge as needing review before it can be proactively recommended. A changed reference should not silently leave an old lesson appearing well supported.

Do not blindly copy Hindsight's deletion policy. BigBrain already promises that independently published global lessons survive deletion of private sources. Preserve that promise. For newly structured publications, use an origin-owned review notice and an explicit reviewed global revision; do not expose private source IDs in a different project's response. A global publication can retain its approved text while its origin privately records that support needs review.

A deliberate global withdrawal must remain possible. “The source was deleted” and “the claim was disproved” are different events and should have different reason codes.

### 3. Add a compact knowledge view

A task briefing should return a small set of relevant lessons with:

- the action or warning;
- required conditions and excluded contexts;
- support summary, known counterexamples and validation date;
- a reason for applicability to the current task;
- an ID and revision for drilling into the original evidence when scope allows it.

The first implementation can use the existing `context` byte limits and retrieval primitives. It does not need an answer-generating LLM inside the daemon. The connected coding agent can perform additional reasoning after it receives the briefing.

### 4. Model preferences as scoped defaults

For this project, “prefer Go” and “prefer a CLI integration” are useful explicit preferences. They are not proof that every Go design is better or that MCP should be removed. Record the preference's source, scope and conditions, and show a way to correct it.

An inferred preference should begin as a candidate. Do not automatically transform one rejected implementation into a universal user rule. Current task instructions and repository constraints remain authoritative. Do not introduce personality sliders into the BigBrain MVP; they do not address the requested software-development learning loop.

### 5. Make uncertainty actionable

Return “not enough applicable evidence” when the repository has only an unrelated example. List which condition is missing, such as target operating system, API version or whether an observed command actually ran. An unknown field must not be treated as a matching wildcard.

Do not label the LLM's confidence as a calibrated probability. Show the observed counts and the type of verification. “Two distinct clean-machine trials succeeded” is more interpretable than “confidence 0.94” without a validated calibration procedure.

### 6. Keep the engine small

BigBrain should own persistence, scope checks, deterministic eligibility, revisions, idempotency and invalidation. The connected agent should own semantic synthesis and task execution. An optional worker integration can claim a bounded learning job and submit a structured proposal; the daemon should never need to launch a model or manage API credentials for the first release.

The native Blink encoder improves candidate retrieval. It cannot determine whether a diagnostic hypothesis is true, whether a preference is justified or whether two contradictory claims actually differ in context. Those remain explicit inference steps with recorded provenance.

## Suggested acceptance scenarios

1. A candidate cites a source that is invalidated. Task-aware recall reports it as unavailable for recommendation, while explicit history still explains the dependency.
2. A global lesson has only private evidence. Another project receives the approved text and applicability fields, without private names, paths, IDs or counts.
3. The same event is re-ingested through two hooks. The support summary counts one independent event group.
4. A user changes a preference. The latest scoped declaration becomes the active default, while the previous version remains inspectable.
5. A query requests an unsupported claim. The engine returns a coverage gap; the agent is not prompted to invent missing experience.
6. The external synthesis worker is absent. Recording and querying still work; a queued job does not pretend to have produced a lesson.

## What to avoid copying

Do not reproduce Hindsight's service stack, full entity-resolution system, personality machinery, current model pricing, or benchmark headline as a BigBrain requirement. Do not use a proof count as a truth score. Do not import a web-facing autonomous reflection loop merely to implement deterministic context assembly. Those decisions would increase scope before the core outcome loop is proven.

## Sources

- **HS-01**: [Paper, version 1](https://arxiv.org/html/2512.12818v1), especially sections 3–7 and Tables 3–4. Read as a research report, not an independently reproduced benchmark.
- **HS-02**: [Observations documentation at inspected commit](https://github.com/vectorize-io/hindsight/blob/2b59d116d3905182fe575d5ec9aaa2fbf216a520/hindsight-docs/docs/developer/observations.mdx).
- **HS-03**: [Reflect documentation at inspected commit](https://github.com/vectorize-io/hindsight/blob/2b59d116d3905182fe575d5ec9aaa2fbf216a520/hindsight-docs/docs/developer/reflect.mdx).
- **HS-04**: [Installation documentation at inspected commit](https://github.com/vectorize-io/hindsight/blob/2b59d116d3905182fe575d5ec9aaa2fbf216a520/hindsight-docs/docs/developer/installation.md).
- **HS-05**: [Decision model documentation](https://hindsight.vectorize.io/developer/decision-models), current on research date; later changes are possible.
- **HS-06**: [Consolidation triage source at inspected commit](https://github.com/vectorize-io/hindsight/blob/2b59d116d3905182fe575d5ec9aaa2fbf216a520/hindsight-api-slim/hindsight_api/engine/consolidation/triage.py).
- **HS-07**: [Retraction handling source at inspected commit](https://github.com/vectorize-io/hindsight/blob/2b59d116d3905182fe575d5ec9aaa2fbf216a520/hindsight-api-slim/hindsight_api/engine/reflect/retractions.py).

No Hindsight services or benchmark suites were executed for this planning package.
