---
kadai: task
id: "BB-0058"
title: "Verify English Blink before admitting it to the catalog"
status: "todo"
depends_on: [BB-0052]
---
Evaluate `minishlab/blink-8M-int8` at `77b76fc18377f652b55eced0e361fe17f72ea71d` after the multilingual release. Support its plain BertPreTokenizer as declared, with no synthetic FixedLength split. For a finite cap compute the median vocabulary token length in UTF-8 bytes, then count input Unicode scalars for the pre-cap. Cover multibyte tokens, 8191/8192/8193 token boundaries and UNK consuming a slot before removal.

Verify hashes, actual tokenizer and tensor, exact post-policy IDs, availability and all coordinates on the real bundle against a pinned encoder. Calibrate and hold out this revision independently, including no-answer cases. Record its language trade-offs before adding the verified entry.
