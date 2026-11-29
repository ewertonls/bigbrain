---
kadai: task
id: "BB-0052"
title: "07 · Verified embedding models"
status: "todo"
depends_on: [BB-0055, BB-0057]
---
Ship the multilingual model workflow in [BigBrain issue #4](https://github.com/ewertonls/bigbrain/issues/4) after the Blink multilingual encoder correction merges into main. Verify the pinned real bundle before admitting it to the catalog. A fresh user can find, install, select and diagnose that revision from the CLI and GUI, then query offline.

## First release

- [Search and install the verified multilingual bundle](01-multilingual-install.md).
- [Persist global and project settings](02-model-settings.md) and [show the daemon's effective settings](03-daemon-status-gui.md).
- [Calibrate cutoffs by revision](04-cutoff-calibration.md) and [isolate cached vectors by fingerprint](05-cache-namespaces.md).

## Later work

[English Blink](06-english-blink.md) and [code Blink](07-code-blink.md) each have their own real-bundle and retrieval admission tests. [Additional model formats](08-deferred-formats.md) are a separate investigation.
