---
kadai: task
id: "BB-0087"
title: "Inspect experience evidence and guidance receipts in Explorer"
status: "done"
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

<!-- kadai:log:start -->

## Log

### 2026-12-01T00:58:40-03:00

Retomada pelo HEAD d198735. O briefing de um episódio usa os fatos originais no daemon. O comprovante da aplicação abre seu ordinal histórico mesmo após revisão. A porta de leitura de evidência usa a projeção da síntese e verifica presença do arquivo somente dentro do workspace vinculado. Implementação em curso nas superfícies de leitura. Próximo passo: comparar CLI, HTTP, painel e navegação pelo teclado no cenário com falha e reexecução.

### 2026-12-01T01:02:23-03:00

Chromium, usando o binário no loopback, percorreu por teclado falha, reexecução, aplicação, recibo r1 superseded e briefing r2. Texto UTF-8, fonte e fingerprint coincidiram com a CLI. Confirmados INVALID_SCOPE no acesso cruzado e PROJECT_UNAVAILABLE fora de projeto; models-only não abriu Learning. Revisão encontrou cursor opcional vazio no primeiro pedido do painel Claude. Corrigido com omissão no JSON e asserção exata; reexecutando testes de plugin e integração.

### 2026-12-01T01:02:58-03:00

Os quatro gates passaram; go test -race passou em store, daemon, protocolo e cmd. Revisão independente identificou dois casos ainda em correção: ligar a revisão pelo escopo proprietário, inclusive quando um import reutiliza o ID em outro escopo; reler assessments ao abrir o recibo para não apresentar como eficaz uma avaliação corrigida desde a timeline. Próximo passo: repetir testes de paridade e navegador após as correções.

### 2026-12-01T01:05:15-03:00

Aceite em macOS arm64. make test test-learning test-experience test-integration passou com LadybugDB 0.17.0. Após correções, make test test-integration e a prova Chromium passaram de novo, inclusive correção real da avaliação via CLI entre timeline e recibo, teclado e sessão sem projeto. Claude plugin validate e seus cinco testes passaram; go vet, race nos quatro pacotes e exemplos Ajv passaram. A CLI, HTTP e MCP app-only concordaram em IDs, ordinal, fonte, condições, razões, bytes e integridade das leituras. A presença atual de arquivos é verificada apenas dentro do workspace. Entrada reproduzível: tests/acceptance/explorer_learning.py build/bigbrain --browser.

<!-- kadai:log:end -->
