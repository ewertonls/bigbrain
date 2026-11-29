---
kadai: task
id: "BB-0057"
title: "Keep cached vectors for different encoder fingerprints side by side"
status: "todo"
parent: BB-0052
---
Namespace persisted vectors by encoder fingerprint as well as scope, memory ID and content identity. A project search must use one fingerprint for its query, project documents and included global documents. Alternating projects with different models must preserve both sets of valid global vectors across restarts.

Verify mixed projects, edits, deletions, interrupted/resumed batches and cutoff-only changes. Bound resident models and cache memory. Exercise two distinct fingerprints on one host independently of catalog release timing.
