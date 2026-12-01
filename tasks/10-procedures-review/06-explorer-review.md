---
kadai: task
id: "BB-0092"
title: "Review exact revision changes and public projections in Explorer"
status: "todo"
parent: BB-0063
depends_on: [BB-0081, BB-0072, BB-0087, BB-0085, BB-0084]
---
Reviewers need concrete changes and scope consequences before qualifying or transferring knowledge. Render candidate evidence, exact revision diff, applicability changes and per-item review results.

Package INT-028 · F04, F05, F06, F07, F08 · extended track.

## Implementation boundary

Handoff review uses selected revisions and per-item outcomes. The browser validates origin/token and the panel pins writable review mode to its session.

[cmd/bigbrain/ui.go](../../cmd/bigbrain/ui.go) · [cmd/bigbrain/explorer_panel.go](../../cmd/bigbrain/explorer_panel.go) · [cmd/bigbrain/web/review.js](../../cmd/bigbrain/web/review.js) · [plugins/bigbrain/hooks/review.js](../../plugins/bigbrain/hooks/review.js) · [cmd/bigbrain/handoff_save.go](../../cmd/bigbrain/handoff_save.go)

Call the same daemon commands from both views. Show changed conditions, evidence and expected revision before review. Keep batch outcomes per item and surface selection errors without dropping the remaining review context.

Outside this slice — duplicating domain policy in browser code, automatic approval of visible candidates.

## Prerequisites

- BB-0081 · Interpret recorded disputes, context splits and supersession for advice.
- BB-0072 · Publish exactly the reviewed public fields of one revision.
- BB-0087 · Inspect experience evidence and guidance receipts in Explorer.
- BB-0085 · Represent reviewed procedures with parameters and stopping checks.
- BB-0084 · Apply scoped explicit preferences and preserve corrections.

## Acceptance criteria

- A stale review cannot overwrite an intervening revision.
- Bulk action reports each item outcome and never fabricates atomicity.
- Transfer preview contains exactly the fields the daemon publishes.
- In the same-topic guidance fixture, only the qualified, current, compatible revision with all required facts can be recommended. Exercise an unreviewed candidate, a dispute, a superseded revision, incompatible context and a missing prerequisite. Preserve conditional or withheld status through this surface.

## Verification

Race two reviewers, preview the exact public projection, submit a mixed-success batch and replay a lost acknowledgement. Check stale/error/focus states and partial results. Compare UI and CLI review failures, check an unbound or read-only panel cannot mutate, and inspect the target view for private fields.

Existing checks to extend · [ui_test.go](../../cmd/bigbrain/ui_test.go) · [explorer.test.ts](../../plugins/bigbrain/tests/explorer.test.ts) · [explorer.go](../../tests/acceptance/explorer.go).

[Design scenarios E09, E11, E12, E14, E15, E17](../../docs/intelligence/evals/SCENARIOS.json). [Interactive review](../../docs/intelligence/implementation/INTEGRATION-AND-UX.md#6-lessons-queue-and-review) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

[Migration and replay](../../docs/intelligence/implementation/MIGRATION-AND-COMPATIBILITY.md).
