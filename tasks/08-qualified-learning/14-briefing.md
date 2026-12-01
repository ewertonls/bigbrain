---
kadai: task
id: "BB-0080"
title: "Render bounded advice and actionable reasons to abstain"
status: "done"
parent: BB-0061
depends_on: [BB-0078, BB-0040]
---
A large or truncated context can erase the conditions that make a recommendation valid. Render aligned plain-text and structured guidance with visible IDs/revisions, conditions and gaps. Deliver the operation through the canonical CLI and daemon so the next slice can exercise it.

Package INT-015 · F03, F09 · core track.

## Implementation boundary

projectContext counts emitted UTF-8 content and clips excerpts on rune boundaries. Emission can produce an activity event. Advice preview/selection needs an independently read-only path.

[cmd/bigbrain/context.go](../../cmd/bigbrain/context.go) · [cmd/bigbrain/activity.go](../../cmd/bigbrain/activity.go) · [internal/protocol/protocol.go](../../internal/protocol/protocol.go) · [cmd/bigbrain/main.go](../../cmd/bigbrain/main.go)

Cap rendered content at 8,192 bytes, five items, 1,200 bytes of text and 350 of source per item. Include headings/attribution in the total. Keep each action with its conditions, hazard and verification. Return the minimum bytes for an impossible skeleton.

Outside this slice — equating bytes with model tokens, LLM-generated briefing prose inside the daemon.

## Prerequisites

- BB-0078 · Select qualified advice and explain conflicts before ranking.
- BB-0040 · Return bounded, cited context and a recall receipt.

## Acceptance criteria

- Output respects the selected content-byte budget without broken Unicode.
- A conflict pair or inseparable condition is included together or explicitly omitted.
- Read-only advice does not update activation or outcome counters.
- In the same-topic guidance fixture, only the qualified, current, compatible revision with all required facts can be recommended. Exercise an unreviewed candidate, a dispute, a superseded revision, incompatible context and a missing prerequisite. Preserve conditional or withheld status through this surface.

## Verification

Compare the text and JSON selections and reason codes. Test exact fit, multibyte/escaped fields, a too-small skeleton and one byte short on a hazard with an exclusion or a conflict pair. Record bytes of the declared representation and verify counts and last emission are unchanged.

Existing checks to extend · [plugin_test.go](../../cmd/bigbrain/plugin_test.go) · [activity_test.go](../../cmd/bigbrain/activity_test.go).

[Design scenarios E07, E08, E19](../../docs/intelligence/evals/SCENARIOS.json). [Briefing and byte budget](../../docs/intelligence/implementation/RETRIEVAL-AND-APPLICABILITY.md#byte-budget-behavior) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

[CLI and review workflow](../../docs/intelligence/implementation/INTEGRATION-AND-UX.md#4-task-briefing-flow).

<!-- kadai:log:start -->

## Log

### 2026-11-30T23:01:39-03:00

BB-0078 already preserves full conditions and a 12-byte minimum. This slice adds per-item text/source caps, an actionable next check, complete visible reconciliation endpoints, measurable omissions and coverage status; native CLI checks must compare actual bytes and unchanged emission/usage state.

### 2026-11-30T23:04:16-03:00

Native protocol/store race x3 and go vet passed. Tested exactly 1,200 bytes of action and verification, 350-byte Unicode source cap, one byte below an indivisible conflict, and INCOMPLETE versus completed search. The renderer reserves space for visible omission reasons and returns their minimum byte count. E2E checks compare plain bytes against JSON and the prior activity/recall receipts.

### 2026-11-30T23:05:08-03:00

Final review covered malformed multi-claim imports truncated by the conflict scan; the entire partial review is withheld. Native exact fit, one byte short, impossible skeleton, unchanged real recall/activity receipts, Blink Portuguese paraphrase, make test test-experience test-integration, vet and focused protocol/store race x3 passed on macOS arm64.

<!-- kadai:log:end -->
