# Source bibliography and provenance

The ledger’s `claim_locations` are relative links from [SOURCES.json](SOURCES.json) to the local passage documenting each claim. The historical `file_manifest` field is relative to the intelligence specification root and points to the [inspected source files](../architecture/SOURCE-BASELINE.json). Upstream URLs, paper versions, Git commits, blob IDs and access dates identify the original inspection. [Compare the five studies](SYNTHESIS.md).

**Access date:** 2026-11-30. This package records **31 primary-source entries** across five research systems, the BigBrain baseline and the ai-memory comparison. The detailed ledger is [SOURCES.json](SOURCES.json).

## What this review establishes

The review inspected the paper sections, documentation and selected implementation seams identified below. It did not execute upstream benchmarks, build BigBrain, install the compared services or reproduce their reported results. Facts drawn from those sources are separated from the package's original BigBrain design recommendations.

Paper versions and code commits are independent snapshots. A pinned repository is not automatically the precise artifact used for a paper's experiments. Live project/documentation pages are identified as access-date-only sources. Source contents, papers, upstream figures and full repositories are not redistributed.

For BigBrain, [SOURCE-BASELINE.json](../architecture/SOURCE-BASELINE.json) preserves the 47 inspected file paths, Git blob hashes, immutable URLs and observed repository metadata. It identifies selected inputs, not a complete audit. Codex must compare that baseline with its actual checkout and instructions before creating or implementing tasks.

## Versioned papers

| ID | Primary source | Version date | Review scope |
| --- | --- | --- | --- |
| EXPEL-02 | [ExpeL: LLM Agents Are Experiential Learners](https://arxiv.org/html/2308.10144v3) · `arXiv:2308.10144v3` | 2024-12-20 | Sections 4–6; Tables 3 and 6 |
| ACE-01 | [Agentic Context Engineering](https://arxiv.org/html/2510.04618v3) · `arXiv:2510.04618v3` | 2026-03-29 | Sections 3.1–3.2; Tables 1, 3–4; selected appendices |
| MEMP-01 | [MemP: Exploring Agent Procedural Memory](https://arxiv.org/html/2508.06433v4) · `arXiv:2508.06433v4` | 2026-04-15 | Build/retrieve/update; Tables 1–2; limitations |
| AWM-01 | [Agent Workflow Memory](https://arxiv.org/html/2409.07429v1) · `arXiv:2409.07429v1` | 2024-09-11 | Sections 2–5; Tables 1 and 3 |
| HS-01 | [Hindsight is 20/20](https://arxiv.org/html/2512.12818v1) · `arXiv:2512.12818v1` | 2025-12-14 | Sections 3–7; Tables 3–4 |

## Official projects, documentation and selected implementation files

Entries below identify the inspected material. Detailed read scopes, claim locations and limitations are retained in the JSON ledger.

### ExpeL

| ID | Primary source | Inspected surface |
| --- | --- | --- |
| EXPEL-01 | [ExpeL official project page](https://andrewzh112.github.io/expel/) | Access-date-only page |
| EXPEL-03 | [ExpeL official implementation](https://github.com/LeapLabTHU/ExpeL/tree/e41ec9a24823e7b560c561ab191441b56d9bcefc) | Commit-pinned repository snapshot |
| EXPEL-04 | [ExpeL agent implementation](https://github.com/LeapLabTHU/ExpeL/blob/e41ec9a24823e7b560c561ab191441b56d9bcefc/agent/expel.py) | Commit-pinned documentation/source |
| EXPEL-05 | [ExpeL agent configuration](https://github.com/LeapLabTHU/ExpeL/blob/e41ec9a24823e7b560c561ab191441b56d9bcefc/configs/agent/expel.yaml) | Commit-pinned documentation/source |

### ACE

| ID | Primary source | Inspected surface |
| --- | --- | --- |
| ACE-02 | [Official ACE project](https://ace-agent.github.io/) | Access-date-only page |
| ACE-03 | [ACE official reference README](https://github.com/ace-agent/ace/blob/82709de050e1db6e6ef2f07bcb0393560b94992a/README.md) | Commit-pinned documentation/source |
| ACE-04 | [ACE playbook utilities](https://github.com/ace-agent/ace/blob/82709de050e1db6e6ef2f07bcb0393560b94992a/playbook_utils.py) | Commit-pinned documentation/source |
| ACE-05 | [ACE curator](https://github.com/ace-agent/ace/blob/82709de050e1db6e6ef2f07bcb0393560b94992a/ace/core/curator.py) | Commit-pinned documentation/source |
| ACE-06 | [ACE reflector](https://github.com/ace-agent/ace/blob/82709de050e1db6e6ef2f07bcb0393560b94992a/ace/core/reflector.py) | Commit-pinned documentation/source |

### MemP

| ID | Primary source | Inspected surface |
| --- | --- | --- |
| MEMP-02 | [MemP official README](https://github.com/zjunlp/MemP/blob/3066a1b280a39c7433ae37d9a745861903a5d3c4/README.md) | Commit-pinned documentation/source |
| MEMP-03 | [MemP memory implementation](https://github.com/zjunlp/MemP/blob/3066a1b280a39c7433ae37d9a745861903a5d3c4/ProcedureMem/memory.py) | Commit-pinned documentation/source |
| MEMP-04 | [MemP workflow adjustment](https://github.com/zjunlp/MemP/blob/3066a1b280a39c7433ae37d9a745861903a5d3c4/ProcedureMem/memory_adjust.py) | Commit-pinned documentation/source |
| MEMP-05 | [MemP online runner](https://github.com/zjunlp/MemP/blob/3066a1b280a39c7433ae37d9a745861903a5d3c4/ProcedureMem/run_memp_online.py) | Commit-pinned documentation/source |

### Agent Workflow Memory

| ID | Primary source | Inspected surface |
| --- | --- | --- |
| AWM-02 | [Agent Workflow Memory official implementation](https://github.com/zorazrw/agent-workflow-memory/tree/8c0ff8cd11d648c8fceb99e4e42f37e3b75381b1) | Commit-pinned repository snapshot |
| AWM-03 | [AWM WebArena pipeline](https://github.com/zorazrw/agent-workflow-memory/blob/8c0ff8cd11d648c8fceb99e4e42f37e3b75381b1/webarena/pipeline.py) | Commit-pinned documentation/source |
| AWM-04 | [AWM WebArena workflow induction](https://github.com/zorazrw/agent-workflow-memory/blob/8c0ff8cd11d648c8fceb99e4e42f37e3b75381b1/webarena/induce_prompt.py) | Commit-pinned documentation/source |
| AWM-05 | [AWM Mind2Web online induction](https://github.com/zorazrw/agent-workflow-memory/blob/8c0ff8cd11d648c8fceb99e4e42f37e3b75381b1/mind2web/online_induction.py) | Commit-pinned documentation/source |
| AWM-06 | [AWM Mind2Web retrieval experiment](https://github.com/zorazrw/agent-workflow-memory/blob/8c0ff8cd11d648c8fceb99e4e42f37e3b75381b1/mind2web/workflow/retrieve.py) | Commit-pinned documentation/source |

### Hindsight

| ID | Primary source | Inspected surface |
| --- | --- | --- |
| HS-02 | [Hindsight observations documentation](https://github.com/vectorize-io/hindsight/blob/2b59d116d3905182fe575d5ec9aaa2fbf216a520/hindsight-docs/docs/developer/observations.mdx) | Commit-pinned documentation/source |
| HS-03 | [Hindsight reflection documentation](https://github.com/vectorize-io/hindsight/blob/2b59d116d3905182fe575d5ec9aaa2fbf216a520/hindsight-docs/docs/developer/reflect.mdx) | Commit-pinned documentation/source |
| HS-04 | [Hindsight installation documentation](https://github.com/vectorize-io/hindsight/blob/2b59d116d3905182fe575d5ec9aaa2fbf216a520/hindsight-docs/docs/developer/installation.md) | Commit-pinned documentation/source |
| HS-05 | [Hindsight decision-model documentation](https://hindsight.vectorize.io/developer/decision-models) | Access-date-only page |
| HS-06 | [Hindsight consolidation triage source](https://github.com/vectorize-io/hindsight/blob/2b59d116d3905182fe575d5ec9aaa2fbf216a520/hindsight-api-slim/hindsight_api/engine/consolidation/triage.py) | Commit-pinned documentation/source |
| HS-07 | [Hindsight retraction handling source](https://github.com/vectorize-io/hindsight/blob/2b59d116d3905182fe575d5ec9aaa2fbf216a520/hindsight-api-slim/hindsight_api/engine/reflect/retractions.py) | Commit-pinned documentation/source |

### BigBrain

| ID | Primary source | Inspected surface |
| --- | --- | --- |
| BB-BASELINE-01 | [BigBrain inspected implementation baseline](https://github.com/ewertonls/bigbrain/tree/4baf1c02472d497e6cd87ef82991387d99bb06f3) | Tree and 47 selected files; separate blob manifest |

### ai-memory

| ID | Primary source | Inspected surface |
| --- | --- | --- |
| AI-MEMORY-01 | [ai-memory README at the inspected comparison snapshot](https://github.com/akitaonrails/ai-memory/blob/10acfdf10f48b0e787ebb74f9fab0d04dc53624e/README.md) | README comparison only |

## Immutable repository snapshots

| Repository | Inspected commit | Provenance qualification |
| --- | --- | --- |
| [ace-agent/ace](https://github.com/ace-agent/ace/tree/82709de050e1db6e6ef2f07bcb0393560b94992a) | `82709de050e1db6e6ef2f07bcb0393560b94992a` | Inspected snapshot postdates reviewed paper v3; not asserted to be the exact experimental artifact. |
| [zjunlp/MemP](https://github.com/zjunlp/MemP/tree/3066a1b280a39c7433ae37d9a745861903a5d3c4) | `3066a1b280a39c7433ae37d9a745861903a5d3c4` | Inspected snapshot predates reviewed paper v4; not asserted to reproduce all v4 experiments. |
| [LeapLabTHU/ExpeL](https://github.com/LeapLabTHU/ExpeL/tree/e41ec9a24823e7b560c561ab191441b56d9bcefc) | `e41ec9a24823e7b560c561ab191441b56d9bcefc` | Observed upstream snapshot; exact paper-run provenance not established. |
| [zorazrw/agent-workflow-memory](https://github.com/zorazrw/agent-workflow-memory/tree/8c0ff8cd11d648c8fceb99e4e42f37e3b75381b1) | `8c0ff8cd11d648c8fceb99e4e42f37e3b75381b1` | Observed upstream snapshot; selected defaults may postdate the paper. |
| [vectorize-io/hindsight](https://github.com/vectorize-io/hindsight/tree/2b59d116d3905182fe575d5ec9aaa2fbf216a520) | `2b59d116d3905182fe575d5ec9aaa2fbf216a520` | Current selected documentation/source snapshot; distinct from the paper artifact. |
| [ewertonls/bigbrain](https://github.com/ewertonls/bigbrain/tree/4baf1c02472d497e6cd87ef82991387d99bb06f3) | `4baf1c02472d497e6cd87ef82991387d99bb06f3` | Implementation baseline; per-file blob manifest is architecture/SOURCE-BASELINE.json. |
| [akitaonrails/ai-memory](https://github.com/akitaonrails/ai-memory/tree/10acfdf10f48b0e787ebb74f9fab0d04dc53624e) | `10acfdf10f48b0e787ebb74f9fab0d04dc53624e` | README-only comparison snapshot. |

## Rechecking the evidence

Open the versioned paper or pinned file relevant to a claim; then use the associated research note for its interpretation and limits. Recheck live pages when their current behavior matters. Keep the five benchmark reports separate: task sets, models, success definitions, budgets and judges differ. The source notes record discrepancies rather than resolving them by assumption.

The provenance files intentionally contain no session-specific web-tool references. External links and immutable IDs remain usable outside this chat. The date records when this review accessed the source; it is not a guarantee that an unpinned page remains unchanged.
