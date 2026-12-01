---
kadai: task
id: "BB-0097"
title: "Verify native installation, upgrade and release evidence"
status: "todo"
parent: BB-0064
depends_on: [BB-0095, BB-0096, BB-0092, BB-0090, BB-0084, BB-0088, BB-0050]
---
The differential only matters if a user can install and operate it without managing a new stack. Validate the native bundle on clean supported machines without a compiler or Docker runtime.

Package INT-034 · F01, F02, F03, F04, F05, F06, F07, F08, F09 · extended track.

## Implementation boundary

The macOS arm64 package target bundles the native library and relative rpath. Existing acceptance exercises CLI/daemon and plugin continuity. Target coverage must be demonstrated per actual distribution.

[Makefile](../../Makefile) · [scripts/download-ladybug.sh](../../scripts/download-ladybug.sh) · [tests/acceptance/main.go](../../tests/acceptance/main.go) · [tests/acceptance/plugin.go](../../tests/acceptance/plugin.go) · [integrations/README.md](../../integrations/README.md)

Ship only verified surfaces and label measured performance, unsupported platforms, inconclusive experiments and optional tracks explicitly. Document operating policy, upgrade and rollback. External release/publishing requires a separate request.

Outside this slice — publishing or pushing without separate authorization, making optional queue/MCP/inference required.

## Prerequisites

- BB-0095 · Measure cold, warm and degraded local advice costs.
- BB-0096 · Compare frozen and sequential learning on held-out tasks.
- BB-0092 · Review exact revision changes and public projections in Explorer.
- BB-0090 · Export a deterministic Markdown skill draft from a reviewed procedure.
- BB-0084 · Apply scoped explicit preferences and preserve corrections.
- BB-0088 · Deduplicate supported intent and outcome triggers.
- BB-0050 · Verify offline installation and continuity across sessions.

## Acceptance criteria

- Existing data, receipts, handoffs and scoped retrieval survive the upgrade checks.
- The release demo shows evidence, qualification, pre-task advice, application and measured result.
- Every advertised feature is backed by implemented behavior or explicitly labeled unavailable.
- In the same-topic guidance fixture, only the qualified, current, compatible revision with all required facts can be recommended. Exercise an unreviewed candidate, a dispute, a superseded revision, incompatible context and a missing prerequisite. Preserve conditional or withheld status through this surface.

## Verification

Test on clean supported targets from a copied bundle offline with a v8 fixture and old successful/deleted receipts. Demonstrate the full cross-session loop, structured transfer, skill export, fallback and isolated local results. Exercise backup/restore with a matching older runtime. Publish the coverage matrix in repository documentation and record untested environments.

Existing checks to extend · [verify-foundation.sh](../../scripts/verify-foundation.sh) · [integration.go](../../tests/acceptance/integration.go) · [plugin.go](../../tests/acceptance/plugin.go).

[Design scenarios E01, E08, E09, E17, E20, E21, E22, E23, E24](../../docs/intelligence/evals/SCENARIOS.json). [Release gates](../../docs/intelligence/implementation/MIGRATION-AND-COMPATIBILITY.md#7-upgrade-and-rollback-validation) · [Experiment design](../../docs/intelligence/evals/EVALUATION-PLAN.md#6-frozen-and-online-learning-are-different-experiments) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

[CLI and review workflow](../../docs/intelligence/implementation/INTEGRATION-AND-UX.md) · [Product demonstration](../../docs/intelligence/product/VISION.md).
