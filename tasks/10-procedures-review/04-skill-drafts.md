---
kadai: task
id: "BB-0090"
title: "Export a deterministic Markdown skill draft from a reviewed procedure"
status: "todo"
parent: BB-0063
depends_on: [BB-0085, BB-0072]
---
A portable instruction artifact lets useful procedures reach compatible hosts without new execution machinery. Render a reviewed procedure into a Markdown skill draft with conditions, steps, checks and provenance.

Package INT-026 · F04, F08 · extended track.

## Implementation boundary

Packaged skills are static Markdown instructions and the CLI already has local binding. There is no existing revision-aware generator; an export should use the structured procedure and public projection.

[cmd/bigbrain/main.go](../../cmd/bigbrain/main.go) · [plugins/bigbrain/skills/recall/SKILL.md](../../plugins/bigbrain/skills/recall/SKILL.md) · [integrations/README.md](../../integrations/README.md)

Use portable Markdown with an exact revision and explicit output destination. Keep source-local and approved portable exports distinct. Require scoped support from attributable applications before calling a procedure validated.

Outside this slice — automatic host installation, executable generated scripts.

## Prerequisites

- BB-0085 · Represent reviewed procedures with parameters and stopping checks.
- BB-0072 · Publish exactly the reviewed public fields of one revision.

## Acceptance criteria

- Repeated export of one revision is deterministic.
- Export contains no unapproved private data and names its exact source revision.
- Export writes files only; it does not install, launch or execute generated commands.
- In the same-topic guidance fixture, only the qualified, current, compatible revision with all required facts can be recommended. Exercise an unreviewed candidate, a dispute, a superseded revision, incompatible context and a missing prerequisite. Preserve conditional or withheld status through this surface.
- Document the supported host mapping. When the host format cannot preserve conditions, checks or provenance, export the portable Markdown draft with those fields intact.

## Verification

Export a fixed revision twice to clean directories and compare bytes, including placeholders, checks, hazards and provenance. Refuse unreviewed/retired revisions for a new recommended skill, reject a path escape and inspect the portable export from a second project for private data. Verify no host install or process launch.

Existing checks to extend · [main_test.go](../../cmd/bigbrain/main_test.go) · [agents.go](../../tests/acceptance/agents.go).

[Design scenarios E09, E17](../../docs/intelligence/evals/SCENARIOS.json). [Skill drafts](../../docs/intelligence/product/FEATURES.md#f08-skill-distillation) · [Public projection](../../docs/intelligence/implementation/LEARNING-LOOP.md#11-cross-project-release) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

[CLI and review workflow](../../docs/intelligence/implementation/INTEGRATION-AND-UX.md) · [Connected producer contract](../../docs/intelligence/prompts/LEARNING-PRODUCER.md).
