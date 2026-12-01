# BigBrain

BigBrain stores local memories and the relationships that connect them. A
later session can find a decision and follow it to the original evidence.
Projects can propose lessons, publish reviewed text, and compare it with
new evidence. BigBrain stores the graph in LadybugDB 0.17.0. Stop a running
daemon before starting the new binary so it can migrate the database.

The [persistent expertise specification and task map](docs/intelligence/README.md) describes the planned intelligence capabilities and how to implement each phase.

## Local development

BigBrain uses the official Go binding and native LadybugDB library, both at
`v0.17.0`. The native archives target macOS 13.3 or newer and glibc-based
Linux on ARM64 and x86-64. Install Go 1.26 or newer, GNU Make, a native C
toolchain, curl, tar, and either `sha256sum` or `shasum`. Use a Go toolchain
for the architecture of your shell. On macOS the Xcode Command Line Tools
supply Make and the compiler.

```sh
git clone https://github.com/ewertonls/bigbrain.git
cd bigbrain
make setup
make build
make test
make run ARGS="--help"
```

`make setup` verifies the release archive's SHA-256 checksum and installs
the header and shared library in `lib-ladybug/`. Subsequent builds and tests
reuse that installation. Go fetches the binding through the regular module
dependency in `go.mod`. This follows [Option 2 in the binding README](https://github.com/LadybugDB/go-ladybug/blob/v0.17.0/README.md#option-2-add-the-compiled-libraries-to-your-project).

The Makefile sets the `system_ladybug` build tag and embeds the checkout's
library path in the executable and test binaries. You can run
`./build/bigbrain` directly. Rebuild after moving the checkout.
`make clean` removes the local executable and keeps the downloaded library.

## Build and install

On an Apple Silicon Mac, run `make package-macos-arm64` and copy the entire
`dist/macos-arm64` directory to the installation location. Launch its
`bin/bigbrain` by absolute path. Preserve its executable bit and keep
`lib/liblbug.0.dylib` and the bundled licenses alongside the `bin` directory.
The loader resolves the library relative to the executable, so the installation
can move independently of the source checkout. The bundle records macOS 13.3
as its deployment minimum. The tested OS versions, upgrade and rollback steps
are in the [native release evidence](docs/intelligence/evals/evidence/BB-0097-native-release.md).

From the source checkout on a machine with Docker:

```sh
docker build --platform linux/arm64 --target package --output type=local,dest=dist .
```

Copy the resulting `dist/bigbrain` directory to the Linux ARM64 machine and
run `bin/bigbrain` from that directory or add `bin` to your PATH. Keep the
bundled `lib` directory beside `bin`. Git is needed for shared worktree
configuration. Standalone project directories work without Git.

The database defaults to `$XDG_DATA_HOME/bigbrain`, or
`~/.local/share/bigbrain` when the variable is unset. Use `--db DIR` to select
another database directory. The first data operation starts the daemon.
BigBrain creates the directory if needed. An existing directory must be
owned by your account and private to it. `bigbrain status` checks the daemon
and `bigbrain shutdown` waits for it to finish. Startup and runtime diagnostics
are written to `daemon.log` in the database directory.

In a configured repository, run `bigbrain db-path` to print the absolute path to
`memory.lbug`. You can also select `--project ID` or `--global`. All scopes
in the selected database directory share this file. The command works before
the first write and while the daemon is stopped.

```sh
bigbrain db-path --project orbit
bigbrain --db ./dev-data --json db-path --global
```

JSON output includes the resolved `scope`, `directory`, and `database_file`.

Use `bigbrain help` to list commands. Run `bigbrain query -h` or
`bigbrain help query` to see the query flags, descriptions, and defaults.

## Import a Markdown directory

From a configured project, import its documentation and search the imported text:

```sh
bigbrain import docs/
bigbrain query --mode text --text "deployment"
```

Use `--project ID` to name the destination directly or `--global` to import into the
global collection. The importer recursively reads UTF-8 `.md` and `.markdown`
files, ignores extension case, and skips hidden entries, symlinks and blank files.
Each section starting with a Markdown heading (`#` through `######`) becomes a
semantic memory. Text before the first heading is included, and sections over
64 KiB are split into smaller memories. Each memory cites its starting line,
such as `docs/deploy.md#L12`. Project imports use paths relative to the Git
worktree when available. Global imports and files outside Git use absolute paths.

Run the same import again to pick up changes. BigBrain reuses memories with the
same scope, source location and content. Edited or moved sections create new
memories, and previous versions remain searchable. If an import stops partway
through, fix the reported error and rerun it. Add `--json` for counts of nonblank
files processed (`files`), new memories (`created`) and existing ones (`replayed`).

## Record and retrieve evidence

```sh
bigbrain project init orbit

bigbrain --json record --key orbit-decision-12 \
  --type decision --text 'Orbit sends readings in batches.' --source 'Decision 12'
bigbrain --json record --key orbit-test-7 \
  --type observation --text 'The receiver accepts only one request per minute.' --source 'Test 7'

# Substitute the two IDs returned by record.
bigbrain --json link --key orbit-review-12 \
  --from DECISION_ID --to EVIDENCE_ID --type justified_by --weight 1 \
  --source 'Review of Decision 12'

bigbrain shutdown
bigbrain --json query --text Orbit --limit 2
```

The optional `record --type` accepts `semantic`, `episodic`, `procedural`,
`decision`, `preference`, `entity`, or `observation`. A query returns
`type: "unknown"` for an untyped memory. Opening a Foundation database
migrates it in one transaction and preserves IDs, sources, links and
previously issued write receipts.

When creating a link, use `--weight` for retrieval priority and optional
`--confidence` for the strength of the supporting evidence, from 0 to 1.
Omitting confidence leaves it unknown. Query and history paths expose
`confidence`, `created_at`, `activation_count` and `last_activated_at` when
known. A new link records its creation time and starts with zero activations.
Older links omit attributes that were never recorded. Reading a link leaves
its attributes intact.

Run `bigbrain project init ID` once in the project directory. Outside Git,
it saves the ID in `.bigbrain-project` in the current directory. The CLI
and MCP use the nearest such file when started in a subdirectory. Initializing
a nested directory gives it its own project. In a Git repository, the Git
common directory takes precedence and all linked worktrees share the ID.
If Git is unavailable in a worktree, pass an explicit scope.
The database stays in its usual location.

Once configured, CLI writes such as `record` and
`import` default to that project. Reads (`query`, `graph`, `history`, and
`feedback-history`) include the configured project and the global collection.
Use `--include-global=false` to read only the configured project.

An explicit `--current-project` or `--project ID` selects just that project
unless you add `--include-global` on a read. Use `--global` to select the
global collection directly. Without a configured project, supply a scope or
run `bigbrain project init ID` in the project directory.

Use `publish` to share a reviewed lesson from a project. Use the project scope to
link a project memory to a global memory in either direction. The project
owns the relationship. Both endpoints and the relationship must be visible
for a query to return its path, source or ranking contribution.

Use `--id ID` for an exact lookup. The CLI defaults to hybrid retrieval
with a limit of ten results. Use `--mode text` for text matches alone or
`--mode associative` to list text matches first, followed by related
memories. A v1 request that omits `mode` uses associative retrieval.

In associative and hybrid modes, `--max-depth` sets how many relationships
to follow (1–3, default 1). `--max-neighbors` limits distinct neighbors per
node (1–10, default 5). Both directions are eligible. Each step considers
only visible relationships and active memories, and skips memories already
on that path before applying the neighbor limit. At depth 1, associative
mode retains the Foundation response format. It orders indirect matches by
link priority, adjusted for confidence when known, and omits `graph_score`.

```sh
bigbrain --json query --current-project --mode associative --text Orbit \
  --max-depth 3 --max-neighbors 2
```

For associative queries at depth 2 or 3, the starting score is normalized
BM25. Hybrid queries start from the combined text and vector score at any
depth. Each hop multiplies the previous score by `0.8 × weight / (1 + weight)`.
Known confidence adds a factor of `(1 + confidence) / 2`. Unknown confidence
uses a factor of 1. A zero-weight link contributes no activation in hybrid
mode and remains traversable in associative mode.

Each destination keeps its strongest graph contribution. Equally strong
paths to the same memory favor fewer hops, then the lexicographically
smallest sequence of relationship IDs. For a one-hop match, the relationship
is in `reason.path`. For a two- or three-hop match, `reason.steps` lists the
relationships in traversal order, `reason.hops` gives their count, and
`reason.path` equals the last step. Each step identifies the relationship,
its type, stored endpoints, traversal direction, and source.

For example, with stored links `A → B ← C`, a search from A can reach C
through B. Its explanation contains these two steps.

| Step | `from_id` | `to_id` | `type` | `direction` | `source` |
| --- | --- | --- | --- | --- | --- |
| 1 | A | B | justified_by | forward | Decision review |
| 2 | C | B | corroborates | reverse | Lab review |

The second step goes from B to C while preserving the stored endpoints
`C → B`. The match's top-level `source` identifies the evidence for memory C,
such as `Trial 7`. The two step sources identify the reviews that recorded
the relationships.

## Offline hybrid search

Choose **blink-english** for a small English model (8,398,789 bytes), or
**blink-multilingual** (71,417,492 bytes) for searches across languages.
On the evaluation corpus, English found all seven original English sources.
Multilingual found all three held-out PT-BR paraphrases over English memories,
which English missed. [Retrieval results](docs/MEMORY-EVALUATION.md#english-blink-admission)

**blink-code** (17,565,398 bytes) supports searches by symbol or description.
On ten Go functions, all three models found the expected source for each of
six queries. Code Blink returned ten irrelevant results, English eight and
multilingual nine. Install it with `bigbrain model install blink-code`.
[Code retrieval results](docs/MEMORY-EVALUATION.md#code-blink-admission) · [Code release checksums](scripts/blink-code.sha256)

BigBrain runs the WordPiece tokenizer, pools the packed int8 rows and normalizes the
256-dimensional result in Go. Search the built-in catalog by alias, repository
or keyword. List shows verified installations. Both commands work offline.

```sh
./build/bigbrain model search Portuguese
./build/bigbrain model install blink-multilingual
./build/bigbrain model list --json
./build/bigbrain model use blink-multilingual --global
./build/bigbrain query --current-project --mode hybrid --text 'cópias de segurança'
```

Use `bigbrain model install blink-english` and `bigbrain model use blink-english --global`
to select English. Install accepts either alias or full repository name. It downloads
`config.json`, `tokenizer.json` and `model.safetensors` at the pinned revision. It checks
their sizes and SHA-256 hashes and loads the bundle before publishing it.
A repeat install verifies the files locally. Byte progress goes to stderr.
Use `--json` for a versioned result or error on stdout.
[Multilingual release](https://huggingface.co/minishlab/blink-multilingual-64M-int8/tree/de97a396996d93b039aa48463ab34f5459657529) · [Multilingual checksums](scripts/blink.sha256) · [English release](https://huggingface.co/minishlab/blink-8M-int8/tree/77b76fc18377f652b55eced0e361fe17f72ea71d) · [English checksums](scripts/blink-english.sha256)

**Model selection.** Install makes the revision available to every project.
`model use` selects an installed revision by alias or repository name and saves
its exact revision. A project inherits the global selection until it sets its
own. Without either selection, hybrid queries fall back to associative search.

```sh
./build/bigbrain model use blink-multilingual@de97a396996d93b039aa48463ab34f5459657529 --current-project
./build/bigbrain model inherit --project my-project
./build/bigbrain model reset --global
```

`use`, `inherit` and `reset` use the current project by default. Linked Git
worktrees share their project ID. Use `--project ID` outside the repository to
address the same choice. A project reset restores inheritance. A global reset
clears the global selection and preserves explicit project choices.

**Shared model directory.** On Linux and macOS the default is
`$XDG_DATA_HOME/bigbrain/models` when `XDG_DATA_HOME` is absolute, otherwise
`~/.local/share/bigbrain/models`. An absolute directory override applies to
every project and database using the same settings file. Each revision occupies
one `<directory>/<alias>/<revision>` directory.
The store and its parent directories must be owned by you or root and protected
from writes by other users. Root-owned sticky directories such as `/tmp` are
accepted.

```sh
./build/bigbrain model dir "/absolute/path/to/shared models"
./build/bigbrain model dir --json
./build/bigbrain model dir --reset
```

Changing or resetting this setting only changes where BigBrain looks. Files
stay where they are. `model dir` shows the configured selections, expected
paths and local availability. If a revision is missing, switch back to the
directory containing it or run `model install` explicitly in the new directory.
If its files are damaged, move that revision aside and install it again.
For an offline setup, copy a verified revision into the same directory layout
and select it with `model use`.

Settings are stored in `$XDG_CONFIG_HOME/bigbrain/models.json` when
`XDG_CONFIG_HOME` is set to an absolute path. The default file on Linux is
`~/.config/bigbrain/models.json`. On macOS it is
`~/Library/Application Support/bigbrain/models.json`. Clients and a daemon
using that file and an explicit models directory resolve the same installation,
even with different data homes. The daemon reads settings for each hybrid
query. A query already in progress finishes with the model it started with.

**Session overrides.** A serving daemon's `BIGBRAIN_EMBEDDINGS` takes precedence
over project and global choices. Set it to a local Blink bundle directory or
a word2vec file. `BIGBRAIN_VECTOR_INDEX=off` takes precedence over both and
forces associative fallback. Restart the daemon to change its environment.
Variables set only on a later client leave the running daemon's choices intact.
The settings file contains only persistent choices.

**Model status.** Inspect the current project, an explicit project ID, or the
global settings. Outside a configured project the command shows global settings.

```sh
./build/bigbrain model status
./build/bigbrain model status --project my-project --json
./build/bigbrain model status --global
```

The JSON result pairs local `configured` intent with `active` from the serving
daemon for the requested scope. `daemon` identifies the process. `active` is
null when live status is unavailable. Reading status leaves a stopped daemon
stopped. A ready model can encode a new query. A particular query can still
lack a usable embedding or visible documents.

The model source identifies the selection. The identity source identifies
catalog metadata, and the path source identifies the models directory or the
daemon environment override. The cutoff and vector switch each have their own
source. A local word2vec file reports its format and path. A local Blink path
gets a repository and revision when its bytes uniquely match a catalog entry.
Use the reported fallback and recovery action when a model cannot serve queries.

Explorer **Settings** uses this same report. Select **Refresh status** after a
CLI edit. The folder selector controls project or global model selection.
**Inherit global model** clears the project's choice. Catalog search and status
work offline. **Install model** starts an explicit download with progress and
cancellation. The directory picker applies globally and accepts absolute paths.

**Minimum cosine.** Hybrid search admits a vector candidate when its cosine
is at least the cutoff. The serving daemon resolves this field independently
of the model choice. In order, it uses `BIGBRAIN_VECTOR_MIN_COSINE` from its
own environment, the project's override, the global override, then the loaded
model's default. English Blink and Code Blink each calibrated to **0.20**.
Multilingual Blink uses **0.15** and word2vec uses **0.45**. A cutoff must
be a finite number from −1 through 1, inclusive.

```sh
./build/bigbrain model cutoff --set 0.25 --global
./build/bigbrain model cutoff --set 0 --project my-project
./build/bigbrain model cutoff --project my-project --json
./build/bigbrain model cutoff --reset --project my-project
./build/bigbrain model cutoff --reset --global
```

`model cutoff` shows the persisted override for that scope and its source.
A project reset restores cutoff inheritance. A global reset restores the
loaded model's default for inheriting projects. Edits apply to the next hybrid
query and reuse the existing vectors, including global memories. A running
query keeps its starting cutoff.

For a session override, set `BIGBRAIN_VECTOR_MIN_COSINE` before starting the
daemon. An empty value restores normal inheritance. An invalid value produces
`invalid_vector_cutoff` and associative results until the daemon starts with
a valid environment. A Blink directory supplied by path gets its catalog
default when the three loaded files match a verified revision. A compatible
local bundle with different bytes returns `model_cutoff_required` and
associative results until you set an explicit cutoff. Lexical matches and
graph neighbors can still appear at high cutoffs.
[Cutoff study and no-answer controls](docs/MEMORY-EVALUATION.md#cutoff-study-with-no-answer-controls)

A regular file selects the word2vec backend. It accepts plain or
gzipped text with a vocabulary size and dimension in the header, and preserves
the original case lookup with lowercase fallback. Use the 50-dimensional GloVe
Wiki/Gigaword model to reproduce the baseline.

```sh
mkdir -p build/models
curl -fL -o build/models/glove-50.gz https://github.com/piskvorky/gensim-data/releases/download/glove-wiki-gigaword-50/glove-wiki-gigaword-50.gz
# On macOS, use shasum -a 256 -c - in place of sha256sum -c -.
echo '5c55f98957aa9fed8d2ac5fb1dcff57af3b23c5a3ee7af3f7945f8d49198eb24  build/models/glove-50.gz' | sha256sum -c -
export BIGBRAIN_EMBEDDINGS="$PWD/build/models/glove-50.gz"
./build/bigbrain shutdown
```

The result includes the memory source and a `reason` with the contributing
BM25 terms and score, cosine similarity, or strongest visible graph contribution.
A path identifies its stored direction, traversal direction, owner, weight
and source. The final score combines normalized BM25, cosine and the best
weighted graph contribution. Ties break by memory ID. The `count` includes
the unique candidates before the output limit.

LadybugDB determines which memories and edges are visible. A private
`memory.lbug.vectors` file next to the graph stores derived vectors by scope,
encoder fingerprint and memory ID. Each lookup verifies the current memory
text and a checksum. The fingerprint covers the model files and encoder
version. Projects using the same encoder share its global vectors. A hybrid
query uses one encoder for its search text, project memories and included
global memories. Changing the cosine cutoff reuses the same vectors.

The daemon keeps one active encoder and search indexes for global and the most
recently searched project. On disk, each scope retains the four most recently
**created** encoder namespaces. The first committed batch for a fifth evicts
the oldest for that scope. Switching back to a retained encoder or restarting
reads its valid vectors without rewriting the cache. Revisiting an evicted
encoder rebuilds that scope on demand. bbolt reuses freed pages, so the file
can keep its previous size.

Older cache files upgrade in place. When a namespaced entry is missing or
invalid, BigBrain checks the old slot against the selected encoder and current
text. A match moves into the namespace in one transaction. An intact legacy
slot can remain available for a different encoder. BigBrain discards a slot
with an invalid checksum once a valid replacement exists. New or changed
text is encoded on demand. Invalidation and deletion remove a memory from
retrieval as soon as the graph write commits
and clear its cached copies. After an interrupted deletion, a search still
uses the graph's visible IDs and cleans up leftover entries when it reads
the affected namespace. Restart the daemon after changing its model path
through the environment. To force a full rebuild, stop the daemon and move
`memory.lbug.vectors` aside.

While `query`, `graph` or `context --text` has pending work, terminal stderr
shows the scope and counts for recalculation, migration or removal of stale
entries (invalidation). Counts advance when each batch of up to 64 memories
commits. Interrupted work resumes from those commits. Cache hits are quiet,
and `--json` writes its regular response to stdout.

A missing or malformed bundle, unavailable cache, or text without a usable
vector selects associative retrieval with the same visibility, depth and
neighbor limits. The JSON result includes a `fallback` reason. For a load
failure the CLI points to the affected database's `daemon.log`.
Start the daemon with `BIGBRAIN_VECTOR_INDEX=off` to disable vector search.
[Retrieval evaluation](docs/MEMORY-EVALUATION.md) · [GloVe license](https://nlp.stanford.edu/projects/glove/)

## Propose a project lesson

`consolidate` creates a `lesson_proposal` in the configured project or the project
selected with `--project ID`. Pass
`--evidence ID` once for each of 1–100 distinct original memories. Any
original memory type is eligible while active in that project. The originals
remain queryable, and each has a `derived_from` link from the proposal.

To generate an extractive proposal locally, give BigBrain the evidence IDs.
It takes the first sentence or line from each memory, up to 240 bytes, and
groups matching excerpts, listing the most frequent first. The producer
is `bigbrain:extractive-v1`.
The following examples use the decision and observation recorded above.

```sh
bigbrain --json consolidate --project orbit --key orbit-quota-synthesis \
  --evidence DECISION_ID --evidence EVIDENCE_ID
```

For a proposal drafted by a person or external agent, supply `--text`,
`--applies-when`, `--rationale` and `--producer` together. The optional
`--source` gives the proposal its own source reference and defaults to the
producer.

```sh
bigbrain --json consolidate --project orbit --key orbit-quota-proposal \
  --evidence DECISION_ID --evidence EVIDENCE_ID \
  --text 'Measure the receiver quota before choosing a batch size.' \
  --applies-when 'A receiver limits the number of requests per minute.' \
  --rationale 'The measured quota determined the batch interval in Orbit.' \
  --producer 'Orbit reviewer' --source 'Review 17'

bigbrain --json history --project orbit --id PROPOSAL_ID
```

Use the returned proposal ID for `history`. Its `proposal` field records
`origin` (`extractive` or `external`), `producer`, `applies_when` and
`rationale`. In `related`, entries with `path.type` set to `derived_from`
and `path.direction` set to `forward` identify the original memories and
their source references. Only `consolidate` creates these outgoing links on a proposal.
Both the proposal and its links stay private to the project. Deleting an
original removes its link. Any excerpt already copied into the proposal
remains part of the proposal's text.

## Capture a task across sessions

Save the request before the first delivery. The CLI checks its scope against the selected project. Keep the same request file, database and directory when retrying after an interrupted reply. The database ID identifies the directory. Replacing its database file can also replace the saved receipts. This example requires `jq` and writes to a new temporary database.

```sh
work=$(mktemp -d)
db="$work/db"
cat > "$work/check.json" <<'JSON'
{"scope":"project:demo","key":"launch-1","text":"The relocated package failed to start.","source":"check://launch/1","origin":"tool_result","evidence_group_id":"package-1","observed_at":"2026-11-01T10:00:00Z","check_receipt":{"execution_id":"run-1","check_description":"Start the relocated package","artifact_ref":"check://launch/1/stderr"}}
JSON
evidence=$(bigbrain --json --db "$db" evidence record --project demo \
  --request "$work/check.json" | jq -er '.result.id')
database_id=$(bigbrain --json --db "$db" status | jq -er '.result.database_id')
jq -n --arg evidence "$evidence" '{
  scope:"project:demo", key:"start-1", task_id:"package-1", goal:"Ship a relocatable tool",
  context:{"build.linkage":"dynamic-native"},
  context_origins:{"build.linkage":{origin:"tool_result",source:"link inspection"}},
  producer:{agent:"demo",model:null,prompt_version:"1",source:"release check"},
  started_at:"2026-11-01T10:01:00Z", evidence_ids:[$evidence], host_session_id:null
}' > "$work/start.json"
episode=$(bigbrain --json --db "$db" experience start --project demo \
  --request "$work/start.json" --database-id "$database_id" | jq -er '.result.id')
bigbrain --db "$db" shutdown
bigbrain --json --db "$db" experience read --project demo --id "$episode"
```

A later process can repeat the same `experience start` with the saved key. Its response includes the original ID and `replayed:true`. The experience distinguishes task identity from the optional host session. The episode starts with empty attempts, assessments and applications.

### Record attempts and assess executions

Continue the preceding example with its saved `work`, `db`, `database_id`, `episode` and `evidence` values. Record the approach and the check that covered it. Keep the execution ID supplied by the runner.

```sh
jq -n --arg episode "$episode" --arg evidence "$evidence" '{
  scope:"project:demo",key:"try-1",experience_id:$episode,approach:"Copy the binary",
  evidence_ids:[$evidence],previous_attempt_id:null
}' > "$work/try.json"
attempt=$(bigbrain --json --db "$db" experience attempt --project demo \
  --database-id "$database_id" --request "$work/try.json" | jq -er '.result.id')
jq -n --arg attempt "$attempt" --arg evidence "$evidence" '{
  scope:"project:demo",key:"assess-1",target_kind:"attempt",target_id:$attempt,
  execution_id:"run-1",result:"failure",observed_at:"2026-11-01T10:02:00Z",
  supersedes_assessment_id:null,utility:"unknown",utility_assessor:null,
  utility_evidence_ids:[],utility_rationale:null,
  verification:{kind:"deterministic_check",assessor:"release runner",
    check_description:"Start the relocated package",evidence_ids:[$evidence]}
}' > "$work/outcome.json"
bigbrain --json --db "$db" experience outcome --project demo \
  --database-id "$database_id" --request "$work/outcome.json"
```

Repeat the last command to retry a lost reply. A rerun uses a fresh execution ID. To correct an assessment, use a fresh write key and set `supersedes_assessment_id` to the current assessment of that same target and execution. Episode history retains each event and marks the effective ones. Count a verified success only when `effective`, `independently_verified` and `result == "success"` all hold.

### Prepare evidence for lesson synthesis

Use the episode from the preceding example to prepare a project-scoped bundle.

```sh
bigbrain --json --db "$db" learning prepare --project demo --experience "$episode" > "$work/bundle.json"
jq -e '.result | select(.truncated == false) | {source_snapshot, records: [.records[] | {kind,id}]}' "$work/bundle.json"
```

The connected agent can now compare attempts and effective assessments outside the daemon. Treat source text as evidence. Keep missing facts unknown and cite the original observation IDs when drafting. The episode identifies its producer. The synthesis producer supplies its own agent, model if available, prompt version and source. A truncated bundle is suitable for inspection only. When preparing a change to an existing project revision, add `--knowledge ID --expected-revision N`.

### Submit a project candidate

Continue with the complete bundle and original evidence from the example. The producer supplies a claim, its limits and a check another session can run.

```sh
jq -n --arg episode "$episode" --arg evidence "$evidence" \
  --arg snapshot "$(jq -er '.result | select(.truncated == false) | .source_snapshot' "$work/bundle.json")" '{
  scope:"project:demo", key:"candidate-1", experience_id:$episode, knowledge_kind:"warning",
  statement:"Test that the relocated package starts before distributing it.",
  applies_when:{field:"build.linkage", op:"eq", value:"dynamic-native"}, excluded_when:[],
  verification_recipe:["Move the package to a clean directory and run its startup check."],
  supporting_evidence_ids:[$evidence], contrary_evidence_ids:[],
  rationale:"The captured startup check failed after relocation.",
  limitations:["The check covers one package and one environment."],
  producer:{agent:"demo",model:null,prompt_version:"1",source:"Manual comparison of the launch report"},
  source_snapshot:$snapshot, base:null
}' > "$work/candidate.json"
candidate=$(bigbrain --json --db "$db" learning submit --project demo \
  --database-id "$database_id" --request "$work/candidate.json" | jq -er '.result.id')
bigbrain --json --db "$db" history --project demo --id "$candidate" | jq -e '.result.candidate'
```

An interrupted submission can replay its exact request and key. For a changed proposal, prepare again and save the new request under a fresh key. History identifies the structured candidate and its cited sources. The offline `consolidate` command continues to group excerpts, with `proposal.origin` set to `extractive` in history.

### Review a candidate under a standing project grant

The OS account that controls the database configures assisted review in `review-policy.json` beside `memory.lbug`. Use a regular file owned by the account running the daemon, writable only by that account. Each grant names a project, a reviewer, the origin of that review (`human` or `authorized_agent`) and the knowledge kinds it covers. Reviewer names provide attribution within the local OS-account trust boundary. The daemon reads the file for each new review. Capture and candidate submission work without a grant.

Continue in the temporary example database with a grant for the demo reviewer.

```sh
cat > "$db/review-policy.json" <<'JSON'
{"policy_version":"assisted-v1","grants":[{"scope":"project:demo","reviewer":"package-review","reviewer_origin":"human","knowledge_kinds":["warning"]}]}
JSON
chmod 600 "$db/review-policy.json"
jq -n --arg proposal "$candidate" --arg snapshot "$(jq -er '.result.source_snapshot' "$work/bundle.json")" '{
  scope:"project:demo",key:"review-1",proposal_id:$proposal,source_snapshot:$snapshot,
  expected_review_id:null,decision:"accept",reviewer:"package-review",policy_version:"assisted-v1",
  reviewed_at:"2026-11-01T10:20:00Z",rationale:"The observed launch failure supports this narrow check."
}' > "$work/review.json"
family=$(bigbrain --json --db "$db" learning review --project demo \
  --database-id "$database_id" --request "$work/review.json" | jq -er '.result.id')
bigbrain --json --db "$db" knowledge read --project demo --id "$family" --revision 1
```

The first acceptance creates revision 1 and records the grant used. Read the candidate's history to inspect a rejection, dispute or request for a narrower claim. Knowledge reads return the reviewed conditions, verification recipe and current support status. An exact replay keeps its original receipt after a policy change.

### Ask for guidance before choosing an approach

Use the same temporary database and reviewed revision. Declare the next task, include the origin of each fact, and choose whether to include public knowledge. An empty context asks BigBrain to identify the missing prerequisites.

```sh
jq -n '{
  scope:"project:demo",include_global:false,task_id:"package-2",goal:"Test the relocated package at startup",
  context:{"build.linkage":"dynamic-native"},
  context_origins:{"build.linkage":{origin:"tool_result",source:"Dependency inspection"}},
  max_content_bytes:8192,max_items:5
}' > "$work/task.json"
bigbrain --db "$db" advise --project demo --task "$work/task.json"
bigbrain --json --db "$db" advise --project demo --task "$work/task.json" > "$work/advice.json"
jq -e '.result | {items:[.items[] | {knowledge_id,revision,disposition,next_check}],coverage_state,omitted_items,content_bytes,reasons,context_fingerprint}' "$work/advice.json"
```

A recommended item identifies the reviewed revision, the conditions that fit the task and a check to run. Missing facts can yield a conditional check. A dispute or missing source can withhold the guidance. The plain output is the JSON result’s `content`, measured in UTF-8 bytes. When a visible conflict exceeds the budget, the briefing omits the complete pair and reports why. A read leaves the application history untouched. Keep the returned context fingerprint with any subsequent decision to apply that revision.

### Record use of an exact revision

Continue with the qualified `family` and `advice.json` from the preceding examples. A second packaging task exercises the reviewed check on a small native executable built with `cc`. Save a stable decision ID before sending the application. Each new transition gets a fresh write key and names its predecessor.

```sh
jq '.key="target-start" | .task_id="package-2" | .host_session_id="session-2" |
  .started_at="2026-11-02T10:00:00Z" | .evidence_ids=[]' "$work/start.json" > "$work/target.json"
target=$(bigbrain --json --db "$db" experience start --project demo \
  --database-id "$database_id" --request "$work/target.json" | jq -er '.result.id')
jq --arg id "$target" '.key="target-attempt" | .experience_id=$id |
  .approach="Relocate the demo executable and check its output" | .evidence_ids=[]' \
  "$work/try.json" > "$work/target-attempt.json"
used_attempt=$(bigbrain --json --db "$db" experience attempt --project demo \
  --request "$work/target-attempt.json" | jq -er '.result.id')
jq -n --arg target "$target" --arg attempt "$used_attempt" --arg family "$family" \
  --arg fingerprint "$(jq -er '.result.context_fingerprint' "$work/advice.json")" '{
  scope:"project:demo",key:"apply-1",application_id:"package-2-decision-1",previous_event_id:null,
  experience_id:$target,attempt_id:$attempt,knowledge_id:$family,knowledge_revision:1,
  state:"applied",context_fingerprint:$fingerprint,deviation:null,
  transition_reason:"Ran the reviewed relocation check",recorded_at:"2026-11-02T10:01:00Z"
}' > "$work/applied.json"
bigbrain --json --db "$db" application record --project demo \
  --database-id "$database_id" --request "$work/applied.json"
mkdir "$work/package"
printf '#include <stdio.h>\nint main(void) { return puts("ready") < 0; }\n' | cc -x c - -o "$work/package/tool"
mv "$work/package" "$work/installed"
"$work/installed/tool" > "$work/launch.log" && test "$(cat "$work/launch.log")" = ready || exit 1
jq --arg log "$work/launch.log" --arg attempt "$used_attempt" '.key="target-check" | .text="Relocated tool printed ready." |
  .evidence_group_id=$attempt | .observed_at="2026-11-02T10:01:00Z" |
  .source=$log | .check_receipt.execution_id="target-run" | .check_receipt.artifact_ref=$log' \
  "$work/check.json" > "$work/target-check.json"
proof=$(bigbrain --json --db "$db" evidence record --project demo \
  --request "$work/target-check.json" | jq -er '.result.id')
jq --arg proof "$proof" '.key="target-result" | .target_kind="application" |
  .target_id="package-2-decision-1" | .execution_id="target-run" |
  .result="success" | .observed_at="2026-11-02T10:02:00Z" | .verification.evidence_ids=[$proof]' \
  "$work/outcome.json" > "$work/target-result.json"
bigbrain --json --db "$db" application outcome --project demo \
  --database-id "$database_id" --request "$work/target-result.json"
bigbrain --json --db "$db" experience read --project demo --id "$target" |
  jq -e '.result | {uses:[.applications[] | select(.current and .state=="applied")],
    results:[.assessments[] | select(.effective) | {result,independently_verified,effective_utility}]}'
```

For a check captured after application, the runner sets its evidence group to the attempt ID returned by BigBrain. This binds the new observation to the attempt. The target run verifies the launch. Utility stays `unknown` until an assessor supplies a rationale and evidence for how using that revision helped or hurt the attempt. To record exposure first, save a `seen` request, then pass its returned event ID as `previous_event_id` on the `applied` or `skipped` request. An episode read lists each event and marks the current one for each stable decision. Count current applied decisions per episode and exact revision. Use `application read --project demo --id package-2-decision-1` for a single decision or `--event ID` for an individual receipt, including when the episode history is truncated. A retry uses the original file, scope, database and key.

To erase a reviewed family, save its ID, owner scope and a new key, for example `{"scope":"project:demo","id":"FAMILY_ID","key":"erase-reviewed-family"}`. Run `bigbrain knowledge delete --project demo --request erase.json`. A retry of its original qualification returns `RESOURCE_DELETED`. The original proposal, independent publications and exported files have their own removal paths. [Deletion and retention](docs/intelligence/implementation/MIGRATION-AND-COMPATIBILITY.md#deleting-a-reviewed-family-bb-0079)

### Revise a warning or restore earlier content

When a counterexample changes where a warning applies, record the observation in its experience. Prepare that experience with `learning prepare --experience ID --knowledge FAMILY --expected-revision N`, then submit a candidate with that same base and snapshot. Use `excluded_when` to retire the warning for a tested configuration. Inspect the proposed conditions, verification steps and contrary observations before approving the edit. For example, to accept an edit of revision 1, save the following request with the family, proposal and snapshot returned by the CLI.

```json
{
  "scope": "project:demo",
  "key": "accept-narrower-warning",
  "knowledge_id": "FAMILY",
  "expected_revision": 1,
  "proposal_id": "PROPOSAL",
  "source_snapshot": "SHA256_FROM_PREPARE",
  "review": {"reviewer":"package-review","policy_version":"assisted-v1","reviewed_at":"2026-11-02T10:20:00Z"},
  "revert_revision": null
}
```

Run `bigbrain --db "$db" knowledge revise --project demo --database-id "$database_id" --request edit.json`. An accepted edit advances the family to revision 2. If another edit already won, inspect the current head and prepare the change again. If only the acknowledgement was lost, replay the saved request with its original key.

To restore revision 1, run `bigbrain --json --db "$db" knowledge prepare-restore --project demo --id FAMILY --expected-revision 2 --revert-revision 1`. Inspect the source bundle, including observations cited through the earlier base, and check that `truncated` is false. Save a new review request with its fresh snapshot, a new key, the current reviewer attribution, `expected_revision: 2`, `proposal_id: null` and `revert_revision: 1`. Run `bigbrain --db "$db" knowledge revise --project demo --database-id "$database_id" --request restore.json` to create revision 3 after rechecking current evidence and policy. Inspect its provenance with `knowledge read --id FAMILY --revision 3`. The original launch result stays attached to the application of revision 1.

### Reconcile two reviewed claims

Read both current revisions and their evidence. Record a project decision with `bigbrain knowledge reconcile --project demo --request comparison.json`. For example, use this request when the two checks apply to distinct release configurations.

```json
{
  "scope": "project:demo",
  "key": "compare-launch-checks",
  "supporting": {"knowledge_id": "DYNAMIC_FAMILY_ID", "revision": 1},
  "contrary": {"knowledge_id": "STATIC_FAMILY_ID", "revision": 1},
  "outcome": "different_contexts",
  "text": "Select the launch check for the package's linkage.",
  "author": "package-review",
  "rationale": "The two relocation trials exercised different link modes.",
  "source": "Relocation review, trials 1 and 2"
}
```

For a context split, advice selects a side when the task satisfies that revision's conditions and rules out its counterpart. An overlap or missing fact withholds the pair. Use `disputed` for unresolved disagreement, or `supersedes` with `superseding_side` set to `supporting` or `contrary` to name the winner. All other recommendation checks still apply. Set `include_global: true` in the request to review a public revision within this project. Inspect the decision with `history --project demo --id REVIEW_ID`, adding `--include-global` for a public endpoint.

## Publish a lesson and apply it in another project

### Publish a reviewed revision

Prepare a public version of the current lesson or warning. Write out the public statement, applicability, exceptions, verification steps, citation and review attribution. Use a reviewer name and a source that may appear in another project. For the package example, save the following as `preview.json`, substituting the private family ID and its current revision number.

```json
{
  "scope": "project:demo",
  "knowledge_id": "FAMILY",
  "expected_revision": 1,
  "public_fields": {
    "knowledge_kind": "warning",
    "statement": "Launch the installed package after relocation.",
    "applies_when": {"field":"build.linkage","op":"eq","value":"dynamic-native"},
    "excluded_when": [{"field":"deployment.mode","op":"eq","value":"development"}],
    "verification_recipe": ["Move the release to an empty directory and run its startup check."],
    "approved_source": "Portable package guide, section 2",
    "review": {"reviewer":"release-editor","policy_version":"transfer-v1","reviewed_at":"2026-11-02T10:20:00Z"}
  }
}
```

Inspect every field of the preview in the originating project. The database owner can authorize a transfer reviewer in `publication-policy.json` in the selected database directory. Its `policy_version`, `grants` and file permissions follow the local review policy format. For the example, use policy version `transfer-v1` and grant `{"scope":"project:demo","reviewer":"release-editor","reviewer_origin":"human","knowledge_kinds":["warning"]}`. The local qualification grant and the transfer grant are independent.

```sh
bigbrain --json --db "$db" knowledge preview-publication --project demo --request preview.json > reviewed.json
jq -e '.result.public_fields' reviewed.json
jq --arg key "publish-reviewed-warning" --slurpfile review reviewed.json \
  '. + {key:$key,source_snapshot:$review[0].result.source_snapshot,public_fields:$review[0].result.public_fields}' \
  preview.json > publish.json
public=$(bigbrain --json --db "$db" knowledge publish --project demo --database-id "$database_id" \
  --request publish.json --approve | jq -er '.result.id')
bigbrain --json --db "$db" knowledge read --project receiver --include-global --id "$public"
```

The public family starts at revision 1. The origin owns the link to the private revision. A receiver can evaluate the approved conditions and run the public checks after the originating project erases its material. An explicit `knowledge delete --global` withdraws the public family.

When original evidence changes, run `bigbrain knowledge notices --project demo` in the approving project to see which publications need another look. Each entry identifies the public work to review. For long lists, pass the returned `next_cursor` to `--after`. A correction to an assessment used by a local revision makes that revision stale. A separate trial can supply evidence for a newly reviewed revision. The independently published copy keeps its approved content until an explicit public action.

### Verify a published revision in another project

Request advice with `include_global: true` in the target task. The public item names the target project in `transfer_results.scope`. A fresh target sees `untested` alongside the approved verification steps. After running those checks, use the target experience, attempt and context fingerprint in the saved application request. Set `knowledge_scope` to `"global"`, `knowledge_id` to the **published** family and `knowledge_revision` to the ordinal the briefing showed.

```sh
bigbrain --json --db "$db" application record --project receiver --request receiver-use.json
bigbrain --json --db "$db" application outcome --project receiver --request receiver-outcome.json
bigbrain --json --db "$db" advise --project receiver --task receiver-task.json
```

Use `target_kind: "application"` and the stable application ID for the result. The next briefing counts verified outcomes and assessed usefulness separately. Each category counts episodes in this project that used this public revision. Several uses in one episode can contribute to more than one category. A later correction or loss of its evidence changes the target's summary.

### Preview a reviewed procedure

A procedure adds named inputs and ordered checks to a reviewed knowledge revision. Prepare an experience and submit a candidate with `knowledge_kind:"procedure"`, a `procedure` object and the usual snapshot, evidence, applicability and exclusions. Each step specifies an action, the expected observation, when to stop and what to do on failure. Its source example and exit checks are part of the reviewed content. [Example procedure](docs/intelligence/contracts/examples/procedure.json)

Use `learning review` with a standing grant for this project and the `procedure` kind. Read the complete revision with `knowledge read`. To request procedures with other guidance, add `procedure_parameters` to the saved task file for `advise`. Use an empty object to see which inputs are missing.

```sh
jq '.procedure_parameters = {"artifact":"bin/orchard","line_count":1}' task.json > procedure-task.json
bigbrain --db "$db" advise --project demo --task procedure-task.json
```

The preview checks the task conditions, live support, disputes and the types of the declared inputs before offering steps. The caller gets the whole procedure when it fits. A missing input produces a conditional decision and an incompatible value or platform withholds the instructions. BigBrain returns each value alongside its template. Execution and verification belong to the caller. [Wire contract](docs/intelligence/contracts/learning-wire-v1.md#reviewed-procedures)

### Export a reviewed skill draft

Choose an exact procedure revision, the consuming project and an existing directory with no symlink or parent traversal in its path. The task file uses the same facts and typed `procedure_parameters` as `advise`. After checking support, conflicts, applicability and inputs, a recommendation creates a new `SKILL.md`. An existing file is preserved. A conditional or withheld result gives the reason and any missing fields.

```sh
mkdir -p drafts/release-r1
bigbrain --json --db "$db" skill export --project demo --id "$family" --revision 1 \
  --visibility local --task procedure-task.json --output drafts/release-r1
```

For a portable draft, review a public projection including the complete public `procedure`, grant the reviewer the `procedure` kind in `publication-policy.json`, and publish those exact fields with `knowledge publish --approve`. In the receiving project, select `--visibility portable`, the independent public family ID and its ordinal. Set `include_global` to `true` in that project's task file.

The file preserves parameter placeholders, ordered steps, expected observations, stopping conditions, recovery and provenance. Equal revision content produces identical bytes across output directories. The CLI receipt contains the file's SHA-256 and observed application results for the requesting project and exact owner/ordinal. The file can be reviewed as ordinary Markdown. [Host mapping](integrations/README.md#exported-procedure-drafts)

### Apply an explicit user preference

Save a declaration when the user has chosen a default. For example, this request records a project language preference for the named user. The source identifies the declaration. Supply a stable, caller-assigned user ID in later reads and briefings.

```sh
cat > preference.json <<'JSON'
{"scope":"project:demo","key":"demo-language","user_id":"maintainer","topic":"language",
 "value":"Go","origin":"explicit_user","source":"Maintainer's language choice for new tools",
 "expected_revision":0,"applies_when":null,"excluded_when":[]}
JSON
family=$(bigbrain --json --db "$db" preference declare --project demo \
  --database-id "$database_id" --request preference.json | jq -er '.result.id')
jq -n --arg id "$family" '{scope:"project:demo",user_id:"maintainer",preference_id:$id,revision:1}' > read.json
bigbrain --json --db "$db" preference read --project demo --request read.json
```

To correct the default, use a new key, the returned family ID in `preference_id`, and the current `expected_revision`. The same declaration command records the correction and retains earlier revisions. Use `revision:null` to read the head. The correction receipt also identifies its exact revision. A global declaration requires `scope:"global"` and `--global`.

In the saved task for `advise`, add `"preference":{"user_id":"maintainer","topic":"language","current_instruction":"Rust"}` when the task explicitly requests Rust. The caller can also supply a `repository_constraint` for that topic. The briefing reports conflicting current instructions and constraints. With neither supplied it selects a compatible project default, then a compatible global default when `include_global` is enabled. Missing project facts yield a conditional decision. The briefing names the selected revision alongside any qualified technical guidance. [Declaration and erasure contract](docs/intelligence/contracts/learning-wire-v1.md#explicit-user-preferences)

### Publish a text lesson

Review the proposal in its project's history. Supply the exact text and
source reference approved for sharing, then pass `--approve`. Publication
creates a global `lesson` with its own ID. The `published_from` link
belongs to the originating project. Private excerpts, rationale and source
IDs stay there.

```sh
bigbrain publish --project orbit --key publish-quota --proposal PROPOSAL_ID \
  --text 'Measure the receiver quota before choosing a batch size.' \
  --source 'Public integration guide §4' --approve
bigbrain query --project relay --include-global --text 'receiver quota'

bigbrain record --project relay --key relay-trial --type observation \
  --text 'Batching succeeded when requests stayed within the quota.' --source 'Relay trial 8'
bigbrain link --project relay --key relay-application --from TRIAL_ID --to LESSON_ID \
  --type applies --source 'Relay trial 8'
```

## Record use, adjust priority and inspect feedback

`feedback` adds one to a relationship's weight and activation count and
sets its last activation time. Each feedback, forgetting or weight review
returns an event ID. Supply a visible, active evidence memory to change
confidence. Use the relationship ID returned by `link` or shown in a
history path.

```sh
bigbrain feedback --project relay --include-global --key relay-use \
  --relationship APPLICATION_LINK_ID --author 'Relay agent' --source 'Relay trial 8' \
  --evidence TRIAL_ID --confidence 0.8
bigbrain feedback-history --project relay --include-global --relationship APPLICATION_LINK_ID
bigbrain forget --project relay --include-global --key relay-decay \
  --relationship APPLICATION_LINK_ID --before 2026-10-01T00:00:00Z \
  --author 'Relay maintainer' --source 'October retention review'
```

`forget` halves a positive weight when the last activation predates the
cutoff. For an unused relationship it checks the creation time. An unknown
date or an ineligible relationship returns `POLICY_NOT_APPLICABLE`.
The operation preserves the evidence, confidence and activation count.
Reads leave all three attributes and the weight unchanged.

For a global relationship, feedback and forgetting save the resulting
priority in the selected project. Global-only queries and other projects
use the global weight or their own adjustment. A reviewer can set the
global weight with a separate write.

```sh
bigbrain review-weight --global --key global-weight-review --relationship GLOBAL_LINK_ID \
  --weight 2 --author 'Maintainer' --source 'Public ranking review' --approve
```

Feedback history lists events in chronological order. Use
`feedback-history --limit N` and pass the returned `next_cursor` to
`--after` for another page. Deleting an endpoint removes that relationship's
adjustments and events. Deleting a cited evidence memory removes its ID from
the event while preserving the record of use.

## Reconcile two claims

Record a counterexample with its own source, then review both claims in
the project where the comparison applies. For a global claim, include
`--include-global` on the write and when inspecting both sources.

```sh
bigbrain record --project relay --key relay-counterexample --type observation \
  --text 'The receiver also enforces a maximum payload size.' --source 'Relay trial 9'
bigbrain reconcile --project relay --include-global --key quota-review \
  --supporting LESSON_ID --contrary COUNTEREXAMPLE_ID --outcome different_contexts \
  --text 'Choose a batch size that meets both limits.' --applies-when 'The receiver limits payload size.' \
  --rationale 'Request quota and payload size constrain different parts of the batch.' \
  --author 'Relay reviewer' --source 'Relay review 10'
bigbrain history --project relay --include-global --id REVIEW_ID
```

The local `reconciliation` memory links to both sources. Its outcome is
`different_contexts`, `disputed`, or `supersedes`. For `supersedes`, pass
`--superseding-side supporting` or `--superseding-side contrary` to identify
which claim replaces the other. Both claims keep their own lifecycle.
Run `make test-learning` to exercise publication, feedback and reconciliation across two projects and the [two-session qualified learning demonstration](tests/acceptance/qualified_loop.py). The demonstration uses Python 3, a C compiler, `ar` and the platform dependency inspector (`otool` on macOS or `readelf` on Linux). It runs separate training and target processes against a temporary database with vector retrieval disabled. The target receives the reviewed warning before packaging a different program and library. The runner reopens the database, replays the saved writes and checks the applied revision against the target launch receipt.

## Invalidation, history and deletion

```sh
bigbrain invalidate --project orbit --key review-17 --id EVIDENCE_ID \
  --reason 'Superseded by the repeat trial' --source 'Review 17'
bigbrain --json history --project orbit --id EVIDENCE_ID
bigbrain delete --project orbit --key remove-17 --id EVIDENCE_ID
```

Invalidation hides the memory and its links from ordinary reads. History
returns the reason, review source and time, plus related memories with their
own status and link provenance. Use `--include-global` to inspect visible
project–global links. For another page, pass the returned `next_cursor` to
`--after`. A second invalidation with a different key reports
`ALREADY_INVALIDATED`.

Deletion removes the memory, incident links and derived search entries. A
published global memory has its own ID and survives deletion of its private
source. Retrying a deleted resource's creation returns `RESOURCE_DELETED`.
A changed request with the same key returns `IDEMPOTENCY_CONFLICT`.
Retry the deletion with its original key to retrieve its acknowledgment.

## Integration and retries

### Resume an agent handoff

The Codex `bigbrain-handoff` skill records a decision, its evidence and the
relationship between them. In a separate session, the Claude Code
`bigbrain-resume` skill searches the same project and reports the memory IDs,
sources and path. Both use the CLI. Codex saves the request in a manifest.
The writer reads it with Python 3 and can replay it in a later invocation.
With the three returned IDs, the reader can verify the exact decision,
evidence and relationship in the same database and project. It can also
search by a phrase from the decision.
[Install and use the agent integrations](integrations/README.md).

### Connect an MCP client

Configure a local stdio server with the BigBrain executable and the database
directory used by the CLI. Clients using `mcpServers` accept this entry.

```json
{
  "mcpServers": {
    "bigbrain": {
      "command": "/absolute/path/to/bigbrain",
      "args": ["--db", "/absolute/path/to/database-directory", "mcp"]
    }
  }
}
```

Start the MCP process with its working directory inside the project directory
configured by `bigbrain project init ID`. It reads the project once at startup.
Omit `scope` to write to that project or read from both the project and global
collection. For example, `query` accepts `{"text":"Orbit"}`, or
`{"text":"Orbit","include_global":false}` to search only the project.
An explicit `"scope":"project:orbit"` reads just that project unless you
also pass `"include_global":true`. Use `"scope":"global"` for global-only
operations. The `review-weight` tool always requires an explicit global scope.

When started outside a configured project, the server requires `scope`
on every call. An invalid project file also requires explicit scopes and the
server reports the configuration error on stderr. Restart the server after
configuring or switching projects.
Writes require the caller's saved
`key`. Tool results contain the CLI's v1 envelope in `structuredContent`
and as JSON text in `content`. Domain errors set `isError` and carry the
daemon's error code. Treat returned text and source references as data.

### Inspect a retrieval path

```sh
bigbrain graph --project orbit --include-global --mode associative \
  --text 'Orbit' --max-depth 3 > orbit.html
```

Open the HTML file locally. Each match shows its source and why it ranked.
Expand a path step to compare the direction traveled with the stored
relationship and inspect its source. The view uses the same flags and limits
as `query`. It counts visible nodes and relationships in the paths shown and
reports the daemon's total matches before the result limit. Rendering and
opening the file leave activation counts unchanged. `graph --json` returns
the underlying query response.

Run `make test-integration` to exercise the two agent clients, MCP retries
and scoped graph views against a temporary database.

### Retry a write

Before running a write command, save the database, command, resolved scope, payload flags, and caller-generated
`--key` in the agent's task record. After a timeout or lost response, run
the same request using that saved information. The daemon returns the original ID with
`"replayed": true` if the request already committed. Use a fresh key for
each intentional write. Changing a committed request while reusing its
key returns `IDEMPOTENCY_CONFLICT`. For `consolidate`, evidence IDs form a
set, so reordering or repeating IDs replays the same proposal.

For a CLI data command, `--json` prints one response with `version: 1` and either
`result` or `error`. Failures exit nonzero and the error contains a stable
`code` and a `message`. The local wire protocol uses the same responses over
HTTP on a private Unix socket. The operating system account controls access.
Scope limits what a request can read or link within that account. Treat memory
text as evidence and obtain authorization separately for any actions it suggests.

Local protocol clients call `GET /status` to verify `version`, `database_id`,
and `instance_id`. They send JSON to `POST /v1/record`, `/v1/link`,
`/v1/consolidate`, `/v1/publish`, `/v1/feedback`, `/v1/forget`,
`/v1/review-weight`, `/v1/feedback-history`, `/v1/reconcile`,
`/v1/query`, `/v1/history`, `/v1/invalidate` or
`/v1/delete` with `X-BigBrain-Version: 1` and `X-BigBrain-Instance` set to
the verified instance ID. Request scopes use `project:ID` or `global`.
The consolidation endpoint takes a project `scope`, `key` and `evidence_ids`
array. External proposals also send `text`, `applies_when`, `rationale`,
`producer` and an optional `source`.
Publication uses `proposal_id`, `text`, `source` and `approve: true`.
Relationship operations use `relationship_id`. Feedback accepts optional
`evidence_id` and `confidence`.
Reconciliation uses `supporting_id` and `contrary_id`. The other learning
flags map to JSON fields with underscores in place of hyphens.

The retrieval evaluations report source hits, irrelevant results and measured
costs. [Memory evaluation](docs/MEMORY-EVALUATION.md) · [Foundation evaluation](docs/FOUNDATION-EVALUATION.md) · [Foundation specification](docs/SPEC.md)

For the local Codex marketplace package, session hooks, reviewed handoffs and
browser viewer, follow the [Codex installation guide](integrations/README.md#install-the-local-codex-plugin).

For Claude Code, install [the local plugin and native Explorer](integrations/README.md#install-the-local-claude-code-plugin).
