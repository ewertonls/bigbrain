---
kadai: task
id: "BB-0088"
title: "Deduplicate supported intent and outcome triggers"
status: "todo"
parent: BB-0064
depends_on: [BB-0083, BB-0066, BB-0041]
---
Repeated automatic hooks can duplicate evidence, inject the same context or spend uncontrolled model tokens. Use only supported host events for task-context refresh and post-result candidate preparation.

Package INT-030 · F01, F03, F05 · extended track.

## Implementation boundary

Both bundled command-hook manifests configure SessionStart, PreCompact and Stop. The Go deadline is two seconds within a three-second host timeout. Codex exposes userPromptSubmit in its app-server schema; actual payload delivery and pre-choice timing need a host fixture.

[plugins/bigbrain/hooks/codex.json](../../plugins/bigbrain/hooks/codex.json) · [plugins/bigbrain/hooks/hooks.json](../../plugins/bigbrain/hooks/hooks.json) · [cmd/bigbrain/hook.go](../../cmd/bigbrain/hook.go) · [cmd/bigbrain/automation.go](../../cmd/bigbrain/automation.go) · [cmd/bigbrain/activity.go](../../cmd/bigbrain/activity.go)

Enable only opt-in verified events with stable event/task/context/revision identities. Use the explicit post-intent skill as fallback, preserve existing continuity hooks and record verifier-backed results separately from Stop. Keep draft and saved-write retries bounded.

Outside this slice — spawning a local generative model, assuming future host events.

## Prerequisites

- BB-0083 · Demonstrate the qualified learning loop across two sessions.
- BB-0066 · Revise qualified knowledge and restore prior content safely.
- BB-0041 · Restore context at startup, resume and compaction.

## Acceptance criteria

- Unsupported task hooks fall back to the explicit skill path.
- Repeated host events do not inflate independent support or success counts.
- Automatic hooks respect their deadline and do not block normal agent work.
- In the same-topic guidance fixture, only the qualified, current, compatible revision with all required facts can be recommended. Exercise an unreviewed candidate, a dispute, a superseded revision, incompatible context and a missing prerequisite. Preserve conditional or withheld status through this surface.
- Show the source of effective configuration. Report disabled capture or preparation separately from authorized work still pending.

## Verification

In disposable profiles record host build, input, trust, output visibility and ordering for each enabled trigger. Drive duplicate delivery, missing task identity, stopped daemon and interrupted work. Verify latency, bounded queues and no false application, outcome or model invocation.

Existing checks to extend · [hook_test.go](../../cmd/bigbrain/hook_test.go) · [plugin.go](../../tests/acceptance/plugin.go).

[Design scenarios E03, E06, E08, E12](../../docs/intelligence/evals/SCENARIOS.json). [Host trigger policy](../../docs/intelligence/implementation/RETRIEVAL-AND-APPLICABILITY.md#trigger-behavior) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

[CLI and review workflow](../../docs/intelligence/implementation/INTEGRATION-AND-UX.md) · [Learning lifecycle](../../docs/intelligence/implementation/LEARNING-LOOP.md).
