---
kadai: task
id: "BB-0055"
title: "Show effective daemon settings and provenance in the CLI and GUI"
status: "done"
parent: BB-0052
depends_on: [BB-0054, BB-0056]
---
Have `bigbrain model status` and its JSON form report the serving daemon's ID/repo, revision, resolved model path, models directory, cutoff, vector enablement and readiness or fallback reason. For each setting expose its source, including environment, project, global and built-in or catalog default. When disconnected, label configured intent and the absence of live state.

Use the same contract in the GUI. Show active and configured values, environment overrides, search, install progress, installed state, global directory picker and project inheritance. With no selected project, show global settings. Verify a client shell override, a live config refresh and an unreachable daemon. Offer an explicit install or directory change for a missing bundle.

<!-- kadai:log:start -->

## Log

### 2026-11-29T00:45:32-03:00

Added scoped daemon-effective model status to the CLI, the local Explorer, the Codex panel and the Claude native pane. The report pairs saved intent with the serving process's selection, directory, cutoff, vector switch and provenance. An unbound workspace can manage global models. Existing workspace and session access remains bound to its project. The Settings controls reuse the catalog installer and atomic CLI settings writer.

Native Linux launcher acceptance kept PID 70023 through project inheritance, a client-only environment override, cutoff refresh, missing and corrupt revisions and recovery. The offline run made 84 Unix socket connections and zero IPv4 or IPv6 connections. An unreachable target and a stopped daemon returned null active state. A pre-status daemon returned its actual PID, null active state and a restart instruction. Legacy word2vec and a byte-matched local Blink override both reported their effective defaults or overrides.

Chromium exercised the real plugin launcher and loopback viewer. PID 70192 reported a catalog cutoff of 0.15 in saved intent and the daemon environment override of 0.38. A waiting install remained visible for 36.8 seconds and canceled with an empty destination. A separate explicit 71,417,492-byte download produced 68 progress observations, installed all three pinned files and passed the loader. The sandboxed Codex panel resource made 25 calls through the real stdio MCP server in Chromium. The isolated HTTP regression also canceled mid-body with 1,048,660 bytes received.

The uncached Go suite, six integration checks, go vet, real Blink calibration and refresh tests, and five race-detector runs of the scoped Go tests passed. Claude Code 2.1.332 validated the plugin and passed four host tests, including advancing the mounted terminal and desktop progress clocks and canceling. The host tests used fixture responses. The interactive Claude client hit ERR_PROXY_TUNNEL at api.anthropic.com. The installed Codex and Claude desktop applications and macOS execution were unavailable on this Linux host.

[Browser model status](images/BB-0055-explorer-ready.png) and [Codex panel installation controls](images/BB-0055-panel-install.png).


### 2026-11-29T00:50:11-03:00

Completed live Claude terminal acceptance after local onboarding in a temporary profile. The normal Claude Code 2.1.332 client opened /bigbrain-explorer with the real launcher and viewer. The pane showed the installed global selection and disconnected daemon. Refresh status then displayed PID 76403 and the daemon's 0.38 environment cutoff with a client-only vector-off override. Use for project and Inherit global model both updated the real saved selection while the daemon kept its PID.

<!-- kadai:log:end -->
