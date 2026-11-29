---
kadai: task
id: "BB-0056"
title: "Calibrate and validate a cutoff for each verified model revision"
status: "todo"
parent: BB-0052
depends_on: [BB-0054]
---
Keep the multilingual revision's calibrated 0.15 baseline and existing word2vec behavior. Support finite cosine cutoffs in [-1, 1] from the catalog, global/project settings and a documented environment override. For an uncataloged local model with no explicit cutoff, explain associative fallback and how to enable hybrid.

Use the original fixture to choose the cutoff, freeze it, then evaluate the held-out fixture. Include no-answer queries, PT-BR over English memories, identifiers and conflicting decisions. Report expected source in the top three, irrelevant/returned, no-answer false positives, p95 and daemon RSS under matched conditions. Run the same queries for future models and record each model's own decision. Changing only the cutoff must cause zero document re-encodes.
