---
name: checkpoint
description: Save requested project or global memories, prepare source-linked handoffs, and suggest reusable project lessons for reviewed global publication.
---

## Explicit requests to remember

In Claude Code, use `"${CLAUDE_PLUGIN_ROOT}/scripts/bigbrain" --claude` as
`bigbrain` below. Pass `--session "${CLAUDE_SESSION_ID}"` to every handoff
operation, including listing drafts.

Save a memory the user asks to remember in the current project by default. When
they explicitly ask to remember it across projects (for example, “guarda isso
para todos os projetos”), write it directly to the global scope. The request
authorizes that write. Use the user's stated preference or fact and its source.

```sh
bigbrain --json record --global --type TYPE --text "Requested memory" --source "Source" --key KEY
```

Use `--current-project` for a project memory. With the full BigBrain MCP,
`record` accepts `scope: "global"` or `scope: "project:ID"`. When only the
Explorer MCP is available, use the CLI. Use a fresh key for each intentional
write and preserve the database, scope, key and payload on retry. Confirm the
returned memory ID and destination.

## Project handoffs

Select the decision, supporting observation, source reference, unresolved
questions and next steps. Name the originating project. For example, link a
transport decision to the observed daemon behavior and its code location.
Keep open questions in the handoff. Offer the candidate for review before
saving automatic capture.

Stage with `bigbrain handoff stage --automatic --session SESSION`, passing one JSON object
on stdin. Use the actual host session identifier. For example:

```json
{"producer":"agent handoff","memory":{"type":"decision","text":"Use a Unix socket.","source":"design/transport.md"},"evidence":{"type":"observation","text":"The daemon owns the local socket.","source":"internal/daemon/server.go"},"open_questions":["Which OS versions have been tested?"]}
```

Use `handoff list` in the same session. Edits and dismissals require the draft
ID and the revision last reviewed. Staging preserves the draft immediately.
After review, run `bigbrain handoff save --session SESSION --id ID --revision N`.
If acknowledgement is lost, repeat the same command. Confirm each item in the
result before telling the user a handoff was saved.

## Capture an observed task result

For an authorized local learning task, keep each CLI write in a saved JSON
request with its own key. Start the experience with the task goal and known
facts. Record original observations with `evidence record`, actual approaches
with `experience attempt` and their checked executions with `experience outcome`.
A check receipt identifies the execution, what was tested and the artifact.

Use `learning prepare --experience ID --current-project` to inspect the
current evidence. Draft a bounded proposal from that bundle and submit it
with its returned source snapshot. Keep exceptions and a verification recipe
with the statement. `learning review` requires the configured review grant.
Use `--request FILE --current-project` for these writes.

With verified-result preparation enabled for the session, a user prompt headed
`BigBrain result` followed by a JSON object with `scope`, `experience_id` and
`assessment_id` can return the checked execution and current bundle fingerprint.
Use the explicit prepare command above to read the full bundle or recover
when the host skips delivery. Review any candidate before qualification.

For a later task that received advice, record its actual decision with
`application record`, citing the exact revision and context fingerprint.
Use `seen`, `skipped` or `applied` according to what occurred. Bind a later
check to the target attempt through its evidence group. Attach its execution
and check receipt with `application outcome`. Assess helpfulness separately
when there is evidence of the revision’s contribution. Compaction and an
overall success alone leave usefulness unknown.

## Reusable project lessons

When project evidence supports a lesson you would apply in another project,
suggest publishing it. Explain when it applies and show the exact text and
source reference other projects would see. Keep project-specific evidence in
the originating project. Wait for the user's approval of the global text and
source, even if they already approved the project handoff.

After approval, use the existing project proposal ID or create one from the
saved project evidence. Repeat `--evidence` for each supporting memory. Publish
from the originating project with the approved wording and a separate key.

```sh
bigbrain --json consolidate --project PROJECT_ID --evidence MEMORY_ID --key PROPOSAL_KEY
bigbrain --json publish --project PROJECT_ID --proposal PROPOSAL_ID \
  --text "Approved lesson" --source "Approved source" --approve --key PUBLICATION_KEY
```

Use the proposal ID returned by `consolidate` and report the global lesson ID
returned by `publish`.
