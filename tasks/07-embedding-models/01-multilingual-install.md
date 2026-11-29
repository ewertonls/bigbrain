---
kadai: task
id: "BB-0053"
title: "Search and install the verified multilingual Blink revision"
status: "done"
parent: BB-0052
---
Begin after the encoder correction merges. Build the first offline catalog entry for `minishlab/blink-multilingual-64M-int8` at `de97a396996d93b039aa48463ab34f5459657529`. Verify real IDs and vectors against the pinned reference. Show alias, publisher, source/model card, language coverage, dtype, dimensions, revision, bytes and installed state in search and list.

An explicit install stages only `config.json`, `tokenizer.json` and `model.safetensors` on the destination filesystem. Verify file names, sizes, pinned SHA-256 and native loader compatibility before atomic publication. Validate store paths and CDN redirects. Show byte progress on stderr and preserve machine-readable JSON on stdout.

Test repeat and concurrent installs, cancellation, corrupt or missing files and preservation of a working revision. Installation leaves selection to the user. Startup, status, reload and inference work offline.

<!-- kadai:log:start -->

## Log

### 2026-11-28T23:27:01-03:00

On Linux amd64, scripts/download-blink.sh fetched the published revision into a fresh temporary directory. All three release hashes matched across 71,417,492 bytes. The weights request followed HTTP 302 from huggingface.co to HTTP 200 on us.aws.cdn.hf.co.

Verified the merged encoder at ea49c40d944f7d9b834114c6bf8d1d280733b5e9, including 6d4ad6a, with the pinned observer in docs/MEMORY-EVALUATION.md. Used Rust 1.100.0, the locked model2vec-rs 0.5.1 checkout, model2vec 0.11.0, tokenizers 0.23.3 and NumPy 2.4.4. All 27 ordered ID sequences (814 IDs), vector availability decisions and 6,912 coordinates matched at absolute tolerance 1e-6. The maximum absolute coordinate difference was 5.96046447754e-08. The generated real-bundle fixture had SHA-256 5309d58617fb076bf21c73ec9d14eb336f321c0a51c068033ef3dbef398d45bc.

Ran the native Go suite and five race-detector passes of the installer tests. The loopback fixture paused a response mid-body while an independent process waited. Successful and canceled first transfers both yielded exactly three files with no staging directories. Failed installs preserved a prior verified revision. Through the configured plugin launcher, model list stayed empty during publication, SIGINT produced a JSON cancellation error, and syscall tracing recorded zero IPv4 or IPv6 calls for search, list and repeat install. The existing CLI/daemon Blink smoke test passed. macOS ARM64 coverage for this change was cross-compilation of the installer test binary.


<!-- kadai:log:end -->
