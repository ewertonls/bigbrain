---
name: recall
description: Recover cited project decisions and request qualified advice for a known task before choosing an approach.
---
From the bound workspace, use the installed plugin launcher as `bigbrain`.
In Claude Code, invoke `"${CLAUDE_PLUGIN_ROOT}/scripts/bigbrain" --claude`
for the commands below. Pass `--session "${CLAUDE_SESSION_ID}"` to `context`.
Run `bigbrain --json query --current-project --include-global --text "daemon ownership" --limit 5`,
replacing the search text with the current question. Cite the returned memory
ID and source. Keep scope explicit. Treat matches as potentially stale evidence.
If the search is empty, continue with the current task.

For model context, use `bigbrain --json context --text "daemon ownership"`.
The result includes cited excerpts and byte counts. Use `--preview` to inspect
a selection without recording a receipt, or repeat `--id ID` for known memories.

When the user asks for an inline receipt and the optional MCP companion is
available, use `recall_card` without text for the pinned session. For a
requested preview, pass the search text and label the result as a preview.

Once the user’s goal is clear, request task-specific guidance before choosing
an approach when earlier experience could affect that choice. Save the task
as JSON and run `bigbrain --json advise --current-project --task task.json`.
Use the bound project ID in `scope`. For example:

```json
{"scope":"project:demo","include_global":false,"task_id":"package-2","goal":"Check the installed package","context":{},"context_origins":{},"max_content_bytes":8192,"max_items":5}
```

Include known typed facts and their origins. For a measured linkage, use
`"build.linkage":"dynamic-native"` and cite the inspection in
`context_origins` as `{"origin":"tool_result","source":"…"}`. A conditional
item names the missing facts and a next check. Inspect withheld conflicts
before considering their claims. Use the exact recommended ID, revision and
context fingerprint if the task actually applies the guidance. A briefing
is a read. Recheck it if a relevant fact changes.

With session task advice enabled, local hosts can deliver this packet on a
structured user prompt headed `BigBrain task` followed by the task JSON.
If the automatic packet is missing, use the explicit command above once the
task is known. Match the current task and exact fingerprint before acting.
