# Cross-agent handoff

The Codex writer and Claude Code reader use the local BigBrain CLI. Use a database directory accessible to both sessions on the same machine. Put `bigbrain` on both agents' `PATH` or set `BIGBRAIN_BIN` to its absolute path. The writer uses Python 3 with its standard library. The reader uses a POSIX shell.

To install for one project, run from its root and set `integration_dir` to this directory:

```sh
integration_dir=/absolute/path/to/bigbrain/integrations
mkdir -p .agents/skills .claude/skills
cp -R "$integration_dir/codex/bigbrain-handoff" .agents/skills/
cp -R "$integration_dir/claude-code/bigbrain-resume" .claude/skills/
```

1. In Codex, invoke `$bigbrain-handoff` with the database directory, project ID, decision, evidence and source for each record and the link. Codex saves a manifest and returns the IDs. Keep the manifest for retries. [Writer and manifest example](codex/bigbrain-handoff/SKILL.md)
2. In a new Claude Code session, invoke `/bigbrain-resume` with the same database directory, project ID and the three IDs from the writer. The reader verifies the recorded relationship and retrieves both sources. It also accepts a search phrase when the IDs are unavailable. [Reader](claude-code/bigbrain-resume/SKILL.md)

Both clients also run directly through the commands in their skill files for offline acceptance testing. Project skill installation follows the [Codex skill conventions](https://learn.chatgpt.com/docs/build-skills) and [Claude Code skill conventions](https://code.claude.com/docs/en/skills).

## Install the local Codex plugin

Verified profile: Codex CLI 0.172.0, macOS ARM64 27.2.1 and LadybugDB 0.17.0.
Build with `make package-macos-arm64`. Copy the complete `dist/macos-arm64`
directory to the desired location, keeping bin, lib and licenses together.

In a shell, replace the example path with the absolute installed executable:

```sh
executable="/absolute/path/to/BigBrain/bin/bigbrain"
"$executable" --help
state="${XDG_STATE_HOME:-$HOME/.local/state}/bigbrain/codex"
(umask 077 && mkdir -p "$state" && printf '%s\n' "$executable" > "$state/executable.path")
codex plugin marketplace add /absolute/path/to/bigbrain-checkout
codex plugin add bigbrain@bigbrain-local
```

For a Git installation, use `codex plugin marketplace add OWNER/REPO --ref REF`
with a revision containing the plugin catalog, then the same plugin-add command.
The checkout and native runtime can be installed in separate locations. If the
binary moves, update the pointer. A plugin-specific pointer takes precedence
when present. The launcher identifies the selected pointer in its error output.

From the target workspace, initialize an unbound project once with
`"$executable" project init PROJECT_ID`. Run `"$executable" --json plugin doctor`.
Start a local Codex session and review the plugin's SessionStart, UserPromptSubmit,
PreCompact and Stop commands through `/hooks`. Configuration, host trust and a running daemon
are independent. An explicit query can start the daemon. Automatic recall skips
a stopped daemon. The desktop hook review is described in the
[Codex hooks guide](https://learn.chatgpt.com/docs/hooks).

On startup, resume, and after compaction, SessionStart also asks the agent to
suggest durable decisions, verified findings, or reusable lessons when it
finishes substantive work. This guidance is available without a previous handoff.
The agent shows the proposed text, source, and destination in its reply. It
stages and saves the proposal through checkpoint after the user approves it.

### Task and result prompts

In Explorer settings for the current session, enable task advice or verified-result preparation
individually. Both default to off. The native command accepts a structured user prompt
from the local Codex or Claude host. For task advice, start the message with the line
`BigBrain task` and put the same JSON object used by `advise --task` on the next line.
Ordinary prompts continue normally. The project must match the bound workspace. The response
contains the native briefing and its context fingerprint. The requested UTF-8 budget
includes the heading and fingerprint, up to 8,192 bytes.

After recording a checked execution, use a separate prompt with the line `BigBrain result`
and a JSON object with `scope`, `experience_id` and `assessment_id`. A complete evidence bundle
must contain that effective, independently verified deterministic assessment. The hook returns
the target, execution, result and source snapshot. Candidate drafting and review are explicit.

Opt-ins bind to the physical BigBrain database selected for the workspace. If a different
database occupies that path, open its Explorer and enable each desired trigger again.
The adapter stores hashes for up to 64 eligible prompt deliveries per bound session and database. Host
redelivery and a new prompt with the same material each suppress repeated context. The adapter
reserves the delivery before writing its response. If the process stops at that point, the
agent can recover with the recall skill or `bigbrain advise --current-project --task FILE`.
Use `bigbrain learning prepare --current-project --experience ID` to retrieve a result bundle.
These paths also work when host delivery, trust, the deadline or the session budget prevents
automatic context. Stop and PreCompact retry at most one previously authorized handoff per
delivery. Their occurrence provides no execution result. New handoff manifests retain the
database identity across daemon restarts. For a pending manifest from an older build,
inspect the intended workspace and the `database_id` from `bigbrain --json status`.
Resume it explicitly with `bigbrain handoff save --session SESSION --id DRAFT --revision N --database-id ID`.
The native client recovers acknowledgements from that database using the reviewed requests and their original keys.
[Verified local host profiles](../docs/intelligence/evals/evidence/BB-0088-hosts.md)

In a sandboxed Codex shell, a preview can return `DAEMON_UNAVAILABLE` with
`connect: operation not permitted`. The error identifies the database's Unix
socket. A shell needs permission to connect to that socket even for a read-only
query. On the verified macOS client, a read-only permission profile using the
network proxy and an exact socket allowlist entry recovered the handoff. Use
the socket path reported for your database. [Codex permission profile settings](https://learn.chatgpt.com/docs/config-file/config-reference)

Open `"$executable" ui --session SESSION_ID` using the printed URL in a local
browser. Within Codex the CLI defaults to `CODEX_THREAD_ID` when set. The URL
contains a per-launch secret. Search, review and automation run entirely on
loopback; no Node runtime or MCP companion is required. End the foreground
viewer with Ctrl-C. The optional [desktop Explorer panel](#open-explorer-beside-a-desktop-conversation) uses a separate MCP registration. Memory review is read-only by default.

Open **Learning** in a bound project to inspect a task's attempts, assessments, source records and candidate reviews. An application receipt links to the exact revision used and preserves its original context fingerprint. **Preview briefing** evaluates the task against current knowledge and reports the delivered text size, omissions and retrieval fallback. Opening either view leaves recorded use and the last emitted recall receipt intact. **Activity** links to the retained receipt for the matching session and emission.

The same project timeline is available with `bigbrain experience list --current-project` and `bigbrain experience inspect --current-project --id ID`. A recorded check shows its assessor and artifact reference. The viewer reports whether a regular file exists within the bound workspace at inspection time. Historical verification comes from the stored check receipt.

`make test-integration` exercises the HTTP and panel reads. With Node Playwright and Chromium installed, run `python3 -B tests/acceptance/explorer_learning.py build/bigbrain --browser` to traverse the same two episodes using the keyboard. Set `CHROMIUM_EXECUTABLE` to use an existing Chromium installation.

To update, finish outstanding work, shut down the old daemon with the old
binary and its original DB selection, then replace the entire native package.
Refresh Git sources with `codex plugin marketplace upgrade bigbrain-local` (or
update a local checkout) and reinstall with `codex plugin add bigbrain@bigbrain-local`.
Check doctor, start a new session, and review changed hooks in the host.
Keep the database directory and helper state across upgrades. Restart any
separately configured MCP process after changing its workspace binding.

Use the client's plugin controls to disable BigBrain, or remove the package
with `codex plugin remove bigbrain@bigbrain-local`. Verify in a new session
that its hooks are absent. Removal preserves the separately installed native
binary, canonical database, pending drafts and frozen retry manifests.

### Review a knowledge revision

Open `bigbrain ui --review --session SESSION_ID` in the bound workspace. In **Learning**, choose an experience and **Review candidate**. Inspect the source evidence, proposed conditions, exceptions, reviewer history and exact base revision. **Compare revisions** on a knowledge revision lets you inspect two ordinals side by side. When another reviewer has advanced the head, the candidate view retains the original base and shows the intervening revision.

Select a decision and enter the reviewer and policy version configured for the project. A local candidate decision also records a rationale. Add each intended action to **Review queue**, then submit the selected items. Each item receives its own receipt or error. A stale item can be refreshed and reviewed again. After a lost acknowledgement, retry the original item to recover its receipt. A successful item stays visible when another item fails.

To transfer an accepted revision, open **Preview publication** and enter the fields intended for other projects. The daemon returns the exact public projection, including its public source and reviewer. Review and approve those fields before queuing the publication. The receiving project can inspect the new global ID and revision with global visibility enabled. [Public field contract](../docs/intelligence/contracts/learning-wire-v1.md)

The desktop MCP panel uses the same review controls with `--explorer-session SESSION_ID --explorer-review`. In Claude Code, invoke `/bigbrain-explorer review` to open its writable native pane. A normal launch supports inspection. [Explorer registration](#open-explorer-beside-a-desktop-conversation)

### Exported procedure drafts

`bigbrain skill export` writes one `SKILL.md`. The fixed `name` and `description` frontmatter use the Agent Skills layout recognized by the packaged Codex and Claude Code integrations. The Markdown body carries the applicability, exceptions, named parameters, expected observations, hazards, verification recipe and approved source revision. A host that only reads ordinary Markdown can display the same complete document. Conditions and stop checks require evaluation in the receiving environment.

Keep local exports with their project. A portable export identifies an independently approved global revision and cites its public source. The caller's values and live validation counts stay in the consuming project. A successful export is a file-generation receipt. Installation and execution are separate host actions. [Native export command](../README.md#export-a-reviewed-skill-draft)

### Open Explorer beside a desktop conversation

The optional MCP server serves the project workspace beside a conversation and compact cards inside the chat. Memory review is read-only by default. Explicit model settings and installation controls are available to the panel.
Build the native package with `make package-macos-arm64`. Register the absolute
executable once to follow the working directory of each local Codex chat:

```sh
codex mcp add bigbrain-explorer -- "$executable" mcp --explorer-workspace .
```

For a separate database, insert `--db /absolute/path/to/db` before `mcp`.
Each chat resolves its own project. In a new repository, run
`bigbrain project init PROJECT_ID` and reopen the panel. An unbound workspace opens global model settings. To pin one workspace across
all chats, replace the dot with its absolute path. The scope selector displays
the resolved project name.

In Codex Desktop, open the side panel for the conversation, open its tab menu
and select **BigBrain Explorer**. A running daemon opens **Overview** on recent memories. A stopped daemon opens **Settings** with saved intent and a disconnected active model.
Open the folder selector to change scope or global inclusion. Select a recent memory to see its source, or **Explore graph** to follow a stored link. **Pending review** opens drafts for the pinned session. The gear opens settings.
**Memories** also supports manual search. Its retrieval explanation shows the
recorded walk, including reverse traversal. The step details preserve the stored direction and source. **Activity** opens on the pinned session, or on **All sessions** when the panel
has no pin. In **History**, select a session or load older events in pages of
20. The session options stay fixed while loading more pages. History remains
available when the daemon is stopped. Each project keeps its latest 1,000 events per physical database in the
private plugin state directory. Worktrees and sessions that share the project,
database and state directory share this history. Recording starts with this
release. Each context emission records its origin, byte count and number of
memories. A reviewed handoff records the reviewed revision and its saved,
dismissed, partial or uncertain outcome. Previews and page reads do not add
events. Prompts, sources, excerpts and draft bodies stay out of the log.


**Recent activity** shows up to 20 active memories in the selected scope and
the latest observed hook times for the pinned session in project plus global.
The global-only view shows recent global records. Context emitted from a
project, including global-only recall, belongs to that project's history.
Counts with a trailing `+` are lower bounds from a bounded page.

### Conversation cards

Ask Codex to “show a BigBrain context preview for Unix sockets” to invoke
`recall_card` with a search term. A preview uses the existing context budget
without updating the receipt. To inspect a real receipt or staged drafts, pin
a session by adding `--explorer-session SESSION_ID` after the workspace path
in the registration. Use the same database, workspace, helper state directory
and session as the CLI. This registration remains pinned even if you change
chats. Use a separate registration or restart with the new session when needed.

- Ask “show the latest BigBrain recall receipt” to invoke `recall_card`
  without search text. It shows only emitted IDs, the exact UTF-8 byte count
  and matching source data. Older receipts can lack a stored retrieval reason.
- Ask “review the staged BigBrain handoff” to invoke `review_card`. A normal
  registration previews drafts. To enable **Edit**, **Dismiss selected** and
  the selection-based **Save** button in the card or panel, explicitly add `--explorer-review`
  alongside the pinned session. Only selected draft revisions go through the
  existing reviewed-write and retry path. CLI hooks do not open a card.
- Run `bigbrain ui --session SESSION_ID` for local review and policy controls,
  or `bigbrain --json context --preview --text "Unix sockets"` for a CLI preview.
  To remove the desktop registration, run `codex mcp remove bigbrain-explorer`.

[Conversation panel entrypoints](https://developers.openai.com/plugins/build/extensions) · [MCP Apps UI resources and tool results](https://developers.openai.com/plugins/build/chatgpt-ui)

## Install the local Claude Code plugin

From the BigBrain checkout, build the native executable and install the plugin
from the local marketplace. On macOS ARM64, keep the package's adjacent
`bin` and `lib` directories together:

```sh
make package-macos-arm64
executable="$PWD/dist/macos-arm64/bin/bigbrain"
"$executable" --help
config="${XDG_CONFIG_HOME:-$HOME/.config}/bigbrain/claude"
(umask 077 && mkdir -p "$config" && printf '%s\n' "$executable" > "$config/executable.path")
claude plugin install bigbrain --marketplace . --scope user
claude plugin details bigbrain@bigbrain-local
```

Start a fresh `claude` session in the target workspace. Run
`/bigbrain:setup` to check the binding. For a new workspace, choose the project
ID and run `bigbrain project init PROJECT_ID`. The package supplies
`/bigbrain:recall`, `/bigbrain:checkpoint` and `/bigbrain:explore`.
The three lifecycle hooks use the same executable as the skills. Automatic
recall uses a running daemon and the existing BigBrain session policy.
Codex and Claude can share the same database and project. Drafts, policy and
recall receipts belong to their originating session.

Open `/bigbrain-explorer` for the bound workspace. **Overview** shows recent
memories and a sample of their stored links. Use the folder selector to switch
between project, project plus global, and global. **Memories** includes search,
sources and retrieval paths. **Graph** lets you inspect a node or relationship,
follow its neighbors and view recorded feedback. The desktop draws the network
as a diagram and the terminal shows its directed links as text.
**Activity** offers the same session filter and paginated history as the Codex
panel. Recent records and the pinned session's latest hooks appear below it. Open **Settings** for recall policy, context previews
and handoff review. Model settings follow the folder selection. Compare saved intent
with the active daemon, search or install a catalog revision, change the global
directory, or restore project inheritance. When the daemon is stopped, a bound
pane offers **Start daemon** in Settings.
Use Tab or the arrow keys to focus a control, Enter to activate it and Esc to
close the pane. The mod starts a local viewer for the current project and
session while the pane is open. Closing it leaves the shared database daemon
running. The Explorer needs a native build supporting `plugin doctor --start-daemon`
and `ui --connect-only`. The browser viewer is also available through
`bigbrain ui --session SESSION_ID`.

The Claude launcher reads the executable pointer above, falling back to the
shared pointer in `${XDG_STATE_HOME:-$HOME/.local/state}/bigbrain/codex` or
`BIGBRAIN_CODEX_STATE`. An absolute path in `$config/state.path` selects a
different private helper state directory for all three Claude entry points.

For development, load the package for one session with
`claude --plugin-dir ./plugins/bigbrain`. Check changes with
`claude plugin validate ./plugins/bigbrain` and `claude plugin test ./plugins/bigbrain`.
For an installation from the local checkout, keep the checkout in place.
After updating it, start a new session or run `/reload-plugins`;
use `claude plugin update bigbrain@bigbrain-local` for a versioned update.
Remove the user installation with `claude plugin uninstall bigbrain@bigbrain-local --scope user`.
