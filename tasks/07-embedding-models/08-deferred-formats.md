---
kadai: task
id: "BB-0060"
title: "Evaluate Potion, float32 and additional tokenizers after the Blink releases"
status: "done"
depends_on: [BB-0052]
---
Deferred investigation outside the multilingual first release. Use a pinned Potion or float32 bundle as a negative control for the current int8 loader. Inventory unsupported dimensions, tensor layouts, tokenizers and pooling requirements against actual artifacts. Prioritize additions only when a concrete model and use case justify them. Require independent real-bundle parity and calibration for each eventual catalog entry.

<!-- kadai:log:start -->

## Log

### 2026-11-30T14:23:42-03:00

Verified the complete Potion Base 8M release at `bf8b056651a2c21b8d2565580b8569da283cab23` (30,920,628 bytes). Model2Vec loaded its F32 table. The native Blink loader rejected the pinned config at the int8 check. Removing the weights or changing one tokenizer byte made the opt-in test fail at file verification. Leaving the bundle unset skipped the control.

On macOS arm64 with IP blocked, the daemon reported `incompatible` for the local Potion path. The hybrid query returned `model_unavailable` and the same source, rank and evidence as the associative query. The uncached Go suite passed, including all 103 golden cases across the three Blink releases.

Inspected the pinned configs, tokenizers and tensor headers for Retrieval 32M and Multilingual 128M. Retrieval 32M is the first candidate for a future English retrieval experiment. Its 512-dimensional F32 table and the multilingual model's Unigram tokenizer and 512 MB weights require separate native support. [Inventory, admission criteria and reproduction](../../docs/MEMORY-EVALUATION.md#potion-format-investigation)


<!-- kadai:log:end -->
