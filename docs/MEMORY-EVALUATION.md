# Memory retrieval evaluation

The fixed questions and relevance judgments come from the LadybugDB spike,
Foundation acceptance and CLI development sessions. The fixture records the
search phrase used for each resumption question and the source of each memory.
Three phrases have no word in common with their target text. Score each query
at three results. A hit requires both the expected ID and its original source.
Count each returned ID outside the question's relevance set as irrelevant.
[Evaluation fixture](../tests/memory/fixture.json)

## Original GloVe results on Linux amd64

On the seven fixed questions, hybrid retrieval found two paraphrased sources
and retained all three direct hits. Both Foundation modes missed all three
paraphrases. Associative retrieval found the source for the graph question.
Hybrid ranked two other memories ahead of that source. It also returned
more irrelevant results over the seven queries.

| Mode | Direct hits | Graph hits | Paraphrase hits | Irrelevant / returned | Median | P95 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Text | 3/3 | 0/1 | 0/3 | 1/5 | 6.27 ms | 12.71 ms |
| Associative | 3/3 | 1/1 | 0/3 | 2/11 | 10.57 ms | 12.83 ms |
| Hybrid | 3/3 | 0/1 | 2/3 | 10/21 | 29.43 ms | 33.79 ms |

The query `concurrent updates` returned the single-writer decision and its
BB-0008 transaction source at rank one. The query `shipping binaries`
retrieved the BB-0011 distribution source at rank two. The third paraphrase,
`database location`, missed the `db-path` source. The associative result for
`distribution bundles` included the original runtime verification. Hybrid
returned the distribution memory but missed that verification in its top three.

The fixture contains 15 memories, eight links, two projects and the global
collection. Scoring used the BigBrain project with global included on one
database. Each mode ran 35 warm CLI queries, including process startup, IPC,
retrieval and JSON decoding. The first hybrid query on the running daemon
took 2.91 s including the model load and index construction. Timing and
quality figures describe this fixture and host.

Adding 14 exact-text and vector distractors to the other project preserved
IDs, order, scores, counts and explanations in all 84 warm and reopened
comparisons. A separate restart with a missing model passed all 42 fallback
comparisons. Explicit text and associative queries reproduced their
baselines, and hybrid returned the associative response with
`fallback: "model_unavailable"`.

The seven questions, search phrases and judgments were committed before the
ranker. They are resumption prompts based on the recorded work, including
the original distribution and migration questions in the Foundation spec.
[Spike report](../spikes/ladybug/REPORT.md) · [Foundation questions](SPEC.md#initial-validation) · [CLI session](../tasks/01-foundation/03-cli.md)

## Index selection and cost

The stock Linux amd64 LadybugDB 0.17.0 archive reported no loaded extensions.
Loading FTS and VECTOR separately reported that each required installation.
Memory keeps LadybugDB as the source of truth and builds an inverted index
and an exact cosine index per requested scope in daemon memory. Text postings
include term frequencies and document lengths. BM25 uses the summed document
counts, document frequencies and lengths of the selected scopes. Vector search
examines those same scopes before taking the nearest candidates. This avoids
a shared approximate index and keeps the offline build independent of extension
downloads.

The exact-search check used vectors with independently calculated cosines of
1, 0.6 and −1. Twelve closer private records left the ordered results and
BM25 scores unchanged in both the second project and its union with global.
A memory write evicts its scope's derived index after commit. The next
search reloads active memories from LadybugDB and reuses their persisted
vectors. The daemon keeps global and one project in memory at a time.
Vector search scans every visible embedding and keeps only the top candidates.

On Linux amd64 with the 50-dimensional GloVe Wiki/Gigaword model, building
text postings for the 14 visible fixture memories took 31.6 µs. Generating
their normalized embeddings took 16.1 µs. Building both together took
47.6 µs and allocated 52,208 bytes per iteration. These in-process Go
benchmarks exclude loading the vocabulary, reading LadybugDB and CLI startup.

## Reproducing the original baseline

Configure the pinned GloVe model as described in the README, then run the
native evaluation from the repository root. It creates a disposable database,
prints per-question results and timing as JSON, and runs the index benchmarks.
[Model setup](../README.md#offline-hybrid-search)

```sh
export BIGBRAIN_EMBEDDINGS="$PWD/build/models/glove-50.gz"
make evaluate-memory
```

The ranker uses BM25 with k1 of 1.2 and b of 0.75. A direct match contributes
`BM25 / (1 + BM25)`. GloVe cosines of at least 0.45 contribute `0.65 × cosine`.
Each of the top `max(limit, 5)` seeds can contribute up to five visible
neighbors. A target receives its strongest graph contribution,
`0.8 × seed score × weight / (1 + weight)`, once. The experiment used
the default unit link weight and the original GloVe vocabulary throughout.

## Blink and the persistent index

The original seven questions are the calibration set. The sweep tests
thresholds from 0.025 through 1 in increments of 0.025 and runs the
store's production hybrid ranker on the original scopes, links, limit and
relevance judgments. Choose the cutoff with the most expected sources in
the top three, then the fewest irrelevant results among those cutoffs.
The eight held-out questions cover Portuguese queries over English memories,
literal identifiers and decisions with a closely related, contradictory
answer. Only the historical or current decision requested by the question
counts as relevant. Held-out judgments are fixed before the sweep.
[Calibration fixture](../tests/memory/fixture.json) · [Held-out fixture](../tests/memory/held-out.json)

The verified Blink release produced one winning cutoff, **0.15**. The
production Go ranker over a disposable LadybugDB found the expected source
in the top three on 6/7 original questions, with 3 irrelevant results out of 15 returned.
Holding that cutoff fixed, it found 8/8 expected sources on the held-out
fixture, with 9 irrelevant results out of 17 returned. The GloVe CLI
baseline found 4/8 held-out sources, with 6 irrelevant results out of 10.
Blink retrieved four additional expected sources and three additional
irrelevant results on that fixture.

| Fixture | Blink hits at 3 | Blink irrelevant / returned | GloVe hits at 3 | GloVe irrelevant / returned |
| --- | ---: | ---: | ---: | ---: |
| Original | 6/7 | 3/15 | 5/7 | 10/21 |
| Held-out | 8/8 | 9/17 | 4/8 | 6/10 |

The Go encoder matched token IDs and all 256 coordinates across 15 cases
on the verified release against the pinned Model2Vec reference, with an
absolute coordinate tolerance of `1e-6`.

### Native CLI measurement

The evaluation starts each model with a new temporary database and records
the fixture through the binary. The first fresh-cache query starts a stopped
daemon. The restart query starts it again with populated vectors on disk.
The single-write query runs on a warm daemon immediately after recording one
project memory. Latency is client wall time including process startup, Unix
IPC, search and JSON decoding. Each warm p95 uses five repetitions of every
query with global included. RSS is the whole daemon's resident set sampled
just after the first query in each state. The observer uses `ps -o rss=` on Linux
and the native `proc_pidinfo(PROC_PIDTASKINFO)` interface on macOS.
These numbers depend on host and dataset size.

On Linux amd64 (AMD EPYC 9V74, Go 1.27.4, LadybugDB 0.17.0), the GloVe
baseline returned 5/7 expected sources and 10 irrelevant results out of 21
on the calibration fixture. On the held-out fixture it returned 4/8 expected
sources and 6 irrelevant results out of 10. It found both identifiers and two
of the three conflict queries. It missed the three Portuguese-only prompts
and the Portuguese conflict query.

| GloVe data | Cache state | First query (ms) | Warm p95 (ms) | Daemon RSS (MiB) |
| --- | --- | ---: | ---: | ---: |
| Original | Fresh | 3,082.1 | 44.1 | 272.4 |
| Original | Restart | 2,597.9 | 43.8 | 279.7 |
| Original | One write | 37.5 | 43.6 | 323.8 |
| Held-out | Fresh | 2,632.4 | 40.4 | 277.5 |
| Held-out | Restart | 2,529.5 | 37.8 | 270.5 |
| Held-out | One write | 42.7 | 37.9 | 293.8 |

The following Blink measurements used Go 1.26.11 and the verified public
bundle on GitHub-hosted Ubuntu 24.04 amd64 and macOS 15 ARM64 runners.
Linux used a network namespace with no external routes. The macOS CLI and
daemon ran under a per-process sandbox that denied IPv4 and IPv6, and the
relocated package loaded its own LadybugDB dylib. Both runners verified named
Unix IPC, reproduced the reported quality for both fixtures and matched the
fresh missing-model control to associative retrieval. The GloVe timings above
were collected on a separate host.
[Linux job](https://github.com/ewertonls/bigbrain/actions/runs/46124550232/job/140916145941) · [macOS job](https://github.com/ewertonls/bigbrain/actions/runs/46124550232/job/140916145615)

| Fixture | Cache state | Linux first (ms) | Linux p95 (ms) | Linux RSS (MiB) | macOS first (ms) | macOS p95 (ms) | macOS RSS (MiB) |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Original | Fresh | 372.2 | 34.0 | 177.2 | 388.0 | 47.6 | 157.3 |
| Original | Restart | 368.6 | 32.1 | 178.3 | 380.9 | 48.0 | 157.5 |
| Original | One write | 25.0 | 31.8 | 197.2 | 43.8 | 48.8 | 171.1 |
| Held-out | Fresh | 378.5 | 48.7 | 177.8 | 275.9 | 61.2 | 154.4 |
| Held-out | Restart | 376.6 | 47.1 | 178.1 | 362.8 | 60.7 | 156.6 |
| Held-out | One write | 17.7 | 47.5 | 205.1 | 23.9 | 41.8 | 176.6 |

### Reproduction

Run from the checkout root. `make evaluate-memory` exercises both fixtures
and reports per-question source hits, returned keys, irrelevant counts,
timings and process RSS. The store tests count actual document encodes on
restart, scope changes and interrupted rebuilds. The CLI check uses a real
terminal for stderr and parses stdout independently.

Use the manual validation commands below. The completed release validation
fetched and verified the pinned bundle during setup. The Linux amd64 job
ran inference in an empty network namespace and checked that IPv4 and IPv6
had no external route while Unix IPC worked. The macOS ARM64 job ran the
relocated package outside the checkout and verified the loaded LadybugDB
dylib, IPv4/IPv6 denial and named Unix IPC.
Both jobs exercised the configured Codex plugin launcher, generated official
reference vectors and saved per-query results, timings and RSS as JSON artifacts.
The offline checks and release test harness remain available for manual runs.
[Offline checks](../tests/memory/check-offline.py) · [Release test harness](../tests/memory/validate-release.sh)

```sh
./scripts/download-blink.sh build/models/blink
export BIGBRAIN_BLINK_BUNDLE="$PWD/build/models/blink"
export BIGBRAIN_EMBEDDINGS="$BIGBRAIN_BLINK_BUNDLE"
```

### Blink encoder oracle

The golden generator compares all 256 coordinates with absolute tolerance `1e-6`. It records the ordered IDs consumed by the reference int8 pooling loop after the character cap, token limit and unknown-token filter. For a finite token limit, the character cap counts Unicode scalars in the input and uses the median UTF-8 byte length of the WordPiece vocabulary. The generator independently sums the selected rows from the bundle, normalizes the result and checks vector availability and coordinates against the published Python wheel's Rust-backed `encode()`. The standalone Python `tokenize()` uses a different tokenizer build.

The reference uses model2vec 0.11.0 at `439527a6dfdb33b618cff6e45f23adde485874bd` and model2vec-rs 0.5.1 at `a024c4e055a98255f4201e41332a78204d332a30`. The wheel's Linux x86-64 Rust extension was built by rustc 1.100.0 (`0ef1bc386059596dada8fb65b50425aab2ea637a`), with SHA-256 `00f6ac9cd69855290d8ffe3c2edb3f48e3fae880d8c3c3ec5fd260d8ba911629`. Each generated fixture records the hashes of the Python model module, Rust encoder extension and Python tokenizer extension used. The observer uses the Rust checkout's Cargo.lock (SHA-256 `e49da5b13282f0459e4545be264f918e0f9735ac398401833614a122ac44a371`), including tokenizers 0.21.4, unicode_categories 0.1.1 and unicode-normalization-alignments 0.1.12. [Python encoder](https://github.com/MinishLab/model2vec/blob/439527a6dfdb33b618cff6e45f23adde485874bd/model2vec/model.py) · [Rust pooling](https://github.com/MinishLab/model2vec-rs/blob/a024c4e055a98255f4201e41332a78204d332a30/src/model.rs)

To build the development observer, use a disposable local checkout of model2vec-rs at the specified commit and run the following from the BigBrain root with Rust 1.100.0 installed.

```sh
set -e
ref=/path/to/disposable/model2vec-rs
test "$(git -C "$ref" rev-parse HEAD)" = a024c4e055a98255f4201e41332a78204d332a30
git -C "$ref" apply "$PWD/tests/memory/blink_trace.patch"
mkdir -p "$ref/examples"
cp tests/memory/blink_trace.rs tests/memory/blink_unicode.rs "$ref/examples/"
cargo +1.100.0 build --manifest-path "$ref/Cargo.toml" --locked \
  --no-default-features --features local-only,onig --example blink_trace --example blink_unicode
export BIGBRAIN_BLINK_TRACE="$ref/target/debug/examples/blink_trace"
```

The checked-in Go tables pin Rust's Unicode 18 scalar lowercase mappings and whitespace, plus the reference crate's control, punctuation and nonspacing-mark predicates. To reproduce the tables, run `"$ref/target/debug/examples/blink_unicode" | gofmt > internal/blink/unicode_tables.go`. The accent path restricts decomposition and combining classes to characters assigned in Unicode 9. The standard Go suite checks the digest from `blink_unicode --scalar-records | sha256sum` for all Unicode scalars, including accent removal and combining classes. Encoder v4 rebuilds v2 and v3 cache entries on first use.

```sh
python3 -m venv /tmp/bigbrain-reference
/tmp/bigbrain-reference/bin/pip install model2vec==0.11.0 model2vec-rs==0.5.1 tokenizers==0.23.3 numpy==2.4.4
export HF_HUB_OFFLINE=1
/tmp/bigbrain-reference/bin/python tests/memory/blink_reference.py "$BIGBRAIN_BLINK_BUNDLE"
# Omit the bundle argument to regenerate the deterministic test fixture.
```

To exercise an upgrade, set `BIGBRAIN_BLINK_LEGACY_CLI` to an absolute path to the v2 binary, `BIGBRAIN_BLINK_CLI` to the current binary and `BIGBRAIN_EMBEDDINGS` to the same local bundle for both. Run `make test`. To also check migration with the same encoder, set `BIGBRAIN_BLINK_SINGLE_CACHE_CLI` to a v4 binary with the previous single-slot cache. Both cases compare the upgraded entries with a cold index and check that a restarted daemon leaves the populated cache untouched.

Run the cutoff sweep from the checkout root with the same native
library flags as the Makefile.

```sh
make build
CGO_CFLAGS="-I$PWD/lib-ladybug" CGO_LDFLAGS="-L$PWD/lib-ladybug" \
  go test -tags system_ladybug -ldflags "-r '$PWD/lib-ladybug'" \
  -run '^TestBlinkCutoffCalibration$' -v ./internal/store
```

Use the selected cutoff for both fixtures. Run the CLI check with
network access disabled after downloading the bundles.

```sh
make test
make evaluate-memory
python3 tests/memory/cli_blink.py ./build/bigbrain "$BIGBRAIN_BLINK_BUNDLE"
BIGBRAIN_EMBEDDINGS="$PWD/build/models/glove-50.gz" make evaluate-memory
```

## Cutoff study with no-answer controls

The historical answerable-only sweep selected **0.15** for multilingual Blink.
The new study kept the seven original and eight held-out questions and their
source judgments intact. Each split gained four fixed prompts with no answer
in its corpus, including unrelated topics and plausible questions about facts
the memories omit. Any displayed item on these prompts is a false positive.
[No-answer controls](../tests/memory/no-answer.json)

The production CLI ran 40 cutoffs from 0.025 through 1 in steps of 0.025
on the original split. The rule first maximizes correct ID **and source** in
the top three. Among ties it minimizes the sum of irrelevant answerable results
and all no-answer returns, then prefers the cutoff closest to the existing
catalog default. **0.15 was the unique winner** with 6/7 sources and 11
irrelevant returns (3 answerable and 8 no-answer). Both 0.125 and 0.175
found six sources with 12 irrelevant returns. At 0.20 the no-answer count
fell to five and one expected source was lost. The study froze 0.15 before
evaluating held-out. The catalog default stays at its historical value.

| Split | Retrieval | Correct source @3 | Answerable irrelevant / returned | No-answer prompts with returns | No-answer returns | Warm p95 (ms) | Daemon RSS (MiB) |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Original | Associative | 4/7 | 2/11 | 2/4 | 5 | 44.12 | 128.53 |
| Original | Blink 0.15 | 6/7 | 3/15 | 3/4 | 8 | 43.09 | 223.99 |
| Original | GloVe 0.45 | 5/7 | 10/21 | 2/4 | 6 | 45.67 | 367.87 |
| Held-out | Associative | 4/8 | 4/8 | 3/4 | 6 | 61.91 | 147.55 |
| Held-out | Blink 0.15 | 8/8 | 9/17 | 3/4 | 7 | 42.81 | 240.48 |
| Held-out | GloVe 0.45 | 4/8 | 6/10 | 3/4 | 7 | 41.92 | 332.45 |

For each no-answer prompt the harness also obtains the full associative
candidate set. It classifies each displayed result as an existing lexical
match or graph neighbor, a newly introduced vector match, or a new neighbor
of a vector seed. This credits an existing lexical candidate to lexical
retrieval even if a vector score promotes it into the top three.
Blink's eight original false positives comprised four lexical matches,
one existing graph neighbor, two vector matches and one new neighbor of a
vector seed. Its seven held-out false positives comprised six lexical matches
and one vector match. For GloVe the original split had three lexical and three
vector matches. Held-out had six lexical and one vector match.

All rows used one Linux amd64 host (AMD EPYC 9V74, four CPUs of quota),
Go 1.27.4, LadybugDB 0.17.0 and the configured plugin launcher. Blink used
revision `de97a396996d93b039aa48463ab34f5459657529`. GloVe used the
documented 50-dimensional Wiki/Gigaword archive. Each row started a fresh
daemon and database, seeded the same split and warmed every query. Timings
cover the launcher, CLI, IPC, ranking and JSON decoding for five repetitions
per query (55 original and 60 held-out). RSS is the resident size after those
queries. These small fixtures measure retrieval trade-offs on this host.

Run the opt-in study against an already installed catalog ID. Supply the
local GloVe archive as the final argument for the matched legacy comparison.
It emits the original sweep and frozen measurements as JSON.

```sh
make build
models="/absolute/path/to/the/shared/models"
CGO_CFLAGS="-I$PWD/lib-ladybug" CGO_LDFLAGS="-L$PWD/lib-ladybug" \
  go run -tags system_ladybug -ldflags "-r '$PWD/lib-ladybug'" ./tests/acceptance \
  --cutoff-study "$PWD/build/bigbrain" tests/memory "$models" blink-multilingual \
  "$PWD/build/models/glove-50.gz"
```

## English Blink admission

The English release `77b76fc18377f652b55eced0e361fe17f72ea71d` contains a
30,000 × 256 int8 embedding table and a plain BertPreTokenizer. WordPiece sees
each complete BERT word and accepts up to 100 scalars per word. The vocabulary's
median UTF-8 length is 6 bytes, so the 8,192-token limit first caps the input at
49,152 Unicode scalars. Unknown tokens consume a token slot before removal.
[Release files](https://huggingface.co/minishlab/blink-8M-int8/tree/77b76fc18377f652b55eced0e361fe17f72ea71d) · [SHA-256 manifest](../scripts/blink-english.sha256)

The pinned encoder oracle above produced 35 cases with 33,550 ordered IDs.
Go matched every ID, every availability decision and all 8,960 coordinates at
absolute tolerance `1e-6`. The boundary cases use distinct punctuation at the
cut, a literal unknown in slot 8,192, a multibyte input crossing the scalar
cap and 100- and 101-scalar words.

The 40-point sweep ran against the English bundle by path, before catalog
admission. It maximized correct sources in the top three, then minimized
irrelevant answerable returns plus all no-answer returns. A new candidate
uses the highest cutoff in a remaining tie. **0.20** won outright with 7/7
sources and 9 irrelevant returns. The next best cutoff, 0.15, had 7/7 and
10 irrelevant returns. The study froze 0.20 before loading the held-out corpus.

| Split | Retrieval | Correct source @3 | Answerable irrelevant / returned | No-answer prompts with returns | No-answer returns | Warm p95 (ms) | Daemon RSS (MiB) |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Original | Associative | 4/7 | 2/11 | 2/4 | 5 | 36.21 | 162.92 |
| Original | English 0.20 | 7/7 | 3/17 | 2/4 | 6 | 32.86 | 183.62 |
| Original | Multilingual 0.15 | 6/7 | 3/15 | 3/4 | 8 | 32.40 | 257.80 |
| Held-out | Associative | 4/8 | 4/8 | 3/4 | 6 | 43.84 | 177.95 |
| Held-out | English 0.20 | 5/8 | 6/11 | 3/4 | 7 | 32.76 | 189.41 |
| Held-out | Multilingual 0.15 | 8/8 | 9/17 | 3/4 | 7 | 33.02 | 271.03 |

On the original English questions, both models found all three direct sources
and the graph source. English found 3/3 paraphrases and multilingual found
2/3. On held-out questions, both found the two identifiers and all three
conflicting decisions, including the Portuguese retention question. English
missed all three PT-BR paraphrases over English memories. Multilingual found
all three. Both models' seven held-out no-answer returns comprised six existing
lexical candidates and one new vector match.

The table uses the two installed catalog aliases on the final CLI. The English
alias reproduced all 40 candidate scores and both splits' retrieval results.
Both studies ran on the same macOS arm64 host with Go 1.27.4, LadybugDB 0.17.0
and the plugin launcher, with IP blocked after download. Each measurement used
a fresh database and daemon, warmed all queries and timed five repetitions per
query. The associative rows above are from the English study. The repeated
associative control in the multilingual study returned identical scores.

To reproduce the candidate study, use the observer and Python environment
from the encoder oracle section, then run from the checkout root.

```sh
./scripts/download-blink.sh --english build/models/blink-english
export BIGBRAIN_BLINK_ENGLISH_BUNDLE="$PWD/build/models/blink-english"
HF_HUB_OFFLINE=1 python tests/memory/blink_reference.py --english "$BIGBRAIN_BLINK_ENGLISH_BUNDLE"
go test -count=1 -run '^TestEnglish(ReleaseGoldens|BundleLocalIdentity)$' ./internal/blink ./internal/modelcatalog
make build
CGO_CFLAGS="-I$PWD/lib-ladybug" CGO_LDFLAGS="-L$PWD/lib-ladybug" \
  go run -tags system_ladybug -ldflags "-r '$PWD/lib-ladybug'" ./tests/acceptance \
  --cutoff-study-bundle "$PWD/build/bigbrain" tests/memory "$BIGBRAIN_BLINK_ENGLISH_BUNDLE" \
  77b76fc18377f652b55eced0e361fe17f72ea71d
```

After installing both revisions, run the catalog study above once per alias.
With `BIGBRAIN_BLINK_ENGLISH_BUNDLE` set, the existing CLI settings test also
checks both revisions' cutoffs, rankings and persistent vector reuse across
a restart and project selection changes.

```sh
python3 tests/memory/cli_model_settings.py "$PWD/build/bigbrain" \
  "$BIGBRAIN_BLINK_BUNDLE" "$PWD/build/models/glove-50.gz"
```

## Code Blink admission

Revision `fab6ed20c9564d7c2b285cabcb977b21544bcd2c` has a 62,500 × 256
int8 table and a plain BertPreTokenizer. Its seven-byte vocabulary median gives
a pre-cap of 57,344 input scalars at the 8,192-token limit. All 41 real-bundle
cases matched the pinned encoder on 41,821 ordered post-policy IDs, vector
availability and all 10,496 coordinates (absolute tolerance `1e-6`). Probes
include mixed-case identifiers, paths, operators, multibyte symbols, 8,191–8,193
tokens, and both a literal unknown and a failed WordPiece word in the last slot.
[Release files](https://huggingface.co/minishlab/blink-code-16M-int8/tree/fab6ed20c9564d7c2b285cabcb977b21544bcd2c) · [SHA-256 manifest](../scripts/blink-code.sha256)

The common 40-cutoff sweep ran on the local candidate with four no-answer
controls per split. **0.20** was the unique winner on the original split with
7/7 expected sources and seven irrelevant returns in total. The next best
cutoff, 0.175, kept all seven sources with ten irrelevant returns. The cutoff
was frozen before either held-out evaluation. The table reports the local
candidate run using the plugin launcher on macOS arm64 with Go 1.27.4,
LadybugDB 0.17.0 and IP blocked. A fresh CLI installation of `blink-code`
reproduced all 40 sweep scores and both splits' retrieval results at the
catalog default.

| Split | Correct source @3 | Answerable irrelevant / returned | No-answer prompts with returns | No-answer returns | Warm p95 (ms) | Daemon RSS (MiB) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Original | 7/7 | 2/17 | 2/4 | 5 | 33.63 | 190.48 |
| Held-out | 4/8 | 5/9 | 3/4 | 6 | 34.49 | 194.75 |

Code Blink retrieved both identifiers and two of three conflicting decisions.
It missed the three PT-BR paraphrases over English memories. All six held-out
no-answer returns were already lexical candidates.

The separate code fixture contains ten Go function bodies from BigBrain, two
symbol lookups and four English descriptions of behavior. Each query has one
expected source. All models used their frozen cutoffs on the same records.
Seeding once preserves the ID tie-break across models. A newly seeded database
can change which tied associative candidates reach the top three.
[Code retrieval fixture](../tests/memory/code-retrieval.json)

| Retrieval | Symbol @3 | Description @3 | Irrelevant / returned |
| --- | ---: | ---: | ---: |
| Associative | 2/2 | 1/4 | 9/12 |
| Code 0.20 | 2/2 | 4/4 | 10/16 |
| English 0.20 | 2/2 | 4/4 | 8/14 |
| Multilingual 0.15 | 2/2 | 4/4 | 9/15 |

The three encoders had equal source coverage on these snippets. Code Blink
returned more unrelated functions. The fixture measures symbol and behavior
search within a small Go corpus.

To reproduce, use the pinned observer and Python environment above. Set the
English and multilingual bundle paths as in their evaluations.

```sh
./scripts/download-blink.sh --code build/models/blink-code
export BIGBRAIN_BLINK_CODE_BUNDLE="$PWD/build/models/blink-code"
HF_HUB_OFFLINE=1 python tests/memory/blink_reference.py --code "$BIGBRAIN_BLINK_CODE_BUNDLE"
go test -count=1 -run '^TestCode(ReleaseGoldens|BundleLocalIdentity)$' ./internal/blink ./internal/modelcatalog
make build
export CGO_CFLAGS="-I$PWD/lib-ladybug" CGO_LDFLAGS="-L$PWD/lib-ladybug"
go build -tags system_ladybug -ldflags "-r '$PWD/lib-ladybug'" -o build/acceptance ./tests/acceptance
build/acceptance --cutoff-study-bundle "$PWD/build/bigbrain" tests/memory "$BIGBRAIN_BLINK_CODE_BUNDLE" \
  fab6ed20c9564d7c2b285cabcb977b21544bcd2c
build/acceptance --compare-retrieval "$PWD/build/bigbrain" tests/memory/code-retrieval.json \
  "$BIGBRAIN_BLINK_CODE_BUNDLE" 0.20 "$BIGBRAIN_BLINK_ENGLISH_BUNDLE" 0.20 "$BIGBRAIN_BLINK_BUNDLE" 0.15
```

## Potion format investigation

Potion Base 8M is the negative control for the native Blink loader. Its pinned
bundle loads in Model2Vec 0.11.0 as a normalized 256-dimensional float32 model.
The reference produced a vector of norm 0.99999994 for `queue recovery` and
zero vectors for empty text and literal `[UNK]`. BigBrain rejected the same
bundle at `config.json: expected normalized int8 embeddings`. With the directory
set through `BIGBRAIN_EMBEDDINGS`, the running daemon reported `incompatible`.
The hybrid query returned the recorded source with `model_unavailable` and
matched the full associative result after removing the fallback field.

The inventory uses the released config, tokenizer and safetensors header at
each revision. Only Base 8M was downloaded in full and run. Each header
describes a single row-major `embeddings` tensor. Token IDs address the rows
directly. The files contain no separate scales, pooling weights or row mapping.

| Pinned release | Tensor shape and file size | Tokenization | Input pre-cap at 512 tokens |
| --- | --- | --- | ---: |
| [Base 8M](https://huggingface.co/minishlab/potion-base-8M/tree/bf8b056651a2c21b8d2565580b8569da283cab23) | F32 [29,528 × 256], 30,236,760 bytes | Lowercasing BERT normalizer, BERT pre-tokenizer, WordPiece | 3,072 scalars |
| [Retrieval 32M](https://huggingface.co/minishlab/potion-retrieval-32M/tree/6fc8051fab2a1e0ee76689cf08c853792ac285e7) | F32 [63,091 × 512], 129,210,456 bytes | Lowercasing BERT normalizer, BERT pre-tokenizer, WordPiece | 3,584 scalars |
| [Multilingual 128M](https://huggingface.co/minishlab/potion-multilingual-128M/tree/73908c3438cf03b6a01bcb9611d62b23d0726f08) | F32 [500,353 × 256], 512,361,560 bytes | Precompiled character map, punctuation and whitespace replacements, Metaspace (`▁`, always prepended, `split=false`), scored Unigram | 5,632 scalars |

All three configs enable normalization and omit both `embedding_dtype` and
`max_length`. Model2Vec defaults to 512 tokens for these configs despite their
`seq_length` of 1,000,000. Its Rust encoder caps input scalars using the
vocabulary's median UTF-8 byte length (6, 7 and 11 respectively), disables
automatic special tokens, takes the first 512 IDs and then drops unknown ID 1.
For these F32 tables it sums the retained rows in float32, divides by their
count and applies L2 normalization with a norm floor of `1e-12`. Empty input
produces a zero vector. [Reference configuration](https://github.com/MinishLab/model2vec/blob/439527a6dfdb33b618cff6e45f23adde485874bd/model2vec/model.py) · [Reference tokenizer and pooling](https://github.com/MinishLab/model2vec-rs/blob/a024c4e055a98255f4201e41332a78204d332a30/src/model.rs)

**Priority.** Retrieval 32M is the first candidate for an English memory-search
experiment. English Blink already found all seven original sources. A useful
gain would be fewer irrelevant or no-answer results at equal source coverage
on held-out English queries, measured alongside warm p95 and daemon RSS.
Its 512 coordinates require a variable-width model loader and store adapter.
The index already scores slices and the cache checks the active dimension
and encoder fingerprint. A 512-coordinate vector needs 2,048 bytes of
coordinate storage per memory, twice the Blink payload. Base 8M remains the
format control. Revisit Multilingual 128M for a specific cross-language miss
that would justify its Unigram pipeline and a weights file above the native
loader's 128 MiB limit. [English Blink results](#english-blink-admission)

Each future catalog candidate needs an independent reference run on its exact
bundle. Check ordered IDs after truncation and unknown removal, zero-vector
availability, and every coordinate within `1e-6`. Calibrate that revision on
the original queries and no-answer controls, freeze the cutoff, then compare
held-out retrieval with the corresponding Blink baseline. The measurements
above establish format compatibility limits only.

### Reproduce the Base 8M control

From the checkout root, run the following in a shell. The Go test checks the
byte length and SHA-256 of all three files before exercising the loader. The
CLI test uses a fresh database for each fallback case. [Pinned sizes and hashes](../internal/blink/model_test.go)

```sh
(
  set -eu
  BIGBRAIN_POTION_BASE_8M_BUNDLE=$(mktemp -d)
  export BIGBRAIN_POTION_BASE_8M_BUNDLE
  trap 'rm -rf "$BIGBRAIN_POTION_BASE_8M_BUNDLE"' EXIT
  release=https://huggingface.co/minishlab/potion-base-8M/resolve/bf8b056651a2c21b8d2565580b8569da283cab23
  for file in config.json tokenizer.json model.safetensors; do
    curl -fsSL --retry 3 "$release/$file?download=true" -o "$BIGBRAIN_POTION_BASE_8M_BUNDLE/$file"
  done
  export BIGBRAIN_BLINK_BUNDLE="$PWD/build/models/blink"
  ./scripts/download-blink.sh "$BIGBRAIN_BLINK_BUNDLE"
  go test -count=1 -run '^Test(PotionBase8MRejected|ReleaseGoldens)$' ./internal/blink
  make build
  python3 tests/memory/cli_blink.py "$PWD/build/bigbrain" "$BIGBRAIN_BLINK_BUNDLE"
)
```
