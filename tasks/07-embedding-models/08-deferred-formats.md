---
kadai: task
id: "BB-0060"
title: "Evaluate Potion, float32 and additional tokenizers after the Blink releases"
status: "todo"
depends_on: [BB-0052]
---
Deferred investigation outside the multilingual first release. Use a pinned Potion or float32 bundle as a negative control for the current int8 loader. Inventory unsupported dimensions, tensor layouts, tokenizers and pooling requirements against actual artifacts. Prioritize additions only when a concrete model and use case justify them. Require independent real-bundle parity and calibration for each eventual catalog entry.
