---
kadai: task
id: "BB-0095"
title: "Measure cold, warm and degraded local advice costs"
status: "done"
parent: BB-0064
depends_on: [BB-0091, BB-0080, BB-0068]
---
The local 2-vCPU/8-GB target needs measurements and predictable fallback behavior. Measure warm/cold advice, rebuilds, memory use and corpus scaling separately from model synthesis.

Package INT-032 · F03, F09 · extended track.

## Implementation boundary

The current harness already measures retrieval, pinned cutoffs and model fallback. Existing results compare retrieval configurations, not task-advice cost.

[internal/store/hybrid.go](../../internal/store/hybrid.go) · [internal/store/vector_cache.go](../../internal/store/vector_cache.go) · [internal/store/embeddings.go](../../internal/store/embeddings.go) · [tests/acceptance/memory.go](../../tests/acceptance/memory.go) · [tests/acceptance/cutoff.go](../../tests/acceptance/cutoff.go) · [docs/MEMORY-EVALUATION.md](../../docs/MEMORY-EVALUATION.md)

Use measured distributions to set a supported corpus and provisional latency/RSS targets. Treat byte caps and hook deadline as hard constraints. Measure fallback and foreground responsiveness under load before changing ranking.

Outside this slice — new neural reranker without comparative evidence.

## Prerequisites

- BB-0091 · Demonstrate qualified transfer to a different project.
- BB-0080 · Render bounded advice and actionable reasons to abstain.
- BB-0068 · Freeze evaluation partitions and build invariant fixtures.

## Acceptance criteria

- Report hardware, corpus, encoder, cache state, percentiles and missing data.
- Hook deadline and exact byte budgets hold under degraded retrieval.
- No unmeasured performance target is presented as a result.
- In the same-topic guidance fixture, only the qualified, current, compatible revision with all required facts can be recommended. Exercise an unreviewed candidate, a dispute, a superseded revision, incompatible context and a missing prerequisite. Preserve conditional or withheld status through this surface.

## Verification

Benchmark under a recorded 2-vCPU/8-GiB CPU-only profile with small and growth corpora, cold startup, warm cache, cache rebuild and absent model. Record p50/p95, sample size, RSS, scope, revision, candidate work, cancellation and UTF-8 bytes. Measure synthesis separately.

Existing checks to extend · [cutoff.go](../../tests/acceptance/cutoff.go) · [memory.go](../../tests/acceptance/memory.go).

[Design scenarios E07, E08, E23](../../docs/intelligence/evals/SCENARIOS.json). [Resource measurements](../../docs/intelligence/evals/EVALUATION-PLAN.md#9-local-performance-and-deployment-measurements) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

[Decision rationale](../../docs/intelligence/architecture/DECISIONS.md#performance-envelope).

[Measured envelope, limits and reproduction](../../docs/intelligence/evals/evidence/BB-0095-advice-resources.md).

<!-- kadai:log:start -->

## Log

### 2026-12-01T07:18:19-03:00

Docker Desktop instalado não disponibilizou o socket após inicialização com timeout de 55 s. Alternativa em andamento: Lima 2.3.0 verificado pelo SHA-256 oficial, VZ, Ubuntu 24.04 ARM64 com 2 vCPU e 8 GiB e disco convidado de 16 GiB. A VM alcançou estado running. Preparando build nativo, model bundle Blink local e gerador de corpus no protocolo real.

### 2026-12-01T07:23:52-03:00

Primeira rodada completa no Ubuntu 24.04.5 arm64, VZ 2 vCPU, 8 GiB (8113932 KiB visíveis), ext4. Com 1.000 memórias/16 cabeças e 10.000/140, p95 aquecido Blink foi 64,806 e 579,153 ms, respectivamente. Teto e fallback passaram, mas corpus maior marcou INCOMPLETE e VmRSS cresceu de 308 para 1.314 MiB em 24 leituras. Sem modelo houve trajetória parecida. Pendente: rodada com coerência de cache, contagem limitada e investigação do crescimento para fixar faixa suportada.

### 2026-12-01T07:26:18-03:00

Revisão do piloto: o verificador de coerência exigia fingerprint igual também sem o encoder, embora a ordem de itens retidos possa mudar. A execução mostrou abstensão após invalidar a fonte em todos os modos, e fingerprints iguais nos dois processos com Blink. Corrigida a asserção para testar a identidade somente com a mesma configuração. Nova rodada coleta RssAnon e até 96 leituras seguidas com parada no limite experimental de 4 GiB. Uma comparação diagnóstica adicional vai variar somente o buffer pool nativo.

### 2026-12-01T07:30:06-03:00

Aceite medido na VM Ubuntu arm64. Com 1.000 memórias/16 cabeças, série Blink de 96 leituras teve p95 76,215 ms e pico 810 MiB. Com 10.000/140, p95 aquecido de 24 leituras 568,897 ms, acima do alvo provisório, e séries sustentadas com e sem Blink excederam 4 GiB (91 e 94 leituras). Limitar buffer pool a 512 MiB não eliminou o aumento anônimo em variante isolada com 140 cabeças. Hooks entregaram até 1.180 bytes, passaram ao teto de 760 bytes e cancelaram com daemon suspenso em até 1.016 ms. Invalidação bloqueou revisão com cache, após restart e sem encoder. Gate nativo --learning passou na VM e make test/test-learning no macOS. Relatório e amostras preservam o resultado negativo e restringem o envelope provisório ao cenário pequeno medido.

<!-- kadai:log:end -->
