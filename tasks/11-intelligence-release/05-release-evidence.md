---
kadai: task
id: "BB-0097"
title: "Verify native installation, upgrade and release evidence"
status: "done"
parent: BB-0064
depends_on: [BB-0095, BB-0096, BB-0092, BB-0090, BB-0084, BB-0088, BB-0050]
---
The differential only matters if a user can install and operate it without managing a new stack. Validate the native bundle on clean supported machines without a compiler or Docker runtime.

Package INT-034 · F01, F02, F03, F04, F05, F06, F07, F08, F09 · extended track.

## Implementation boundary

The macOS arm64 package target bundles the native library and relative rpath. Existing acceptance exercises CLI/daemon and plugin continuity. Target coverage must be demonstrated per actual distribution.

[Makefile](../../Makefile) · [scripts/download-ladybug.sh](../../scripts/download-ladybug.sh) · [tests/acceptance/main.go](../../tests/acceptance/main.go) · [tests/acceptance/plugin.go](../../tests/acceptance/plugin.go) · [integrations/README.md](../../integrations/README.md)

Ship only verified surfaces and label measured performance, unsupported platforms, inconclusive experiments and optional tracks explicitly. Document operating policy, upgrade and rollback. External release/publishing requires a separate request.

Outside this slice — publishing or pushing without separate authorization, making optional queue/MCP/inference required.

## Prerequisites

- BB-0095 · Measure cold, warm and degraded local advice costs.
- BB-0096 · Compare frozen and sequential learning on held-out tasks.
- BB-0092 · Review exact revision changes and public projections in Explorer.
- BB-0090 · Export a deterministic Markdown skill draft from a reviewed procedure.
- BB-0084 · Apply scoped explicit preferences and preserve corrections.
- BB-0088 · Deduplicate supported intent and outcome triggers.
- BB-0050 · Verify offline installation and continuity across sessions.

## Acceptance criteria

- Existing data, receipts, handoffs and scoped retrieval survive the upgrade checks.
- The release demo shows evidence, qualification, pre-task advice, application and measured result.
- Every advertised feature is backed by implemented behavior or explicitly labeled unavailable.
- In the same-topic guidance fixture, only the qualified, current, compatible revision with all required facts can be recommended. Exercise an unreviewed candidate, a dispute, a superseded revision, incompatible context and a missing prerequisite. Preserve conditional or withheld status through this surface.

## Verification

Test on clean supported targets from a copied bundle offline with a v8 fixture and old successful/deleted receipts. Demonstrate the full cross-session loop, structured transfer, skill export, fallback and isolated local results. Exercise backup/restore with a matching older runtime. Publish the coverage matrix in repository documentation and record untested environments.

Existing checks to extend · [verify-foundation.sh](../../scripts/verify-foundation.sh) · [integration.go](../../tests/acceptance/integration.go) · [plugin.go](../../tests/acceptance/plugin.go).

[Design scenarios E01, E08, E09, E17, E20, E21, E22, E23, E24](../../docs/intelligence/evals/SCENARIOS.json). [Release gates](../../docs/intelligence/implementation/MIGRATION-AND-COMPATIBILITY.md#7-upgrade-and-rollback-validation) · [Experiment design](../../docs/intelligence/evals/EVALUATION-PLAN.md#6-frozen-and-online-learning-are-different-experiments) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

[CLI and review workflow](../../docs/intelligence/implementation/INTEGRATION-AND-UX.md) · [Product demonstration](../../docs/intelligence/product/VISION.md).

[Coverage matrix and rollback instructions](../../docs/intelligence/evals/evidence/BB-0097-native-release.md) · [Recorded acceptance results](../../docs/intelligence/evals/evidence/BB-0097-native-release.json).

<!-- kadai:log:start -->

## Log

### 2026-12-01T08:04:06-03:00

Avaliando instalação offline em VM macOS limpa e upgrade do binário v8 8380ea4. vtool mostrou que o Makefile sem alvo de deployment produzia LC_BUILD_VERSION mínimo 27.2, apesar de a LadybugDB empacotada declarar 13.3. Fixar o alvo do pacote, verificar os Mach-O e testar os arquivos copiados em ambiente limpo.

### 2026-12-01T08:09:13-03:00

Pacotes atual/v8 compilados e copiados fora do checkout com LC_BUILD_VERSION 13.3 e @rpath relativas. O ensaio com as duas instalações passou no host: recibos originais e tombstones, handoff de 444 bytes, escopo, fallback, reabertura, recusa de downgrade e restauração do backup v8. Preparando a repetição na VM offline sem compilador; download da imagem vanilla em curso.

### 2026-12-01T08:12:44-03:00

O kit relocável passou em segunda instalação no host com os clientes cruzados v8/atual, fallback model_unavailable real, aprendizagem, falhas de processo, transferência, exportação e controles. O fallback prévio com índice desligado foi substituído pelo caso de modelo ausente. Aguardando a imagem da VM para rodar os mesmos artefatos com a Ethernet desativada.

### 2026-12-01T08:20:37-03:00

VM vanilla macOS Tahoe 26.6.2 arm64 iniciada em rede exclusiva com o host, sem Xcode, CLT, Go ou Docker. O primeiro ensaio parou na verificação de rede, antes da instalação: route retornou sucesso sem rota e o netstat expôs rotas IPv6 internas de utun. O roteiro agora distingue somente esses túneis link-local, exige Ethernet inativa e recusa endereços e gateways roteáveis. Reexecução em andamento.

### 2026-12-01T08:23:55-03:00

Na VM macOS Tahoe 26.6.2 arm64 offline, cópia e carregamento do bundle, controle sem dylib, upgrade/downgrade/restore v8, aprendizado, transferência, recuperação, export e preferências já passaram. O kit precisou ignorar xattrs no volume compartilhado e incluir o driver explorer_learning usado pelo teste de hooks. Reexecução integral com o kit completo em andamento.

### 2026-12-01T08:25:43-03:00

Aceite completo na VM limpa macOS Tahoe 26.6.2 (25G83) arm64, Tart 2.42.0, 4 vCPUs e 8 GiB, Ethernet desligada e sem gateway roteável, Xcode, CLT, Go ou Docker. Runner saiu 0. SHA-256 dos arquivos copiados coincidiu com o host; controle sem lib falhou e pacote completo carregou a dylib adjacente. Upgrade preservou recibos, handoff de 444 bytes e escopo, fallback model_unavailable e rollback v8 confirmado. Loop mediu falha, correção e aplicação r1 verificada com utilidade unknown; transferência, export, recuperação, preferências, elegibilidade e 59 hooks até 1.861 ms passaram. Gates make, go vet, Ruff e sh -n passaram. Linux ARM64 do pacote atual e outras distribuições estão explícitos na matriz como não testados.

<!-- kadai:log:end -->
