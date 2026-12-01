---
kadai: task
id: "BB-0088"
title: "Deduplicate supported intent and outcome triggers"
status: "done"
parent: BB-0064
depends_on: [BB-0083, BB-0066, BB-0041]
---
Repeated automatic hooks can duplicate evidence, inject the same context or spend uncontrolled model tokens. Use only supported host events for task-context refresh and post-result candidate preparation.

Package INT-030 · F01, F03, F05 · extended track.

## Implementation boundary

Both bundled command-hook manifests retain SessionStart, PreCompact and Stop and register UserPromptSubmit for structured task and result prompts. The adapter uses a two-second deadline within the three-second host timeout. The host fixture observes the first model input in disposable Codex and Claude profiles. [Host evidence](../../docs/intelligence/evals/evidence/BB-0088-hosts.md)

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

<!-- kadai:log:start -->

## Log

### 2026-12-01T01:35:04-03:00

Retomados BB-0041, BB-0083 e BB-0066. Os manifests atuais só declaram continuidade. Em verificação UserPromptSubmit em perfis descartáveis com entrada e primeira requisição ao modelo observáveis. O adaptador aceitará tarefa estruturada sob opt-in de sessão e reusará o seletor nativo. Preparação de resultado exigirá uma avaliação determinística efetiva do snapshot, independente de Stop. Próximo: provar ordem no host, replay, elegibilidade, tempo e configuração.

### 2026-12-01T01:37:36-03:00

Fixture nativa preliminar em perfis isolados: Codex CLI 0.172.0 entregou turn_id e Claude Code 2.1.326 entregou prompt_id. Com autorização local, a resposta do callback chegou à primeira requisição HTTP ao endpoint determinístico de loopback antes da escolha. Codex sem trust não executou o hook. Adaptador agora deduplica tanto o ID de transporte quanto a seleção material, exige opt-in e reserva no máximo 64 entregas por sessão. Pendente: confirmação com manifests finais, gates e revisão.

### 2026-12-01T01:40:00-03:00

Matriz CLI em banco descartável passou com 59 invocações, máximo de 1.858 ms incluindo stdin interrompido, e sessão separada de 64 entregas até a saturação. Seis processos concorrentes emitiram uma vez. Corpo e fingerprint coincidiram com advise para pendente, r1/r2, disputa, requisitos ausentes e contexto incompatível; histórico e suporte permaneceram estáveis. Preparação separou assertion de execução verificada. Revisão adicional corrigiu o cabeçalho da continuidade: agora ele também entra no teto de 8192 bytes e no recibo. Pendente: teste empacotado com os dois hosts, gates integrados e revisão final.

### 2026-12-01T01:42:52-03:00

Achado bloqueador na revisão independente: substituir o banco no mesmo caminho permitiu a Stop retomar um manifesto autorizado no banco anterior e criar uma memória privada no substituto. Reproduzido com dois bancos reais em perfil descartável. Próximo: fixar database_id do peer na autorização, recusar retomada sem identidade correspondente e demonstrar que troca, restart e replay não gravam no banco errado.

### 2026-12-01T01:46:01-03:00

Segundo achado da revisão: um manifesto uncertain com conflito permanente consumia todos os Stops e deixava outro manifesto partial aguardando indefinidamente. O adaptador agora seleciona de forma circular entre os manifestos elegíveis do mesmo banco, grava o cursor antes do RPC e preserva um único retry por entrega. Pendente: rodar a regressão nativa da fila junto da troca de banco e da migração do manifesto legado.

### 2026-12-01T07:13:31-03:00

No binário com as correções, os CLIs locais Codex e Claude repetiram a entrega de 682 bytes de orientação e 339 bytes de resultado antes da primeira requisição ao endpoint de teste. O Chromium confirmou opt-ins e pausa, Go vet e race em cmd/bigbrain e internal/daemon passaram. As verificações de manifesto legado e da fila fazem parte do gate de integração em execução.

### 2026-12-01T07:13:58-03:00

Aceite final no macOS arm64. make test/test-learning/test-experience/test-integration passaram, incluindo 59 invocações medidas até 1.859 ms, seis concorrentes, saturação, pausa, caminho explícito e todos os casos de elegibilidade. A troca física do banco bloqueou os três cruzamentos reproduzidos. A rotação permitiu gravar o segundo handoff apesar do conflito no primeiro. Legado não executou automaticamente nem com destino incorreto, recuperou IDs originais após restart com --database-id e repetiu o recibo. Codex 0.172.0 e Claude 2.1.326 confirmaram ordem e visibilidade no endpoint local, Chromium confirmou Settings, race, vet, Ajv, Ruff, validadores de skills e suíte Claude passaram. Perfis CLI locais apenas, opt-in por sessão e banco.

<!-- kadai:log:end -->
