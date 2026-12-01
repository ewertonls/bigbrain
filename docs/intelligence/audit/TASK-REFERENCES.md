# Native card references at documentation integration

The 37 phase 08–11 records were reviewed against the original requirements. The table lists edits relative to intake. Each destination is the card itself, which also links to its existing code seams, fixtures and scenario IDs. The original [logical-to-native map](../README.md#task-map) gives the relationship to all 34 kit tasks.

| Task | Added durable specification or restored requirement |
| --- | --- |
| [BB-0067](../../../tasks/08-qualified-learning/02-learning-contract.md) | [Data boundaries and invariants](../architecture/TARGET-ARCHITECTURE.md#4-minimal-data-boundaries) · [Decision rationale](../architecture/DECISIONS.md#storage-representation) · [Record schema](../contracts/schemas/learning-contract.schema.json) · [Negative fixtures](../contracts/examples/invalid-examples.json) · Transition, correction, qualification and predicate decisions |
| [BB-0071](../../../tasks/08-qualified-learning/05-experience-capture.md) | [Illustrative record schema](../contracts/schemas/learning-contract.schema.json) · [CLI and review workflow](../implementation/INTEGRATION-AND-UX.md) |
| [BB-0073](../../../tasks/08-qualified-learning/06-attempt-outcomes.md) | [CLI and review workflow](../implementation/INTEGRATION-AND-UX.md) |
| [BB-0077](../../../tasks/08-qualified-learning/07-application-receipts.md) | [Data boundaries and invariants](../architecture/TARGET-ARCHITECTURE.md#9-outcomes-and-support) · [CLI and review workflow](../implementation/INTEGRATION-AND-UX.md) |
| [BB-0070](../../../tasks/08-qualified-learning/09-applicability.md) | [Illustrative record schema](../contracts/schemas/learning-contract.schema.json) |
| [BB-0074](../../../tasks/08-qualified-learning/10-evidence-bundle.md) | [ExpeL on contrastive evidence](../research/EXPEL.md#42-prioritize-contrastive-evidence) · [ACE on proposed edits](../research/ACE.md#42-treat-generated-changes-as-proposals) · [Connected producer contract](../prompts/LEARNING-PRODUCER.md) |
| [BB-0075](../../../tasks/08-qualified-learning/11-candidate-validation.md) | [Connected producer contract](../prompts/LEARNING-PRODUCER.md) · Extractive baseline identification |
| [BB-0076](../../../tasks/08-qualified-learning/12-qualification.md) | [Decision rationale](../architecture/DECISIONS.md#admission-and-review-policy) |
| [BB-0080](../../../tasks/08-qualified-learning/14-briefing.md) | [CLI and review workflow](../implementation/INTEGRATION-AND-UX.md#4-task-briefing-flow) |
| [BB-0083](../../../tasks/08-qualified-learning/15-cross-session-loop.md) | [Evaluation methodology](../evals/EVALUATION-PLAN.md) |
| [BB-0066](../../../tasks/09-revision-transfer/01-revision-rollback.md) | [ACE on guarded revisions](../research/ACE.md#44-revision-discipline-protects-accumulated-expertise) · [MemP on reversible revisions](../research/MEMP.md#53-revision-should-be-reversible) |
| [BB-0082](../../../tasks/09-revision-transfer/03-evidence-staleness.md) | [Hindsight on derived knowledge](../research/HINDSIGHT.md#2-treat-derived-knowledge-as-dependent-data) |
| [BB-0072](../../../tasks/09-revision-transfer/04-structured-publication.md) | Public allowlist excludes private provenance and statistics |
| [BB-0086](../../../tasks/09-revision-transfer/05-target-results.md) | [Data boundaries and invariants](../architecture/TARGET-ARCHITECTURE.md#10-scope-transfer-and-retraction) |
| [BB-0091](../../../tasks/09-revision-transfer/06-transfer-evaluation.md) | [Product demonstration](../product/VISION.md) |
| [BB-0085](../../../tasks/10-procedures-review/01-procedures.md) | [MemP procedure representation](../research/MEMP.md#4-proposed-representation-for-bigbrain) · [Agent Workflow Memory procedure model](../research/AGENT-WORKFLOW-MEMORY.md#4-proposed-bigbrain-procedure-model) |
| [BB-0084](../../../tasks/10-procedures-review/02-preferences.md) | [CLI and review workflow](../implementation/INTEGRATION-AND-UX.md#10-settings-and-effective-policy) |
| [BB-0089](../../../tasks/10-procedures-review/03-inferred-preferences.md) | [Hindsight on scoped defaults](../research/HINDSIGHT.md#4-model-preferences-as-scoped-defaults) · Alternative explanations and review outcomes |
| [BB-0090](../../../tasks/10-procedures-review/04-skill-drafts.md) | [CLI and review workflow](../implementation/INTEGRATION-AND-UX.md) · [Connected producer contract](../prompts/LEARNING-PRODUCER.md) · Host compatibility and portable fallback |
| [BB-0087](../../../tasks/10-procedures-review/05-explorer-read.md) | Visible qualification, unknowns, fallback and omissions |
| [BB-0092](../../../tasks/10-procedures-review/06-explorer-review.md) | [Migration and replay](../implementation/MIGRATION-AND-COMPATIBILITY.md) |
| [BB-0088](../../../tasks/11-intelligence-release/01-hook-adapters.md) | [CLI and review workflow](../implementation/INTEGRATION-AND-UX.md) · [Learning lifecycle](../implementation/LEARNING-LOOP.md) · Effective settings and disabled/pending states |
| [BB-0095](../../../tasks/11-intelligence-release/03-resource-envelope.md) | [Decision rationale](../architecture/DECISIONS.md#performance-envelope) |
| [BB-0096](../../../tasks/11-intelligence-release/04-behavioral-evaluation.md) | [Comparative results and evaluation ladder](../research/SYNTHESIS.md#8-a-practical-evaluation-ladder) |
| [BB-0097](../../../tasks/11-intelligence-release/05-release-evidence.md) | [CLI and review workflow](../implementation/INTEGRATION-AND-UX.md) · [Product demonstration](../product/VISION.md) |

These records already had sufficient durable references and requirements: [BB-0065](../../../tasks/08-qualified-learning/01-baseline.md), [BB-0068](../../../tasks/08-qualified-learning/03-evaluation-fixtures.md), [BB-0069](../../../tasks/08-qualified-learning/04-migration-capabilities.md), [BB-0079](../../../tasks/08-qualified-learning/08-recovery-deletion.md), [BB-0078](../../../tasks/08-qualified-learning/13-advice-selection.md), [BB-0061](../../../tasks/08-qualified-learning/phase.md), [BB-0081](../../../tasks/09-revision-transfer/02-reconciliation.md), [BB-0062](../../../tasks/09-revision-transfer/phase.md), [BB-0094](../../../tasks/10-procedures-review/07-mcp-parity.md), [BB-0063](../../../tasks/10-procedures-review/phase.md), [BB-0093](../../../tasks/11-intelligence-release/02-leased-jobs.md), [BB-0064](../../../tasks/11-intelligence-release/phase.md).

The completed phase 04 milestone and BB-0027 through BB-0030 were also checked against [shipped learning behavior](../../ARCHITECTURE.md#learning-and-the-memory-lifecycle).
