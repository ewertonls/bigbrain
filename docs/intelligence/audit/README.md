# Intelligence kit integration audit

The [specification index](../README.md) is the entry point for implementing a task. This directory documents what came across from the kit, where to find it, and which original proposals were superseded.

| Record | How to use it |
| --- | --- |
| [Deterministic inventory](INVENTORY.json) | Compare path, byte length and SHA-256 at intake. It includes all 165 files found under the original root and 119 relevant committed files at the named repository revision. Both lists are sorted by path. |
| [Artifact coverage matrix](COVERAGE.md) | Look up any original file, its canonical destination, requirements, disposition, evidence and unresolved differences. |
| [Independent domain findings](FINDINGS.md) | Inspect research limitations, code and privacy boundaries, contract validation, scenario staging, historical packaging checks and native task corrections. |
| [Native card references](TASK-REFERENCES.md) | See which card references or requirements changed and which records needed no correction. |

“Preserved” retains the complete technical content. “Integrated” reconciles it with current decisions. “Superseded” points to the active successor. “Excluded” accounts for packaging or filesystem material with no independent implementation requirement. The matrix records the original filenames as provenance. Following its destination links requires only repository files.

## Rechecking from a repository copy

From the root, run the native read commands below. Then open the ready card's source seams, contract, fixtures and verification section. Use the task Markdown directly when reading a source-only export without Kadai installed.

```sh
kadai validate --json
kadai tree
kadai ready --json
kadai show BB-0067
```

To check historical pins in a full Git checkout, resolve the tree and every `commit:path` in the [source manifest](../architecture/SOURCE-BASELINE.json). The SHA-256 inventory identifies the original artifact bytes. Reproducing historical upstream benchmark runs would additionally require their datasets, models and pinned environments.

## Verification record

During the initial integration audit, a fresh read-only Codex session received an export of the 401 tracked or new repository files, without Git history, ignored Kadai journals, the extracted kit or its ZIP. It started with the roadmap and native commands, found the sole ready result BB-0067 (already `in_progress` at intake), and traced its three completed prerequisites. It located the write owner, schema migration, client and server codecs, replay/deletion tests, positive and negative records, and E02/E03/E12/E20. It reconstructed the expected one-winner revision race, restart and deleted-creation replay, the local/public support boundary and the role of a shape-valid wrong-scope record. It also found the task owners and exit criteria for phases 09–11.

Both the working tree and the repository-only copy passed Kadai validation with zero errors and warnings. The 97-record listing, dependency tree and ready output match intake. All 37 intelligence card frontmatters and existing logs were checked. BB-0065 and all four milestone files match their intake bytes. Twenty-five cards received documentation or requirement edits; twelve needed none.

The link walk starting from the intelligence index reaches all 55 canonical files. The scan resolved 876 local Markdown references across 63 files (including 148 heading fragments) and all 34 ledger claim locators. The repository README also links directly to the index. The coordinator repeated the contract checks in the export with an invalid date-time control for each of the ten timestamp fields. Every source inventory path has one matrix row. The final dispositions are 17 preserved, 34 integrated, 108 superseded and six excluded. No artifact remains pending.

The seven Mermaid flowcharts were syntax-checked with Mermaid's flowchart grammar using plain-text labels. Node/edge counts agreed with the editable render sources. All seven SVGs rendered from DOT and were inspected as images. The target renderer for the stored SVGs was Graphviz 14.1.3; browser-specific rendering of Mermaid source was outside this check.

Running BB-0067's actual spike requires the Go toolchain, pinned binding and LadybugDB 0.17.0 library. The repository provides checksum-verified setup for a fresh development checkout. The session verified the instructions and inputs; runtime behavior, host-specific hook delivery, resource thresholds and agent improvement remain assigned to their implementation and evaluation tasks.
