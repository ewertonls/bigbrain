---
kadai: task
id: "BB-0054"
title: "Persist model selection and the global models directory"
status: "done"
parent: BB-0052
depends_on: [BB-0053]
---
Provide an atomic global default and per-project selection by installed ID/revision, with an explicit inherit/reset operation. Store one bundle per revision in a configurable global directory. Document each OS default, clearing the override, and how a directory change reports missing bundles while preserving files at the old location.

Resolve each field with environment, project, global and built-in precedence. The directory uses global/default layers. Fall through to the catalog revision's cutoff when no override applies. Preserve daemon-session `BIGBRAIN_EMBEDDINGS` and `BIGBRAIN_VECTOR_INDEX=off`. Keep environment overrides out of persisted settings.

Verify two projects sharing an installation, environment and legacy word2vec overrides, atomic updates and live daemon refresh. Missing and incompatible selections expose an actionable fallback.

<!-- kadai:log:start -->

## Log

### 2026-11-28T23:50:03-03:00

Added atomic global and per-project model selection and a shared configurable models directory. The daemon resolves a pinned revision once per hybrid query, checks changed files and honors the environment of the serving process. Model directory changes preserve the original files and report selections missing at the new path.

On Linux amd64, the plugin launcher explicitly installed 71,417,492 bytes into an empty absolute models directory from a second XDG_DATA_HOME. Both clients shared XDG_CONFIG_HOME and one explicit database. Daemon PID 27807 served the query with cosine 0.999999950, then reported model_missing at the new directory. The three old files retained their inodes, sizes and modification times.

The offline launcher regression used PID 28166 across both data homes, two projects and two linked worktrees. An explicit project ID outside Git saw the same override. Directory reset, an unavailable revision, a changed weight and recovery took effect on the next query. Tracing recorded 62 Unix connect calls and zero IPv4/IPv6 calls. A daemon started with the documented GloVe file returned king/queen cosine 0.783904306 against 0.783904301 computed from the file. A daemon started with vector indexing disabled returned vector_index_disabled from both clients.

The uncached native Go suite, six integration acceptance checks, existing Blink CLI smoke test, go vet and five race-detector runs of the settings tests passed. The real-bundle store test reset selection during indexing and checked both scopes finished with one encoder. The Darwin arm64 settings tests cross-compiled. Native macOS execution remains unverified. Testing two distinct installed model IDs requires a second admitted catalog entry.


<!-- kadai:log:end -->
