---
kadai: task
id: "BB-0092"
title: "Review exact revision changes and public projections in Explorer"
status: "done"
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

<!-- kadai:log:start -->

## Log

### 2026-12-01T01:19:55-03:00

A revisão será aberta no candidato ou ordinal fixo da timeline. HTTP e painel usarão as mesmas operações nativas de qualificação, revisão e publicação, com escrita opt-in, sessão/projeto/banco conferidos, resultado por item e retry da requisição original. O preview de transferência recebe somente a projeção pública digitada. Em andamento: prova de corrida entre duas sessões, comparação com CLI, foco e estado do lote no navegador e painel.

### 2026-12-01T01:24:58-03:00

Primeira prova HTTP/CLI real passou em macOS arm64: duas sessões concorrentes em r1 produziram um vencedor e STALE_REVISION para a outra. O lote misto preservou resultados e códigos, o replay recuperou IDs, e o projeto receptor leu somente campos públicos. Estados pending/disputado/incompatível/condicional/r2 foram comparados à CLI. Os 6 testes do plugin Claude passaram, incluindo bytes do retry e projeção com int64. Em andamento: navegador real com ACK perdido depois da gravação, verificação MCP, gates e revisão independente.

### 2026-12-01T01:27:14-03:00

Chromium real confirmou comparação r2/r1, edição do preview invalidando o aceite, retry byte-idêntico após perder a resposta pós-commit, erro stale junto do recibo replayed, foco no resultado e formulário preservado. Revisão independente identificou no Claude um preview atrasado após edição e a ausência dos IDs de evidência da base no diff. Correções aplicadas e em revalidação. O lote também preserva chaves de escritas com confirmação incerta.

### 2026-12-01T01:30:33-03:00

O navegador confirmou a segunda decisão dispute → narrow no mesmo painel, com expected_review_id apontando para o primeiro recibo; corrigido um slot que antes ficava ocupado após sucesso. O painel Claude passou com a regressão do preview atrasado e o diff de evidências. O transporte agora fixa a primeira identidade do daemon e rejeita banco trocado no mesmo caminho. Finalizando o caso de abrir o painel com daemon parado e iniciar depois.

### 2026-12-01T01:32:10-03:00

Aceite concluído em macOS arm64, Go 1.27.4 e LadybugDB 0.17.0. make test test-learning test-experience test-integration passou, com repetição de Go/integração após as correções. Race passou em store, daemon, protocol e cmd, go vet e Ajv passaram. Chromium com daemon inicialmente parado fixou a identidade e demonstrou concorrência, diff de condições r2/r1, foco, reedição, reenvio byte-idêntico depois de perder o ACK, disputa seguida de narrow e dois recibos reais. HTTP e MCP preservaram escopo e resultado individual. O receptor conferiu projeções de warning e procedure sem campos privados. Claude plugin validate e todos os 8 testes passaram. Os testes de troca do diretório de banco, int64 máximo e modo somente leitura passaram. Reprodução: python3 -B tests/acceptance/explorer_review.py build/bigbrain --browser.

<!-- kadai:log:end -->
