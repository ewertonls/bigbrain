# Integration and user experience specification

**Status:** proposed behavior for implementation planning. The inspected baseline is [BigBrain `4baf1c02472d497e6cd87ef82991387d99bb06f3`](https://github.com/ewertonls/bigbrain/commit/4baf1c02472d497e6cd87ef82991387d99bb06f3), 2026-11-30. This is a functional UX specification, not a claim that the described learning screens exist.

The conceptual commands below are proposals: `experience start/attempt/outcome`, `advise --task`, `learning prepare/submit/review`, `application record/outcome`, `knowledge history/reconcile` and `strategy export`. BB-0067 settles the wire design. BB-0071, BB-0073 and BB-0077 deliver the first command syntax with their domain operations. [Native task map](../README.md#task-map) · [Architecture diagrams](../diagrams/README.md) Do not paste examples into an old binary expecting them to work.

## 1. Product interaction model

The user should experience an agent that brings relevant lessons into the next decision, explains why they apply, and learns from a verified outcome. The normal flow should not require maintaining a graph manually.

Use three complementary surfaces:

| Surface | Primary purpose | Required properties |
| --- | --- | --- |
| CLI and machine-readable JSON | Host-independent agent integration and reproducible workflows | Complete domain contract; explicit scope; stable errors; saved retry keys; no dependency on MCP |
| Existing Explorer | Review evidence, lessons, applications, revisions and policies | Clear state, source links, bounded queries and deliberate write actions |
| Optional host panel/cards | Show a brief receipt or focused review during work | Same backend contract; honest host capability; read-only when review writes are unavailable |

The daemon stores and validates durable state. A connected agent performs semantic interpretation and proposal writing. No daemon-held LLM credentials, mandatory inference service, container stack or additional graph service is required.

Automatic behavior must follow an explicit standing policy. For example, a user can allow project-local experience capture for a selected repository once. Avoid asking again for every observed event when that policy authorizes it. Keep global publication, activation of generated executable skills and other scope-expanding actions separately identifiable. The interface must distinguish draft storage from accepted advice.

## 2. Existing surfaces to extend

The browser viewer is embedded in the Go executable through `viewerFiles` and `viewerPages`. `uiCommand` binds a loopback port, uses a per-launch token and validates origin. `viewer.currentBinding` pins a workspace; an unconfigured workspace may manage global models but does not acquire memory/session access. `readVisible` enforces the bound scope or global read selection. Preserve these boundaries for new routes. [Viewer implementation](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/cmd/bigbrain/ui.go)

Existing web views include Overview, Memories, Graph, Activity, Settings and handoff review. Model settings and daemon-effective provenance are already implemented. The optional Explorer MCP exposes app-only tools and shares the viewer handlers; write review controls require the existing explicitly enabled review mode and a pinned session. [Explorer web](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/cmd/bigbrain/web/explorer.js) · [Panel](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/cmd/bigbrain/explorer_panel.go)

Recommended information architecture:

| Navigation | Content |
| --- | --- |
| Overview | Current task briefing when a task is selected; recent learning activity; useful entry points |
| Memories | Existing source-memory browse/search with unchanged investigative behavior |
| Learning | Tabs for Experiences, Lessons and Strategies; review queue belongs here |
| Graph | Existing relationships plus typed learning relations, scoped and inspectable |
| Activity | Human-readable event history and exact receipts, with filters |
| Settings | Existing model settings, plus learning/recall policy and their effective source |

Do not create a separate top-level screen for every conceptual feature. Negative knowledge is a lesson type; applicability is a field; uncertainty is a visible state; transfer is an action on a qualified version.

## 3. Agent workflow and lifecycle

### Before substantive work

The agent supplies a short task description and relevant explicit context, such as language, framework/version, operating system, deployment constraints and intent. Avoid indiscriminate repository or transcript capture. The engine retrieves qualified candidates within the chosen project/global policy, applies conditions and returns a bounded advice packet.

The host can then display a compact briefing or include it in its context. The receipt identifies exact versions and bytes produced. It proves what the integration delivered, not that the model followed it or that the advice improved the task.

If the task is routine or no reliable relevant knowledge exists, the agent proceeds without forcing a learning interaction.

### During work

Record only useful attempts and observations: the problem, action, observed result, evidence references and conditions. Several terminal messages from one test run remain one evidence episode. A host error, user interruption or unavailable service must not be mislabeled a failed strategy.

When advice actually influences an attempted action, create an application record referencing that version. Viewing the card or retrieving the lesson alone is insufficient.

### After substantive work

Attach outcome evidence with verifier provenance. A build/test report is stronger than an unsupported agent assertion, but it verifies only what that test covered. Keep outcome confidence, factual confidence and personal preference authority separate.

If new evidence warrants learning, prepare a bounded synthesis input. The host agent drafts a structured candidate and submits it for policy-appropriate review. The engine checks scope, source freshness, expected versions and duplicate evidence identity. Accepted versions can become eligible for future advice; drafts remain inspectable.

### Session startup, compaction and shutdown

The current hooks are limited to two seconds and currently recover saved seeds/handoffs. Preserve that limit. Do not run reflection, corpus-wide scans or LLM requests inside hooks. Use startup to recover an existing bounded briefing and provide the agent with the explicit task-aware workflow.

A task-aware automatic trigger requires a verified host capability. The portable first release can use an agent skill and explicit CLI invocation. Stop/PreCompact can record an already prepared receipt or retry a previously authorized frozen write; they must not invent outcomes for unfinished work.

## 4. Task briefing flow

**Entry points:** explicit task-advice CLI, agent skill, Overview “Prepare briefing,” or a structured task prompt through an authorized host hook.

| Region | Content and behavior |
| --- | --- |
| Header | Task title, project, selected global inclusion and snapshot time |
| Context | Compact relevant conditions; unknown fields are marked unknown rather than inferred silently |
| Advice list | At most five eligible items initially; each shows recommended action, applicability, exception and evidence summary |
| Reason | “Included because…” with matching task conditions and relevant prior applications |
| Evidence | Source/revision links; independent episode count; verification type; unresolved contradictions |
| Footer | Exact UTF-8 bytes and budget; omitted item count with reasons; retrieval/model fallback if any |
| Primary action | Use/emit briefing through the supported integration; no implied task execution |
| Secondary actions | Preview, inspect evidence, mark a condition incorrect, or continue without advice |

Example content for a hypothetical native-library distribution task:

| Field | Example |
| --- | --- |
| Advice | Validate the installed package in a clean environment before relying on development-machine paths |
| Applies when | The executable depends on a separately distributed native shared library |
| Exception | A verified fully static artifact may need a different deployment check |
| Evidence status | One verified packaging episode; additional independent validation needed |
| Suggested check | Inspect the packaged loader paths and execute the installed artifact outside the checkout |
| Confidence display | “Limited evidence” with supporting episodes, not an unexplained probability |

This example is illustrative, not a documented BigBrain incident.

Empty states must be specific:

- **No relevant qualified knowledge:** continue normally; allow memory search as investigation.
- **Conditions incomplete:** show the one missing condition that controls applicability; do not claim certainty.
- **Only drafts/disputed candidates:** provide an optional evidence section labeled accordingly; no strong recommendation.
- **Daemon unavailable:** show recoverable status; skip automatic injection within its deadline.
- **Budget exhausted:** preserve essential conditions and attribution; omit whole advice units when necessary.

Keep preview and emitted receipt visually distinct. A preview must not replace the “last emitted” receipt or count as an application.

## 5. Experience timeline flow

**Entry points:** Learning → Experiences, a task reference, or an application link.

| Timeline element | Required fields |
| --- | --- |
| Task start | Goal, scope, agent/model provenance when available, environment/context |
| Attempt | Ordered action summary, relevant conditions, exact referenced strategy version if used |
| Observation | Observed result, verifier, evidence reference/hash, timestamp |
| Interpretation | Proposed explanation with its producer and evidence; clearly separate from observation |
| Outcome | `success`, `failure`, `partial`, `blocked` or `unknown`; interruption alone leaves the result unknown |
| Learning result | Linked draft/accepted lesson versions and any review decision |

Provide a list view by default, with expandable evidence. A graph is an optional explanatory view rather than the only way to inspect a task. Preserve the distinction between a failed attempt inside a successful task and a failed overall task.

The timeline should support correcting an incorrect attribution through a new sourced event, not by silently rewriting history. Duplicate transport delivery should be indicated as a replay when useful; it must not create another visible success.

When an evidence file is missing or a source is invalidated, show that state at the affected observation. Do not render a broken source link as if the evidence had been checked.

## 6. Lessons queue and review

**Entry points:** Learning → Lessons → Needs review, a submitted candidate, or the task completion receipt.

The queue should be prioritized by actionable relevance and readiness, not simply by the number of generated drafts. Group repeated proposals derived from the same episode. Limit background proposal volume to avoid making the product a second task inbox.

| Review field | Required presentation |
| --- | --- |
| Proposed lesson | Editable advice text |
| Applicability | Structured conditions with a readable summary |
| Exceptions | Conditions where the advice should not be used |
| Supporting evidence | Independent source episodes with verifier/status |
| Contrary evidence | Visible counterexamples, conflicts and scope |
| Rationale | Producer explanation, labeled as interpretation |
| Destination | Current project or explicitly selected reviewed global publication |
| Status | Draft, needs evidence, accepted, rejected or superseded according to the final lifecycle |
| Review action | Accept locally, request evidence, revise, reject or prepare transfer |

A single local observation may justify a narrowly scoped caution while remaining insufficient for a broad universal rule. The review interface must let the reviewer narrow the claim instead of forcing an all-or-nothing truth judgment.

Reuse existing review patterns: selected items, exact reviewed revisions, disabled controls while a request is pending, per-item outcomes and preserved retry state. The current handoff reviewer does this through `mountReview`, `draftAction` and `saveHandoff`; it is a useful interaction precedent, not a complete knowledge-version backend. [Current review UI](https://github.com/ewertonls/bigbrain/blob/4baf1c02472d497e6cd87ef82991387d99bb06f3/cmd/bigbrain/web/review.js)

A stale-version error should preserve the user's unsubmitted edits and show what changed. Do not silently apply an old review to a new proposal revision. Batch review must report partial outcomes accurately.

The implemented Explorer binds review mode to the selected project, database and session. The local HTTP bridge and app-only MCP tools preserve the saved CLI request, expected revision, source snapshot and idempotency key for each selection. A batch can contain up to 16 decisions. A successful retry returns the original receipt. The review queue displays the daemon's result for each item. [Review workflow](../../../integrations/README.md#review-a-knowledge-revision) · [Native two-reviewer acceptance](../../../tests/acceptance/explorer_review.py)

## 7. Revision comparison and adaptive strategies

**Entry points:** lesson/strategy detail → History or Compare, or a proposed update.

| Comparison region | Display |
| --- | --- |
| Identity | Stable strategy family and two exact immutable version IDs |
| Content changes | Added/removed action steps and rationale |
| Applicability changes | Broadened/narrowed conditions and new exceptions |
| Evidence changes | New supporting episodes, withdrawn evidence and counterexamples |
| Outcome changes | Results attributed to each exact version, with sample sizes and unknown outcomes |
| Decision | Keep current, accept candidate, narrow scope, or create a new revision using earlier accepted content |

Use side-by-side fields on wider screens and sequential sections on narrow screens. A large textual diff alone is inadequate when the meaningful change is a prerequisite.

Do not label version B “better” merely because it has more successes from easier tasks. Show the matched evaluation, task population and uncertainty when available. A rollback creates a new monotonically increasing revision containing the selected earlier content, revalidates its current support and applicability, and retains its revert provenance. The head advances with an expected-current-revision check; it never resets to an old revision number. Future selection changes while historical application records remain attributed to the exact versions originally used.

Strategy export should produce a reviewable artifact with version, applicability, source lineage, required tools and limitations. Export and install/activate are separate actions. A procedure can be exported as guidance before it is eligible to become executable automation.

## 8. Evidence inspection and graph behavior

Evidence detail must show the original source, current availability, recorded timestamp, content/version identity, verifier, scope and how the proposed lesson derives from it. Expand source excerpts only within authorized scope.

In the graph:

- Distinguish observed sequence, derived-from support, applicability, contradiction, application and supersession.
- Preserve stored direction and traversal direction.
- Treat “caused by” as an asserted hypothesis unless the evidence and review justify a stronger label.
- Do not render edge thickness as probability of truth if it reflects retrieval weight.
- Offer keyboard-accessible list details equivalent to the visual graph.
- Apply visibility checks to node counts, excluded-edge explanations and ranking reasons.

Treat retrieved text and source references as data. Escape text and Markdown appropriately; do not turn stored content into browser HTML or executable commands. A source reference can be displayed without granting arbitrary filesystem or network access.

## 9. Cross-project transfer review

**Entry point:** accepted local lesson → Prepare transfer.

The review should show two clearly labeled panels:

| Private working context | Public content proposed for other projects |
| --- | --- |
| Original task/attempt sources and detailed rationale | Approved generalized advice |
| Project-specific paths, identifiers and excerpts | Explicit approved applicability and exceptions |
| Private counterexamples | Approved limitations and verification summary |
| Internal provenance links | Public source reference and published version identity |

The reviewer must see exact public fields. Do not hide a private path in metadata while presenting only sanitized text. Publication validates all fields and creates a distinct public version.

After another project applies that version, the application/outcome remains local to that project by default. Global counts must not silently aggregate private evidence. Explicitly reviewed public evidence can support a later public revision.

If private source evidence changes or is removed, create a local review-needed state. A change to global advice requires an appropriate public review/update, preserving the existing cross-project isolation guarantee.

## 10. Settings and effective policy

Keep the existing model controls and their provenance. Add learning settings with the same clear distinction between configured intent and effective behavior.

| Setting | User-facing meaning |
| --- | --- |
| Project experience capture | Which selected observations can be stored for this project |
| Task briefing | Manual, agent-requested or verified automatic trigger |
| Included scopes | Project only or project plus approved global knowledge |
| Learning mode | Disabled, propose only, or policy-approved local qualification |
| Transfer review | Which authorized reviewer can approve the exact public projection and whether publication is available |
| Context budget | Exact byte limit and maximum items; token estimates separately labeled |
| Proposal budget | Maximum pending/repeated candidates and work-per-run limits |
| Evidence retention | What remains after source removal, rejection or export |
| Source/override | Project, global, environment, built-in default or host capability where supported |

Do not present unsupported automatic modes as enabled merely because a toggle was saved. Show “configured, unavailable in this host” or “waiting for active daemon” when applicable. Verify actual host hook support during implementation; do not assume Codex, Claude and another client share every event.

Keep implementation internals in expandable diagnostics. Normal users need to know what is captured, what will be applied, what is shared and why a feature is unavailable.

## 11. Accessibility, failure handling and acceptance

Every new flow needs keyboard access, visible focus, readable labels, explicit busy/error states, and a useful narrow-screen layout. Do not rely on color alone for accepted/disputed/unsupported status.

Required behavioral acceptance scenarios:

1. Preview a task briefing, inspect evidence, emit it, and verify the receipt still identifies the exact versions and byte count.
2. Inspect the same lesson repeatedly; utility and success counts remain unchanged.
3. Record an application and a verified outcome; only that exact version/episode receives the evidence.
4. Submit a candidate from stale evidence; preserve the draft and display the reason without activating it.
5. Review a local lesson, prepare transfer, and verify that another project sees only approved public fields.
6. Compare two strategy versions with different applicability; restore earlier content through a new reviewed revision without changing old outcomes or allowing a stale write to pass.
7. Open the viewer without a configured project; preserve models-only access until explicit binding.
8. Run with a legacy daemon or unavailable host capability; new controls explain recovery while old search remains usable.
9. Complete a host integration test through real CLI/daemon transport; separately label fixture-only panel tests.
10. Confirm no extra generative-model service, Docker runtime or mandatory MCP registration is required for the core workflow.
