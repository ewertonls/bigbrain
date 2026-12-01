---
kadai: task
id: "BB-0087"
title: "Inspect experience evidence and guidance receipts in Explorer"
status: "todo"
parent: BB-0063
depends_on: [BB-0083, BB-0066, BB-0051]
---
Users need to understand what was learned and why advice appeared without reading raw graphs. Add briefing, experience timeline, evidence and revision-specific application views using existing Explorer components.

Package INT-027 · F01, F03, F05, F09 · extended track.

## Implementation boundary

Activity is already paginated across sessions and retained in a bounded helper journal. Viewer.currentBinding and readVisible constrain access. The graph and session activity are insufficient to reconstruct authoritative execution history.

[cmd/bigbrain/ui.go](../../cmd/bigbrain/ui.go) · [cmd/bigbrain/activity.go](../../cmd/bigbrain/activity.go) · [cmd/bigbrain/web/explorer.js](../../cmd/bigbrain/web/explorer.js) · [cmd/bigbrain/explorer_panel.go](../../cmd/bigbrain/explorer_panel.go) · [plugins/bigbrain/hooks/workspace.js](../../plugins/bigbrain/hooks/workspace.js)

Keep the durable experience timeline in the store. Reuse Activity pagination and receipt links as navigation and existing shared handlers across supported surfaces. Expose read views before enabling mutations.

Outside this slice — a new frontend framework, decorative graphs as the primary workflow.

## Prerequisites

- BB-0083 · Demonstrate the qualified learning loop across two sessions.
- BB-0066 · Revise qualified knowledge and restore prior content safely.
- BB-0051 · Retain a paginated activity history across sessions.

## Acceptance criteria

- The displayed source/condition/revision matches the engine receipt.
- Seen/applied/result/utility are visibly distinct.
- Unbound workspace UI cannot become unintended global knowledge browsing.
- In the same-topic guidance fixture, only the qualified, current, compatible revision with all required facts can be recommended. Exercise an unreviewed candidate, a dispute, a superseded revision, incompatible context and a missing prerequisite. Preserve conditional or withheld status through this surface.
- The scoped read view distinguishes candidate from qualified, unknown from verified outcome, and explains retrieval fallback and omitted items.

## Verification

Use existing Explorer acceptance/browser and panel fixtures. Compare visible IDs, revisions, reasons and bytes with the CLI; traverse failure then rerun, application then assessment. Test stale/missing evidence, keyboard navigation, unbound models-only mode and an attempted cross-project read.

Existing checks to extend · [explorer.go](../../tests/acceptance/explorer.go) · [explorer.test.ts](../../plugins/bigbrain/tests/explorer.test.ts).

[Design scenarios E07, E10, E11, E13](../../docs/intelligence/evals/SCENARIOS.json). [Timeline and evidence](../../docs/intelligence/implementation/INTEGRATION-AND-UX.md#5-experience-timeline-flow) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).
