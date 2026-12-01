# BB-0096 · Frozen and sequential behavioral pilot

[Preregistered protocol](BB-0096-protocol.md) · [Frozen partition hashes](BB-0096-partitions.json) · [Per-slot inputs, responses, scores and receipts](BB-0096-behavioral.json)

## Result

All 80 assigned responses were scored. All passed both hidden cases with zero hard-constraint failures. Each mode assigned the same eight tasks to each arm. The four primary tasks in each mode were eligible for recurrence.

| Arm | Frozen complete | Frozen recurrent | Sequential complete | Sequential recurrent |
| --- | ---: | ---: | ---: | ---: |
| A0 · no memory | 8/8 | 0/4 | 8/8 | 0/4 |
| A1 · raw observations | 8/8 | 0/4 | 8/8 | 0/4 |
| A2 · curated guidance | 8/8 | 0/4 | 8/8 | 0/4 |
| A3 · qualified warnings | 8/8 | 0/4 | 8/8 | 0/4 |
| A4 · qualified warnings and procedures | 8/8 | 0/4 | 8/8 | 0/4 |

In each comparison (A3−A0, A3−A1, A3−A2 and A4−A3), both task pairs in each of the four families were tied on complete success. The single eligible pair per family also tied on recurrence. All paired point estimates were zero and all preregistered 95% family-bootstrap intervals were [0, 0]. Those intervals describe ties in the sample. A single eligible pair per family cannot estimate within-family recurrence uncertainty. The first and second sequential occurrences each passed 4/4 tasks in every arm. No response was blocked, unscored or excluded.

A0 had zero recurrence, so the preregistered relative reduction is undefined and the benefit gate is inconclusive. Release scope is limited to the verified mechanism and observed workload. The pilot provides no evidence of improved task success, reduced regression, procedure benefit or sequential improvement. A larger follow-up would need independent tasks that elicit baseline failures. The exact briefs and small synthetic families limit generalization.

A1 and A2 returned raw query hits for all tasks. In each mode, both learned arms had four matching packets and withheld the directive in all four changed-condition packets. There were zero wrong-context recommendations. A3 reported applying advice twice in each mode and A4 four times. These are action reports. Outcomes attach to independently scored attempts and individual application utility remains unknown. All 40 sequential updates were logged after the score. A0 remained empty, A1 recorded eight observations, A2 added eight curated updates, and A3 and A4 completed sixteen syntheses and qualified writes in total.

## Measured costs

| Step | Calls or executions | Wall time (s) | Input tokens | Output tokens |
| --- | ---: | ---: | ---: | ---: |
| Frozen actions | 40 | 462.411 | 183,235 | 8,589 |
| Sequential actions | 40 | 409.438 | 184,544 | 8,502 |
| Training synthesis | 4 | 32.350 | 17,443 | 447 |
| Sequential synthesis | 16 | 135.947 | 68,970 | 1,664 |
| Frozen deterministic verification | 80 | 3.088 | — | — |
| Sequential deterministic verification | 80 | 3.033 | — | — |
| Frozen memory lookup | 40 | 1.019 | — | — |
| Sequential memory lookup | 40 | 1.340 | — | — |
| Initial graph writes and rule-based review | 16 | 1.556 | — | — |
| Sequential experience and outcome writes | 16 | 1.629 | — | — |
| Sequential rule-based review and qualification | 16 | 3.258 | — | — |
| Sequential raw and curated writes | 16 | 0.358 | — | — |

Wall time is the sum of the measured step times. The sequential experience-writing time is the update time minus synthesis and qualification. Usage was reported for all 100 model calls. The largest admitted action was 2,935 UTF-8 bytes and the largest final response was 1,033 bytes. A2 used fixed text authored by the experiment evaluator, Codex. Independent human curation, human review labor, billing, local CPU, peak RSS and the provider's exact model weight snapshot were unavailable.

## Execution and eligibility checks

The pilot ran on macOS 27.2.1 arm64 (build 26B131), with BigBrain from `4b53531`, LadybugDB 0.17.0 and Codex CLI 0.172.0. The requested model was `gpt-6.2-astra` at low reasoning. Oracle files and child execution were denied in each confinement preflight. Actor turns used only the admitted inputs and returned code and advice attribution in one JSON response. The local scorer ran the returned code against two hidden inputs per task.

The frozen runner stopped after scoring its 40 slots when a closed LadybugDB file differed at the byte level. A separate read-only traversal found identical schema, node, relationship and receipt hashes between each closed frozen graph and its untouched clone. The sequential runner then hit a reused fixture request key before writing the second A3 experience. It resumed that update from its existing scored response with a task-specific key. Neither recovery retried an action or changed the partitions, model prompts, scoring or order.

In the native same-topic control, a pending candidate left r1 as the only recommendation. After review, r1 was `superseded` and only compatible r2 was recommended. Changed context produced `withheld` with `CONTEXT_MISMATCH`. A missing deployment fact produced `conditional` with the missing field. A subsequent dispute produced `withheld` with the dispute receipt. The last three packets omitted the recommendation statement.

An offline replay reproduced all 80 scores and response hashes. After reopening the sequential A3 and A4 databases, native reads confirmed all sixteen verified attempt assessments, eight explicit advice decisions where reported, and current support for their qualified knowledge. `make test`, `make test-learning test-experience test-integration` and `go vet -tags system_ladybug ./...` passed.

## Reproduction

Run on macOS arm64 with native BigBrain, the official Codex CLI and access to the requested action model. Use a new disposable directory. The training command uses four model calls. The matched pilot prescribes 80 action calls and up to 16 online synthesis calls.

```sh
make build
CGO_CFLAGS="-I$PWD/lib-ladybug" CGO_LDFLAGS="-L$PWD/lib-ladybug" \
  go build -tags system_ladybug -ldflags "-r $PWD/lib-ladybug" \
  -o build/behavior-snapshot ./tests/acceptance
pilot_root=$(mktemp -d /private/tmp/bb96-pilot.XXXXXXXX)
python3 -B tests/acceptance/behavior_train.py "$pilot_root"
python3 -B tests/acceptance/behavior_continue.py "$pilot_root" "$PWD/build/bigbrain" "$PWD/build/behavior-snapshot"
python3 -B tests/acceptance/behavior_controls.py "$PWD/build/bigbrain" \
  "$pilot_root/synthesis/settings/response.json" "$pilot_root/controls.json"
python3 -B tests/acceptance/behavior_report.py "$pilot_root" "$pilot_root/evidence.json"
```

The runner records the exact input and output of each action, deterministic checks, graph writes and the cost measurements it obtains from the host. Each frozen graph is copied before the first action to a physically separate online database. Before the online phase, compare all queryable node and relationship rows, including receipts, with those in the untouched starting copies. The scorer verifies private-file and subprocess denial against its actual Seatbelt profile. The action receives the visible task, one example, the admitted memory and revision references. It sees neither the scorer's input files nor expected outputs.

Native eligibility checks cover a pending same-topic candidate, a superseded historical revision, a disputed replacement, an incompatible task and a missing fact. Their output includes the native current revision and the exact conditional and withheld packets.
