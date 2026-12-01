# Integration findings

This audit compares the kit with the repository at documentation intake, `4f03facdf28bc45e65be7931b0bc2e4af64f3068`. Four independent read-only reviews covered research, architecture, contracts/evaluation and Kadai. The coordinator reconciled their findings in the permanent specifications. Per-file dispositions and SHA-256 values are in the [coverage matrix](COVERAGE.md) and [inventory](INVENTORY.json).

## Research and provenance

All five analyses retain their mechanisms, inspected code, experiments, proposed adaptations and failure cases. The synthesis retains the comparative decisions, evaluation ladder and nine-capability mapping. The short witnesses below identify findings whose loss would materially change the recommendations.

| Study | Evidence retained | Consequence for BigBrain |
| --- | --- | --- |
| [ExpeL](../research/EXPEL.md) | HotpotQA 28→39 and ALFWorld 40→59 in the reported comparison. More tokens were used and a reflection ablation harmed performance. | Contrast failure and checked correction. Keep retrieval scores, use, support and utility separate. |
| [ACE](../research/ACE.md) | The reported 42.4→57.2 AppWorld result averages four metrics. Adaptation and serving costs differ; additions-only inspected code qualifies the paper’s account of editing. | Review small attributable changes, retain immutable revisions and measure the whole cost. |
| [MemP](../research/MEMP.md) | ALFWorld 42.14→77.86 alongside TravelPlanner hard-constraint performance of 12.88→9.76 in the reported settings. | Keep the procedure and a concrete case, record failures and measure constraints independently of aggregate success. |
| [Agent Workflow Memory](../research/AGENT-WORKFLOW-MEMORY.md) | WebArena 23.5→35.5 in the paper versus 35.6 in the README; Mind2Web step success 36.2→45.1 versus whole-task success 2.0→4.8. Selection and task order affect conclusions. | Parameterize steps, verify preconditions and evaluate whole tasks. Procedure composition remains future work. |
| [Hindsight](../research/HINDSIGHT.md) | LongMemEval-S 39.0→83.6 with an LLM judge; LoCoMo descriptions differ, budgets are underspecified, and paper and later implementation taxonomies differ. | Keep evidence distinct from interpretation, track local retractions, and expose scoped preferences and gaps. |

These are author-reported results in their respective settings. The source review did not reproduce benchmarks, run upstream code or establish gains for coding agents. The research ledger retains 31 entries, comprising five versioned papers, 23 Git-pinned entries and three access-date-only sources. Seven repository snapshots retain the distinction between paper and implementation dates. All 34 local claim locations resolve to the responsible passage or source manifest. All 47 BigBrain blobs and the recorded tree resolve in Git at `4baf1c02472d497e6cd87ef82991387d99bb06f3`. The upstream papers, datasets and full repositories are external to this repository. [Original review scope and pin policy](../research/SOURCES.md) · [Comparison](../research/SYNTHESIS.md)

## Architecture, privacy and diagrams

The original audit describes the historical checkout. Twelve of its 47 source paths have changed at documentation intake, including context/handoff/hooks, the model catalog, integrations, roadmap, README and two phase 07 records. The reconciled checkout already has multilingual, English and code Blink, calibrated fallbacks and the bounded activity journal. Raw recall, existing v1 receipts, unknown legacy values and independent publications are compatibility commitments. [Reviewed checkout](../README.md#reviewed-checkout) · [Historical audit](../architecture/CURRENT-BASELINE.md)

The architecture review traced the OS-account boundary, reserved relationship types, visible retrieval, publication, feedback, reconciliation, strict request parsing, additive response parsing, byte limits and hook deadlines to their owning code. The user or authorized scoped reviewer qualifies revision 1 before an application can name it. An automatic qualification rule requires separate evaluation. Global publication always requires review of the precise public projection. Private IDs, local counters and invalidations cannot influence another project's ranking, coverage, fingerprints or explanations. [Trust and authority](../architecture/TARGET-ARCHITECTURE.md#trust-boundaries) · [Initial qualification](../implementation/LEARNING-LOOP.md#6-qualify-a-lesson) · [Transfer](../implementation/LEARNING-LOOP.md#11-cross-project-release)

The seven diagrams cover layers, learning, transfer, runtime boundaries, lifecycle, retrieval and delivery. Diagrams 02, 03, 05, 06 and 07 changed to show initial qualification, separate review of public fields, reviewed disputes, bounded refill and the actual native dependency branches. A known unresolved conflict suppresses direct advice. A bounded search never claims exhaustive absence. The rank-and-fit step preserves the 8,192 UTF-8 byte and five-item defaults. A failed milestone remains open for correction and retest. Rendering the inherited SVGs for 01 and 04 exposed an incorrect viewport that clipped layers and runtime nodes. Both assets were regenerated from their unchanged DOT. All seven DOT/SVG visible edge sets were compared (4, 8, 9, 11, 10, 13 and 16 edges). The sources are editable in Mermaid and DOT; SVG is rendered from DOT. [Diagrams and reproduction command](../diagrams/README.md)

## Contracts and evaluation

The schema, all four example files and the scenario catalog match the kit byte-for-byte. An independent Ajv 8.12.0 Draft 2020-12 run with ajv-formats 2.1.1 accepted 15 records (eight origin, one request, six target), verified ten date-time fields with an invalid timestamp control and rejected N01–N05 at their intended constraints. The public-revision fixture belongs to phase 09; phase 08 uses local, live supporting evidence. The schema alone cannot enforce scope, truthful evidence, total recursive input bounds, legal transitions or domain authority. BB-0067 owns storage/wire framing, BB-0070 owns bounded predicate semantics, and BB-0084/0085 own specialized preference/procedure payloads. [Domain contracts](../contracts/README.md)

E01–E24 retain setup, actions, expected and forbidden outcomes. A0–A4 comparisons use family and temporal holdouts, score-before-learning, all-assigned denominators, per-constraint reporting, cost accounting and family-level uncertainty. Frozen and online protocols are separate. The 20% relative, two-percentage-point, 500 ms and 4 GiB figures remain proposed targets. E05 spans core conflict withholding and later supersession; E08 spans explicit fallback and host/resource work; E23 spans live read gates and proactive staleness. E18 composition has no required release implementation. [Methodology and thresholds](../evals/EVALUATION-PLAN.md) · [Scenarios](../evals/SCENARIOS.json)

## Native task reconciliation

The task reviewer compared all 34 Markdown cards with the logical catalog, including scope, features, dependencies, exclusions, acceptance, scenarios and completion evidence. The review then compared those requirements with the 33 native children and four milestones. Each unsplit implementation card retained the original acceptance and exclusions. INT-008's CLI flags, stable saved request, second-process replay and JSON stdout are distributed across BB-0071, BB-0073 and BB-0077. INT-010 can run its pure evaluator after the contract spike in parallel with migration. Revision 1 precedes application. Deferred BB-0089, BB-0093 and BB-0094 stay outside every required milestone's prerequisite closure. Phase 04 completed learning tasks remain valid historical foundations. [Native map](../README.md#task-map)

In addition to replacing missing local document references, the reconciliation made these original requirements explicit in their owners:

| Native task | Requirement restored or clarified |
| --- | --- |
| [BB-0067](../../../tasks/08-qualified-learning/02-learning-contract.md) | Freeze transitions, correction versus rerun, local/public qualification and condition semantics in the design decision. |
| [BB-0072](../../../tasks/09-revision-transfer/04-structured-publication.md) | Exclude private provenance and statistics from every public projection. |
| [BB-0075](../../../tasks/08-qualified-learning/11-candidate-validation.md) | Identify native extractive consolidation as the comparison baseline. |
| [BB-0087](../../../tasks/10-procedures-review/05-explorer-read.md) | Display qualification, unknown outcome, fallback and omissions. |
| [BB-0088](../../../tasks/11-intelligence-release/01-hook-adapters.md) | Expose effective configuration source and distinguish disabled from pending. |
| [BB-0089](../../../tasks/10-procedures-review/03-inferred-preferences.md) | Store alternative explanations and support accept, narrow and dismiss. |
| [BB-0090](../../../tasks/10-procedures-review/04-skill-drafts.md) | Document host compatibility and fall back to portable Markdown without losing required metadata. |

## Package presentation and historical validation

The delivery manifest verified all 162 listed hashes and lengths. The inventory also records the manifest and two unlisted Finder metadata files, which explain the sole original package-validator membership error. The original 59 Markdown-derived pages and generated overview were independently reproduced byte-for-byte in memory. The overview drew its research, feature, vision and phase content from the sources. Its stylesheet and rendering tools supplied presentation. Seven PNGs derive from DOT and the contact sheet is a thumbnail composite. No distinct technical requirement depended on retaining these files. [Artifact-level dispositions](COVERAGE.md)

The original structural validator checked 2,742 references. Its author recorded a corrected fictional relocation fixture covering clean-directory launch, removal of development library paths, dependency resolution and a functional smoke check. Original HTML browser visual QA and Mermaid rendering were unavailable. The kit recorded diagram visual inspection and structural checks, with no BigBrain build, new native task validation, host execution or empirical benchmark. The repository checks for this integration are recorded separately. [Repository verification](README.md)
