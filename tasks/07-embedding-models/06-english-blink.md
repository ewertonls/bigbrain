---
kadai: task
id: "BB-0058"
title: "Verify English Blink before admitting it to the catalog"
status: "done"
depends_on: [BB-0052]
---
Evaluate `minishlab/blink-8M-int8` at `77b76fc18377f652b55eced0e361fe17f72ea71d` after the multilingual release. Support its plain BertPreTokenizer as declared, with no synthetic FixedLength split. For a finite cap compute the median vocabulary token length in UTF-8 bytes, then count input Unicode scalars for the pre-cap. Cover multibyte tokens, 8191/8192/8193 token boundaries and UNK consuming a slot before removal.

Verify hashes, actual tokenizer and tensor, exact post-policy IDs, availability and all coordinates on the real bundle against a pinned encoder. Calibrate and hold out this revision independently, including no-answer cases. Record its language trade-offs before adding the verified entry.

<!-- kadai:log:start -->

## Log

### 2026-11-30T13:22:53-03:00

Verified the three pinned files (8,398,789 bytes) and the plain BERT WordPiece tokenizer on macOS arm64. The pinned model2vec-rs observer, Python wheel and native encoder agreed on vector availability and all 8,960 coordinates within 1e-6. All 33,550 ordered post-policy IDs matched across 35 cases. Regenerating the English fixture twice produced SHA-256 95d45a3518bc72c1897d396f1efa5aa2ca4a0c94fc1413d2565aa5f8b8e318d7.

Calibrated by bundle path before catalog admission. The unique winner at 0.20 found 7/7 original sources. After freezing the cutoff, English found 5/8 held-out sources and missed the three PT-BR paraphrases. Multilingual found 8/8. Both returned seven false positives across three of four held-out no-answer prompts. Repeating both studies through the final catalog reproduced every sweep score and both splits' retrieval results. See [retrieval measurements and reproduction](../../docs/MEMORY-EVALUATION.md#english-blink-admission).

Installed blink-english through the CLI in an isolated profile. With IP blocked and Unix IPC available, its catalog cutoff and rankings survived daemon restart. Switching to multilingual and back reused the populated project and global vectors with identical cache bytes and modification time. The uncached Go suite, six integration checks, go vet, race tests for the encoder and catalog, and 27 existing multilingual reference cases passed.


<!-- kadai:log:end -->
