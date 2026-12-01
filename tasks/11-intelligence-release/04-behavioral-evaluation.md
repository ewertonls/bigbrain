---
kadai: task
id: "BB-0096"
title: "Compare frozen and sequential learning on held-out tasks"
status: "done"
parent: BB-0064
depends_on: [BB-0091, BB-0068, BB-0066, BB-0085]
---
Product claims require evidence of better task behavior, including regressions. Run matched no-memory/raw/curated/learned conditions with isolated state.

Package INT-033 · F01, F02, F03, F04, F05, F09 · extended track.

## Implementation boundary

Existing evaluation checks retrieved source IDs and embedding calibration. It cannot identify whether advice improves an agent’s independently verified performance.

[tests/acceptance/memory.go](../../tests/acceptance/memory.go) · [tests/acceptance/learning.go](../../tests/acceptance/learning.go) · [tests/memory/fixture.json](../../tests/memory/fixture.json) · [docs/MEMORY-EVALUATION.md](../../docs/MEMORY-EVALUATION.md)

Hold action model/version, instructions, environment, tools, time, output and byte budgets fixed within each comparison. Use deterministic checks as primary outcome and a preregistered bounded pilot. Keep unknown/blocked attempts in assigned denominators. Negative or inconclusive benefit limits claims and informs the next experiment. Record unreported host usage as unavailable.

Outside this slice — combining source-paper percentages as a predicted BigBrain gain, unbounded API spend.

Research basis · The studies motivate separate measurements for task success, constraints, cost and transfer. Their reported effects belong to the original benchmarks. [Comparative results and evaluation ladder](../../docs/intelligence/research/SYNTHESIS.md#8-a-practical-evaluation-ladder)

## Prerequisites

- BB-0091 · Demonstrate qualified transfer to a different project.
- BB-0068 · Freeze evaluation partitions and build invariant fixtures.
- BB-0066 · Revise qualified knowledge and restore prior content safely.
- BB-0085 · Represent reviewed procedures with parameters and stopping checks.

## Acceptance criteria

- Report paired results and uncertainty by task family with no oracle leakage.
- Fewer steps cannot conceal a hard-constraint regression.
- Zero/negative benefit produces a revised scope or failed gate, not a success narrative.
- In the same-topic guidance fixture, only the qualified, current, compatible revision with all required facts can be recommended. Exercise an unreviewed candidate, a dispute, a superseded revision, incompatible context and a missing prerequisite. Preserve conditional or withheld status through this surface.
- Preregister exclusions and thresholds; retain unsuccessful and unscored attempts, paired per-family uncertainty, all hard-constraint failures, and the full cost of synthesis and verification.

## Verification

Run matched no-memory, raw, curated and learned arms; include procedures as a separate arm. Freeze incident families/temporal cutoffs, isolate databases and hide oracle artifacts. In online orders score before learning. Report paired denominators, family-level intervals, recurrence, coverage, wrong-context advice, per-constraint failures and total agent/synthesis/review costs separately from time.

Existing checks to extend · [learning.go](../../tests/acceptance/learning.go) · [memory.go](../../tests/acceptance/memory.go).

[Design scenarios E01, E04, E05, E11, E24](../../docs/intelligence/evals/SCENARIOS.json). [Experiment design](../../docs/intelligence/evals/EVALUATION-PLAN.md#6-frozen-and-online-learning-are-different-experiments) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

[Pilot results and reproduction](../../docs/intelligence/evals/evidence/BB-0096-behavioral.md) · [Per-slot evidence](../../docs/intelligence/evals/evidence/BB-0096-behavioral.json).

<!-- kadai:log:start -->

## Log

### 2026-12-01T07:32:09-03:00

Pré-registro antes de chamadas ao modelo em BB-0096-protocol.md. Quatro famílias independentes e oito tarefas, cinco braços pareados, duas condições experimentais com estados isolados e 80 slots de ação. Limites de execução, exclusões, critérios de sucesso/recorrência, bootstrap, tratamento de bloqueios e regras de aprendizado após score congelados. Próximo: materializar partições e oráculos e verificar o primeiro actor no ambiente isolado.

### 2026-12-01T07:35:17-03:00

Partições congeladas por SHA-256 em BB-0096-partitions.json. Os oito conjuntos de casos ocultos têm verificadores independentes. O produtor recebe somente quatro observações de treinamento com provas determinísticas e datas lógicas declaradas. Validação de disponibilidade fará primeiro o braço de síntese previsto para settings, com o mesmo Codex isolado e sem ferramentas.

### 2026-12-01T07:39:36-03:00

Quatro sínteses preliminares reais em Codex CLI 0.172.0, gpt-6.2-astra low, concluídas com uma chamada cada e zero eventos de ferramenta. Semear os cinco braços e clonar bancos iniciais independentes passou. Smoke test do avaliador segregou solução correta e vazamento de inventário. Verificador e oráculo congelados no manifesto antes das ações. Próximo: rodar os oitenta slots pareados e registrar score antes de qualquer atualização online.

### 2026-12-01T07:43:10-03:00

Controle nativo separado passou com o mesmo caminho de advice do piloto. Candidato pendente não apareceu, r1 histórica ficou superseded após comando de revisão, apenas r2 compatível recomendou, e os controles de conflito, condições ausentes e incompatibilidade preservaram withheld/conditional. O runner principal continua em execução local, pontuando os slots do protocolo congelado.

### 2026-12-01T07:48:01-03:00

Todos os 40 slots congelados foram realmente despachados e pontuados. O runner interrompeu na checagem física do arquivo do LadybugDB após shutdown. Preservando os 40 resultados e as cópias iniciais. Próximo: encerrar daemons restantes, comparar grafos logicamente com as cópias intactas e continuar somente a sequência online se o grafo congelado estiver íntegro.

### 2026-12-01T07:52:22-03:00

Os cinco grafos congelados produziram os mesmos hashes lógicos de nós, relações e recibos das cópias iniciais. A retomada online detectou uma chave de fixture repetida na segunda experiência do braço A3, antes de qualquer escrita dessa atualização. Nomeamos a operação por tarefa e retomamos a atualização a partir do score e da resposta já arquivados, sem novo slot nem mudança no protocolo.

### 2026-12-01T08:00:29-03:00

Piloto finalizado com 80/80 slots pontuados e 40/40 atualizações registradas após score; quatro sínteses de treinamento e dezesseis sequenciais. Todos os braços passaram 8/8 em cada modo e tiveram 0/4 recorrências. Controle sem memória saturou o piloto e impede medir redução relativa; restringir as alegações de release ao mecanismo. Auditoria aceita hashes e isolamento; próximo: replay offline e gates do repositório.

### 2026-12-01T08:01:44-03:00

Replay offline reexecutou as 160 verificações dos 80 scores com os mesmos resultados e hashes. Reabertura dos braços A3/A4 confirmou 16 avaliações com prova independente e utilidade unknown, oito decisões registradas e suporte atual para o conhecimento qualificado. make test, test-learning, test-experience, test-integration e go vet passaram. Relatório e dados por slot preservados na árvore.

<!-- kadai:log:end -->
