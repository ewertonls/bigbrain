---
kadai: task
id: "BB-0056"
title: "Calibrate and validate a cutoff for each verified model revision"
status: "done"
parent: BB-0052
depends_on: [BB-0054]
---
Keep the multilingual revision's calibrated 0.15 baseline and existing word2vec behavior. Support finite cosine cutoffs in [-1, 1] from the catalog, global/project settings and a documented environment override. For an uncataloged local model with no explicit cutoff, explain associative fallback and how to enable hybrid.

Use the original fixture to choose the cutoff, freeze it, then evaluate the held-out fixture. Include no-answer queries, PT-BR over English memories, identifiers and conflicting decisions. Report expected source in the top three, irrelevant/returned, no-answer false positives, p95 and daemon RSS under matched conditions. Run the same queries for future models and record each model's own decision. Changing only the cutoff must cause zero document re-encodes.

<!-- kadai:log:start -->

## Log

### 2026-11-29T00:11:37-03:00

Implemented independent global and project minimum cosine overrides in the atomic settings file. Each hybrid query resolves the serving daemon environment, project, global and loaded revision default once. Exact release bytes identify a local Blink default. An uncataloged local Blink requires an explicit cutoff. Word2vec retains 0.45.

On Linux amd64, a populated real Blink daemon (PID 55185) admitted a 0.753089486 cosine at 0.15, dropped the contribution at 1, then restored the original result after reset. A syscall trace counted 16 vector-cache writes or syncs during initial population and zero across both cutoff changes and queries. An instrumented store test checked zero additional document encodes and bbolt writes, including a cutoff edit during indexing. A database and populated cache from the BB-0054 parent survived the binary upgrade with identical cache bytes and metadata.

The 40-point sweep froze 0.15 on the seven original questions plus four no-answer controls. It was the unique winner under the fixed rule. The real plugin launcher returned the correct source in the top three on 6/7 original and 8/8 held-out questions, with 3/15 and 9/17 irrelevant answerable results. No-answer prompts produced 8 and 7 false positives, each across 3/4 prompts. Of the seven held-out results, six already qualified lexically and one was newly introduced by vector retrieval. Warm Blink p95 and daemon RSS were 43.09 ms / 223.99 MiB and 42.81 ms / 240.48 MiB. The evaluation document records matched associative and GloVe controls, retrieval origins, the fixed judgments and reproduction commands.

The uncached native Go suite, go vet, five race-detector passes, six integration checks, real Blink and GloVe launcher regressions, both existing expected-source harnesses and all 27 real-bundle golden cases passed. Darwin arm64 catalog and settings tests cross-compiled. Runtime and benchmark measurements were Linux-only.


<!-- kadai:log:end -->
