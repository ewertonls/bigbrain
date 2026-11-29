---
kadai: task
id: "BB-0055"
title: "Show effective daemon settings and provenance in the CLI and GUI"
status: "todo"
parent: BB-0052
depends_on: [BB-0054, BB-0056]
---
Have `bigbrain model status` and its JSON form report the serving daemon's ID/repo, revision, resolved model path, models directory, cutoff, vector enablement and readiness or fallback reason. For each setting expose its source, including environment, project, global and built-in or catalog default. When disconnected, label configured intent and the absence of live state.

Use the same contract in the GUI. Show active and configured values, environment overrides, search, install progress, installed state, global directory picker and project inheritance. With no selected project, show global settings. Verify a client shell override, a live config refresh and an unreachable daemon. Offer an explicit install or directory change for a missing bundle.
