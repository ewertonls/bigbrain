---
kadai: task
id: "BB-0059"
title: "Verify code Blink before admitting it to the catalog"
status: "done"
depends_on: [BB-0052]
---
Evaluate `minishlab/blink-code-16M-int8` at `fab6ed20c9564d7c2b285cabcb977b21544bcd2c` after the multilingual release. Honor its plain BertPreTokenizer without inserting FixedLength. Use the finite pre-cap's vocabulary median in UTF-8 bytes and count input Unicode scalars. Test long identifiers, paths, punctuation, multibyte tokens, 8191/8192/8193 token boundaries and UNK near truncation. Reuse any verified shared behavior from the English candidate.

Pin file hashes and verify exact IDs, zero availability and vector coordinates against the reference on the real code bundle. Run the common calibration/held-out and no-answer queries. Record a revision-specific cutoff and code-retrieval trade-offs before catalog admission.

<!-- kadai:log:start -->

## Log

### 2026-11-30T13:46:19-03:00

Verified the pinned config, tokenizer and int8 tensor (62,500 × 256) across 17,565,398 bytes on macOS arm64. The plain BERT tokenizer uses a seven-byte vocabulary median and an 8,192-token cap. The pinned encoder and native Go implementation matched on 41,821 ordered IDs, all availability decisions and 10,496 coordinates within 1e-6. Regenerating the 41-case fixture produced the same SHA-256, c5a55aa2821964b9697485ee1d5fc9ddc5ceb0c6bbe581280a7cb71b1277c8e0.

Calibrated by local path before catalog admission. The unique winner at 0.20 found 7/7 original sources and 4/8 held-out sources, with five and six no-answer false positives respectively. The held-out results included both identifiers. On a separate shared database with ten Go functions, Code, English and Multilingual each found both symbols and all four behavioral descriptions. They returned ten, eight and nine irrelevant results respectively. [Results and reproduction](../../docs/MEMORY-EVALUATION.md#code-blink-admission)

Installed blink-code through the CLI in a fresh profile. With IP blocked and Unix IPC available, selecting the revision loaded its 0.20 catalog default. A description of cancellable installation retrieved lockInstall with cosine 0.394304302, within 1e-6 of the official encoder. Restarting the daemon preserved the result and the cache bytes and mtime. The installed alias reproduced every candidate sweep score and both splits' retrieval results. The uncached Go suite, six integration checks, go vet, and encoder and catalog race tests passed.


<!-- kadai:log:end -->
