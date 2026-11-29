---
kadai: task
id: "BB-0059"
title: "Verify code Blink before admitting it to the catalog"
status: "todo"
depends_on: [BB-0052]
---
Evaluate `minishlab/blink-code-16M-int8` at `fab6ed20c9564d7c2b285cabcb977b21544bcd2c` after the multilingual release. Honor its plain BertPreTokenizer without inserting FixedLength. Use the finite pre-cap's vocabulary median in UTF-8 bytes and count input Unicode scalars. Test long identifiers, paths, punctuation, multibyte tokens, 8191/8192/8193 token boundaries and UNK near truncation. Reuse any verified shared behavior from the English candidate.

Pin file hashes and verify exact IDs, zero availability and vector coordinates against the reference on the real code bundle. Run the common calibration/held-out and no-answer queries. Record a revision-specific cutoff and code-retrieval trade-offs before catalog admission.
