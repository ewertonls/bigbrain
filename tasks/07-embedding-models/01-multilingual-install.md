---
kadai: task
id: "BB-0053"
title: "Search and install the verified multilingual Blink revision"
status: "todo"
parent: BB-0052
---
Begin after the encoder correction merges. Build the first offline catalog entry for `minishlab/blink-multilingual-64M-int8` at `de97a396996d93b039aa48463ab34f5459657529`. Verify real IDs and vectors against the pinned reference. Show alias, publisher, source/model card, language coverage, dtype, dimensions, revision, bytes and installed state in search and list.

An explicit install stages only `config.json`, `tokenizer.json` and `model.safetensors` on the destination filesystem. Verify file names, sizes, pinned SHA-256 and native loader compatibility before atomic publication. Validate store paths and CDN redirects. Show byte progress on stderr and preserve machine-readable JSON on stdout.

Test repeat and concurrent installs, cancellation, corrupt or missing files and preservation of a working revision. Installation leaves selection to the user. Startup, status, reload and inference work offline.
