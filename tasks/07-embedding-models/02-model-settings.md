---
kadai: task
id: "BB-0054"
title: "Persist model selection and the global models directory"
status: "todo"
parent: BB-0052
depends_on: [BB-0053]
---
Provide an atomic global default and per-project selection by installed ID/revision, with an explicit inherit/reset operation. Store one bundle per revision in a configurable global directory. Document each OS default, clearing the override, and how a directory change reports missing bundles while preserving files at the old location.

Resolve each field with environment, project, global and built-in precedence. The directory uses global/default layers. Fall through to the catalog revision's cutoff when no override applies. Preserve daemon-session `BIGBRAIN_EMBEDDINGS` and `BIGBRAIN_VECTOR_INDEX=off`. Keep environment overrides out of persisted settings.

Verify two projects sharing an installation, environment and legacy word2vec overrides, atomic updates and live daemon refresh. Missing and incompatible selections expose an actionable fallback.
