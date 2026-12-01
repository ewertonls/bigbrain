---
kadai: task
id: "BB-0064"
title: "11 · Automation and release evidence"
status: "done"
depends_on: [BB-0097]
---
Verify bounded host triggers and the native upgrade, publish the local evidence report with separate hard constraints and behavioral results, and record the limits of the tested environments. Leased jobs are optional.

## Completion criteria

Inspect the terminal acceptance records in the native prerequisites and their evidence before closing this milestone. Child placement organizes the work; the `depends_on` edges define readiness.

## Acceptance evidence

| Task | Result |
| --- | --- |
| [BB-0088](01-hook-adapters.md) · `966652c` | Codex and Claude Code CLI fixtures verified opt-in, hook order, time and byte bounds, replay and physical database isolation. |
| [BB-0095](03-resource-envelope.md) · `4b53531` | The Linux ARM64 evaluation measured the 1,000-memory workload within the provisional envelope. The 10,000-memory workload exceeded the warm latency target and reached the sustained RSS stop condition. [Resource results](../../docs/intelligence/evals/evidence/BB-0095-advice-resources.md) |
| [BB-0096](04-behavioral-evaluation.md) · `8903437` | All 80 frozen and sequential responses passed deterministic checks. The control had zero recurrence, so the benefit gate is inconclusive. [Behavioral results](../../docs/intelligence/evals/evidence/BB-0096-behavioral.md) |
| [BB-0097](05-release-evidence.md) · `c7e9e43` | The clean macOS ARM64 guest verified the offline bundle, migrated native v8 data and restored the stopped backup using the matching runtime. The report records coverage and untested targets. [Native release evidence](../../docs/intelligence/evals/evidence/BB-0097-native-release.md) |

BB-0093 remains deferred pending measured foreground demand or repeated interrupted submissions and a configured worker. BB-0089 and BB-0094 retain their phase 10 product gates.

[Delivery plan and native task map](../../docs/intelligence/README.md)

<!-- kadai:log:start -->

## Log

### 2026-12-01T08:26:49-03:00

Conferidos os aceites terminais BB-0088 966652c, BB-0095 4b53531, BB-0096 8903437 e BB-0097 c7e9e43, seus artefatos e o grafo de dependências. O relatório distingue invariantes e resultado comportamental inconclusivo e documenta backup, upgrade e rollback, ausência de validação do pacote Linux atual e limite de desempenho em 10.000 memórias. Os quatro gates Make e a suíte da VM macOS offline passaram. As tarefas opcionais BB-0089, BB-0093 e BB-0094 seguem sem os gatilhos de produto exigidos.

<!-- kadai:log:end -->
