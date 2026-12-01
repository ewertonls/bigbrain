# BigBrain roadmap

Kadai tracks each milestone through its explicit prerequisites. Mark a phase as `done` after its required work and acceptance demonstration are complete. Independent tasks can proceed across phases when their prerequisites are met.

| Phase | Milestone |
| --- | --- |
| [00 · Technical spike](tasks/00-technical-spike/phase.md) | Decide whether to use LadybugDB and its Go binding based on tests of transactions, crash recovery, migration, and offline installation. |
| [01 · Foundation](tasks/01-foundation/phase.md) | After a daemon restart, a second agent retrieves a decision and follows one relationship to its evidence within the selected project. |
| [02 · Memory](tasks/02-memory/phase.md) | Hybrid retrieval finds the expected source for a paraphrased query, preserves direct hits, and keeps rankings isolated by scope. |
| [03 · Synapses](tasks/03-synapses/phase.md) | A query finds evidence several hops away, explains the path, and terminates on cyclic graphs. |
| [04 · Learning](tasks/04-learning/phase.md) | BigBrain derives a lesson from private observations. After approval, another project applies it and records feedback or contrary evidence. |
| [05 · Integration](tasks/05-integration/phase.md) | Two agents resume the same work. The optional MCP adapter and graph visualization respect the daemon’s scope rules and explain how each result was retrieved. |
| [06 · Codex plugin](tasks/06-codex-plugin/phase.md) | A local Codex session recovers reviewed, source-linked memories after compaction. The browser exposes retrieval, handoff review and automation. |
| [07 · Verified embedding models](tasks/07-embedding-models/phase.md) | Install a verified Blink model, inspect its effective selection and cutoff, and retain cached vectors per encoder. |
| [08 · Qualified learning across sessions](tasks/08-qualified-learning/phase.md) | A fresh task receives a qualified lesson before choosing an approach and records the exact revision applied and the observed result. |
| [09 · Revision and reviewed transfer](tasks/09-revision-transfer/phase.md) | Revise a lesson against counterevidence and transfer approved guidance to another project while keeping each project's evidence and results private. |
| [10 · Procedures, preferences and review](tasks/10-procedures-review/phase.md) | Inspect and review learning in Explorer, apply explicit scoped preferences, and export a reviewed procedure as a skill draft. |
| [11 · Automation and release evidence](tasks/11-intelligence-release/phase.md) | Verify bounded host triggers and native upgrades, and measure recommendation quality, task constraints and cost on held-out work. |

The [persistent expertise plan](docs/intelligence/README.md) maps the research package to native tasks and gives the first cross-session demonstration.

From the repository root, run `kadai ready` to find available work, `kadai show ID` to read a task’s criteria, and `kadai tree` to see the full roadmap.
