---
kadai: task
id: "BB-0052"
title: "07 · Verified embedding models"
status: "done"
depends_on: [BB-0055, BB-0057]
---
Ship the multilingual model workflow in [BigBrain issue #4](https://github.com/ewertonls/bigbrain/issues/4) after the Blink multilingual encoder correction merges into main. Verify the pinned real bundle before admitting it to the catalog. A fresh user can find, install, select and diagnose that revision from the CLI and GUI, then query offline.

## First release

- [Search and install the verified multilingual bundle](01-multilingual-install.md).
- [Persist global and project settings](02-model-settings.md) and [show the daemon's effective settings](03-daemon-status-gui.md).
- [Calibrate cutoffs by revision](04-cutoff-calibration.md) and [isolate cached vectors by fingerprint](05-cache-namespaces.md).

## Later work

[English Blink](06-english-blink.md) and [code Blink](07-code-blink.md) each have their own real-bundle and retrieval admission tests. [Additional model formats](08-deferred-formats.md) are a separate investigation.

<!-- kadai:log:start -->

## Log

### 2026-11-30T12:33:27-03:00

Verified the multilingual first release on macOS arm64 at `4baf1c02472d497e6cd87ef82991387d99bb06f3` with two fresh, isolated profiles. The CLI started with an empty installed list, found Blink by searching for Portuguese and installed all 71,417,492 bytes of revision `de97a396996d93b039aa48463ab34f5459657529`. All three SHA-256 hashes matched `scripts/blink.sha256`. The project inherited the global selection and the live daemon reported ready with the catalog cutoff of 0.15.

In Chrome, Explorer Settings found the same revision by language and downloaded it into the second profile. After setting a global default, selecting “Use for project” and then “Inherit global model” in the Explorer changed the effective source from project to global. CLI status confirmed both transitions on the same daemon.

Restarted the CLI profile's daemon under macOS Seatbelt. The offline probe confirmed IPv4 and IPv6 denial for TCP and UDP and successful Unix IPC. Recorded a Portuguese backup policy after restart. The hybrid query for “cópias de segurança” returned that record first with cosine 0.585381 and no fallback.

The uncached Go suite and all six integration checks passed. The installed bundle passed all 27 release golden cases, cutoff calibration and the vector cache tests. Both CLI smoke tests passed under the offline profile, including reuse of project and global vectors across encoder switches.


<!-- kadai:log:end -->
