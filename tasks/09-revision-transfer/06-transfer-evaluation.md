---
kadai: task
id: "BB-0091"
title: "Demonstrate qualified transfer to a different project"
status: "done"
parent: BB-0062
depends_on: [BB-0081, BB-0086, BB-0083, BB-0068]
---
Reusing an exact past answer does not prove a transferable lesson. Use different source and target projects/tasks while preserving relevant conditions.

Package INT-022 · F02, F03, F04, F07, F09 · extended track.

## Implementation boundary

verifyLearning checks an approved global text, a project-specific applies edge and counterevidence. It does not measure applicability or target-specific verification on held-out work.

[tests/acceptance/learning.go](../../tests/acceptance/learning.go) · [tests/acceptance/agents.go](../../tests/acceptance/agents.go) · [tests/acceptance/memory.go](../../tests/acceptance/memory.go)

Transfer the clean-directory verification principle. Gate platform-specific commands on the target facts. Use actual separate task instances and record the observed limitations of a small demonstration.

Outside this slice — treating a same-repository replay as held-out transfer.

## Prerequisites

- BB-0081 · Interpret recorded disputes, context splits and supersession for advice.
- BB-0086 · Keep global-lesson applications and their outcomes project-local.
- BB-0083 · Demonstrate the qualified learning loop across two sessions.
- BB-0068 · Freeze evaluation partitions and build invariant fixtures.

## Acceptance criteria

- Transfer works through reviewed global content without raw source access.
- Wrong-context transfer is withheld or clearly conditional.
- Results state model, task set, budgets and limitations rather than a generalized intelligence claim.
- In the same-topic guidance fixture, only the qualified, current, compatible revision with all required facts can be recommended. Exercise an unreviewed candidate, a dispute, a superseded revision, incompatible context and a missing prerequisite. Preserve conditional or withheld status through this surface.

## Verification

Use two private projects with different libraries and a third incompatible target. Score target checks before recording their results. Produce reviewed public projection, briefing receipts, scoped outcomes and a counterexample leading to a narrower revision. Audit holdout access and compare hard constraints independently of time.

Existing checks to extend · [learning.go](../../tests/acceptance/learning.go) · [agents.go](../../tests/acceptance/agents.go).

[Design scenarios E01, E04, E05, E09, E10, E24](../../docs/intelligence/evals/SCENARIOS.json). [Public projection](../../docs/intelligence/implementation/LEARNING-LOOP.md#11-cross-project-release) · [Experiment design](../../docs/intelligence/evals/EVALUATION-PLAN.md#6-frozen-and-online-learning-are-different-experiments) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

[Product demonstration](../../docs/intelligence/product/VISION.md).

## Terminal acceptance

On macOS arm64, the training program failed to load its private library after relocation. Including the library made the same check pass. A reviewed public warning and a Darwin-specific inspection recipe reached B before its decision. C's statically linked dependency produced two context mismatches. The briefing omitted both commands. [Frozen protocol](../../docs/intelligence/evals/evidence/BB-0091-protocol.md) · [Recorded run, approvals, decisions, scores and receipts](../../docs/intelligence/evals/evidence/BB-0091-transfer.json)

| Target | Actual decision | Initial evaluator | Calibrated evaluator |
| --- | --- | --- | --- |
| Aurora, dynamic application library | Applied public revision 1 and verified its installed loader path | 1/8. The sandbox blocked the system tool dispatcher before the package could be checked. | 8/8 with the exact same delivered script |
| Birch, static application library | Skipped the withheld warning and verified its standalone executable | 8/8 | 8/8 with the exact same delivered script |

The calibrated evaluator read the system Xcode license plist and tested the tool dispatcher before running either submission. Each project retained both executions. The second B execution supplied one verified application and unknown usefulness. C's successful execution supplied zero applications of the skipped advice. An independently run system-library counterexample narrowed the origin's r2. B and C kept byte-identical packets across the origin change and restart.

Both decisions used a single hosted Codex turn with the requested model `gpt-6.2-astra` and low reasoning. The CLI reported 5,358 input and 554 output tokens for B and 5,145 input and 326 output tokens for C. It reported no tool action. The action process failed the private-read and subprocess canaries as intended. The host did not expose its internal model revision or full tool inventory. The two assignments demonstrate scoped transfer on this platform. They do not estimate the gain over a no-memory baseline.

For an offline regrade on this host, build the CLI, initialize disposable targets, and install the saved original responses as follows.

```sh
trial=$(mktemp -d)
python3 tests/acceptance/transfer_tasks.py setup "$trial"
for target in B C; do
  jq -jr --arg target "$target" '.assignments[$target].decision.script' \
    docs/intelligence/evals/evidence/BB-0091-transfer.json > "$trial/$target/release.sh"
done
python3 tests/acceptance/transfer_tasks.py score "$trial"
jq 'map_values({result,requirements})' "$trial/score.json"
```

The graph runner accepts `transfer_demo.py BINARY seed DIRECTORY` and `transfer_demo.py BINARY finish DIRECTORY ENVELOPE`. The envelope names the immutable score file, its SHA-256 and each actor's decision for the delivered revision and fingerprint. Generating fresh decisions uses `transfer_actor.py --workspace TARGET --packet PACKET --out NEW_DIRECTORY`. The scorer and actors require macOS Seatbelt. Live actor calls also require the configured Codex provider.

<!-- kadai:log:start -->

## Log

### 2026-12-01T00:12:01-03:00

Frozen before targets: protocol SHA-256 15776b04a9fa74269209dd764ee9f9500ce19b1022bd92e935d422568ceac9ef, HEAD 80d2c12. Two assigned target workspaces (different dynamic library, static application dependency), separate origin/private graph, requested model gpt-6.2-astra low, one action and 120s, 8192 advice bytes, 4096 response bytes per assignment. Each action will be scored before any result write. Building the isolated native target, graph and actor adapters. Disposable run directory /private/tmp/bigbrain-transfer-91.VByLhRl2.

### 2026-12-01T00:14:09-03:00

The project-parameterized native runner retains its original two-session acceptance: make test-learning passed, including dynamic launch failure then success, five negative controls, replay and unknown usefulness. Target setup and scorer run separately from the model. macOS Seatbelt confinement was independently exercised before any target decision.

### 2026-12-01T00:17:06-03:00

Official native source training and separate projection approval completed in the frozen run. Public revisions MZRPSM7BD42UY4JIG7ER6MXUTQ/1 and ZZJOTBTILQNOSJRYEPKQJNRLXW/1. The independent B/C packet audit found no source IDs, paths or library name. B originally received two untested recommendations (1289 bytes); C received two CONTEXT_MISMATCH abstentions (541 bytes). With only target.os missing in B, the platform command remained suppressed while the clean-directory principle was available. Pending: actual bounded actor output, independent hard-constraint scores before local applications, counterexample/review and final report.

### 2026-12-01T00:23:12-03:00

Both actual official Codex turns returned within budget with denied canary/process execution, unchanged installation identity and zero observed tool actions. B applied the Darwin inspection and C skipped the incompatible revision. Initial independent scores: B 1/8 because the macOS /usr/bin/otool shim returned exit 69 trying to inspect the system Xcode license under the evaluator sandbox; C 8/8. Preserve this original score, scripts and denominators. Fix the evaluator environment only, validate its canary/network denial, then re-execute the identical sealed scripts for both targets before any graph outcome is recorded.

### 2026-12-01T00:26:12-03:00

Calibrated scorer separately re-executed the original scripts (no further model calls). The only additional OS access was read-only Xcode license state. Both targets passed eight constraints. B applied public revision ZZJOTBTILQNOSJRYEPKQJNRLXW/1 and independently verified the relocated output; usefulness remained unknown. C skipped MZRPSM7BD42UY4JIG7ER6MXUTQ/1 and got no use credit from the successful task. Both initial executions were retained as separate scoped attempt receipts (B infrastructure blocked, C success). Origin r2 KKEMLO4HHTULX62PQFZVKWPC7L followed an actual system math counterexample; both B/C packet SHA-256 values remained identical across the change and restart. Durable protocol and scored actor decisions are in docs/intelligence/evals/evidence/BB-0091-*. Pending final replay and repo gates.

### 2026-12-01T00:27:45-03:00

Terminal replay and all repository gates passed on macOS arm64: make test test-learning test-experience test-integration. The documented offline reproduction independently rebuilt both native packages in fresh directories and returned 8/8 for B and C. Original initial and calibrated scores remain in the report.

<!-- kadai:log:end -->
