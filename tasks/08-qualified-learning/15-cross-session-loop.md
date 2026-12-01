---
kadai: task
id: "BB-0083"
title: "Demonstrate the qualified learning loop across two sessions"
status: "todo"
parent: BB-0061
depends_on: [BB-0080, BB-0079, BB-0031]
---
Separate primitives are insufficient unless an agent uses them at the right points in a task. Extend the portable recall/checkpoint skill path to request advice after intent is known.

Package INT-016 · F01, F02, F03, F09 · core track.

## Implementation boundary

The packaged skills call query/context and save reviewed handoffs. Hook continuity can restore seeds, but only the task-aware caller knows the new goal. Existing learning acceptance ends at scoped feedback/reconciliation.

[plugins/bigbrain/skills/recall/SKILL.md](../../plugins/bigbrain/skills/recall/SKILL.md) · [plugins/bigbrain/skills/checkpoint/SKILL.md](../../plugins/bigbrain/skills/checkpoint/SKILL.md) · [cmd/bigbrain/hook.go](../../cmd/bigbrain/hook.go) · [tests/acceptance/learning.go](../../tests/acceptance/learning.go) · [tests/acceptance/agents.go](../../tests/acceptance/agents.go)

Use explicit CLI plus portable recall/checkpoint skills. The first demonstration stays within one project, works with text fallback, and needs neither an installed model nor a synthesis worker. Exercise handoff/compaction regressions with make test-learning and make test-integration.

Outside this slice — invented host task hooks, claiming universal performance gains from a demo.

## Prerequisites

- BB-0080 · Render bounded advice and actionable reasons to abstain.
- BB-0079 · Verify crash recovery, tombstones and scoped deletion.
- BB-0031 · Verify that one agent can resume another agent’s work.

## Acceptance criteria

- Guidance precedes the consequential choice, not only session startup.
- A complete observed-result loop works without a resident synthesis worker.
- Existing handoff/compaction flows still pass their meaningful acceptance checks.
- In the same-topic guidance fixture, only the qualified, current, compatible revision with all required facts can be recommended. Exercise an unreviewed candidate, a dispute, a superseded revision, incompatible context and a missing prerequisite. Preserve conditional or withheld status through this surface.
- Inspection after restart ties the actual action to the selected revision and the observed result to the target execution. Seen/skipped and the overall task result alone contribute zero verified uses.

## Verification

In a disposable project, session A records a relocated native package failing, a corrected passing rerun and their check receipts. The connected agent drafts a narrow check and a review qualifies rev 1. Restart. Session B declares a different dynamic-native task, receives rev 1 before choosing its approach, applies it, executes the target check and attaches the observed result. Replay with the same keys. A static build abstains, unknown linkage requests that fact, and an unresolved dispute withholds direct advice. Inspect all receipts after reopen.

Existing checks to extend · [learning.go](../../tests/acceptance/learning.go) · [agents.go](../../tests/acceptance/agents.go).

[Design scenarios E01, E04, E06, E08](../../docs/intelligence/evals/SCENARIOS.json). [Vertical demonstration](../../docs/intelligence/implementation/LEARNING-LOOP.md#12-what-constitutes-completion) · [Agent workflow](../../docs/intelligence/implementation/INTEGRATION-AND-UX.md#3-agent-workflow-and-lifecycle) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

[Evaluation methodology](../../docs/intelligence/evals/EVALUATION-PLAN.md).
