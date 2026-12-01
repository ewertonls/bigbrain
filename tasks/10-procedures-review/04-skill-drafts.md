---
kadai: task
id: "BB-0090"
title: "Export a deterministic Markdown skill draft from a reviewed procedure"
status: "done"
parent: BB-0063
depends_on: [BB-0085, BB-0072]
---
A portable instruction artifact lets useful procedures reach compatible hosts without new execution machinery. Render a reviewed procedure into a Markdown skill draft with conditions, steps, checks and provenance.

Package INT-026 · F04, F08 · extended track.

## Implementation boundary

Packaged skills are static Markdown instructions and the CLI already has local binding. There is no existing revision-aware generator; an export should use the structured procedure and public projection.

[cmd/bigbrain/main.go](../../cmd/bigbrain/main.go) · [plugins/bigbrain/skills/recall/SKILL.md](../../plugins/bigbrain/skills/recall/SKILL.md) · [integrations/README.md](../../integrations/README.md)

Use portable Markdown with an exact revision and explicit output destination. Keep source-local and approved portable exports distinct. Require scoped support from attributable applications before calling a procedure validated.

Outside this slice — automatic host installation, executable generated scripts.

## Prerequisites

- BB-0085 · Represent reviewed procedures with parameters and stopping checks.
- BB-0072 · Publish exactly the reviewed public fields of one revision.

## Acceptance criteria

- Repeated export of one revision is deterministic.
- Export contains no unapproved private data and names its exact source revision.
- Export writes files only; it does not install, launch or execute generated commands.
- In the same-topic guidance fixture, only the qualified, current, compatible revision with all required facts can be recommended. Exercise an unreviewed candidate, a dispute, a superseded revision, incompatible context and a missing prerequisite. Preserve conditional or withheld status through this surface.
- Document the supported host mapping. When the host format cannot preserve conditions, checks or provenance, export the portable Markdown draft with those fields intact.

## Verification

Export a fixed revision twice to clean directories and compare bytes, including placeholders, checks, hazards and provenance. Refuse unreviewed/retired revisions for a new recommended skill, reject a path escape and inspect the portable export from a second project for private data. Verify no host install or process launch.

Existing checks to extend · [main_test.go](../../cmd/bigbrain/main_test.go) · [agents.go](../../tests/acceptance/agents.go).

[Design scenarios E09, E17](../../docs/intelligence/evals/SCENARIOS.json). [Skill drafts](../../docs/intelligence/product/FEATURES.md#f08-skill-distillation) · [Public projection](../../docs/intelligence/implementation/LEARNING-LOOP.md#11-cross-project-release) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

[CLI and review workflow](../../docs/intelligence/implementation/INTEGRATION-AND-UX.md) · [Connected producer contract](../../docs/intelligence/prompts/LEARNING-PRODUCER.md).

<!-- kadai:log:start -->

## Log

### 2026-12-01T01:08:47-03:00

A exportação seleciona família, ordinal, visibilidade e tarefa explícitos. O Markdown guarda somente a revisão aprovada e seus placeholders. O recibo local separa aplicações e resultados verificados do projeto consumidor. A publicação de procedimento terá projeção revisada própria e aprovação pública independente no schema v20. Em andamento: gates de conflitos/contexto/tipos e prova nativa em dois projetos, inclusive repetição, ausência de instalação e retenção após excluir a origem privada.

### 2026-12-01T01:12:44-03:00

Primeira prova nativa com dois projetos e binário anterior v19 passou, inclusive portabilidade após excluir a origem, retirada pública e contadores locais sem alterar o Markdown. O gate Go detectou fixture antiga usando a operação de publicação sem procedimentos em TestPortableSkillDraftSurvivesOriginErasure. Em correção. Revisão da consulta de aprovação pública identificou uma leitura extra por candidato na seleção, em correção antes dos gates finais.

### 2026-12-01T01:13:36-03:00

Eliminada a leitura extra do selo por candidato. A revisão independente reproduziu uma divergência em um catálogo importado com grant público e revisão privada global contraditória: a leitura e a exportação retinham os passos, mas o conselho os recomendava. Correção e regressão em andamento.

### 2026-12-01T01:15:07-03:00

Segunda divergência reproduzida na importação: um procedimento local marcado com payload danificado retornava erro de parsing no export enquanto o conselho o retinha. A correção deve preservar withheld e ocultar o corpo também nesse caso. A matriz com executável real v19 e daemon v20 confirmou leitura estruturada e pacote legado idêntico em bytes antes/depois de publicar.

### 2026-12-01T01:16:58-03:00

A projeção pública e o Markdown passaram na matriz real v19/v20 em macOS arm64. O SHA-256 da mesma revisão permaneceu 88b1251c42ba56e9575143ce3194d05dee7b401e3225636e98913ab2b6ef95ce após erasure/restart. Três operações novas recusadas pelo daemon v19, leitura estruturada no cliente anterior e pacote legado idêntico. O teste focado da fixture corrigida passou. Aguardando gates finais com os dois catálogos danificados reproduzidos pela revisão.

### 2026-12-01T01:17:53-03:00

Aceite concluído em macOS arm64, Go 1.27.4 e LadybugDB 0.17.0. make test test-learning test-experience test-integration, go vet, Ajv e Ruff passaram. Os quatro pacotes passaram com -race, incluindo as duas reproduções independentes; ambas as divergências estão corrigidas e cobertas. A CLI real em dois projetos reteve candidatos não revisados, disputados, superados, incompatíveis e sem pré-requisito. Exportações preservaram os bytes antes/depois de uso, correção, exclusão privada e reinício. Paths com symlink, travessia e arquivo preexistente foram recusados; a prova de concorrência admitiu um escritor entre 12. A retirada pública tombstonou o retry e os testes mantiveram contagens privadas ao consumidor e instalação manual. Documentação em README.md e integrations/README.md.

<!-- kadai:log:end -->
