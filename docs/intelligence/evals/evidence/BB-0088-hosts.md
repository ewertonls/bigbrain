# BB-0088 · Native prompt-hook delivery

On December 1, 2026, Codex CLI 0.172.0 and Claude Code 2.1.326 delivered the packaged BigBrain context in their first model request for the submitted task. The test ran on macOS 27.2.1, build 26B131, ARM64. It observed the actual local CLI processes and their model HTTP requests. [Reproducible host fixture](../../../../tests/acceptance/trigger_hosts.py)

## Observations

| Host and event | Projected context | Hook execution | Hook output to first model request | Model input |
| --- | ---: | ---: | ---: | --- |
| Codex · task advice | 682 UTF-8 bytes | 48.9 ms | 8.4 ms | `developer` text in `POST /v1/responses` |
| Codex · verified result | 339 bytes | 53.4 ms | 8.6 ms | `developer` text in the same endpoint |
| Claude · task advice | 682 bytes | 53.5 ms | 19.9 ms | `user` text in `POST /v1/messages?beta=true` |
| Claude · verified result | 339 bytes | 52.6 ms | 21.2 ms | `user` text in the same endpoint |

Each row represents one turn and one model request. A recorder measured elapsed time around the shipped shell command and took a monotonic timestamp after reading its complete stdout. The HTTP endpoint timestamped the arrival of the request. The fixture located the exact returned text in a model-visible message and completed the turn with a fixed reply. The timings describe individual local runs. Measuring model behavior or latency percentiles requires a separate experiment.

### Trust and host inputs

| Host | Control and authorized invocation | Actual fields on `UserPromptSubmit` |
| --- | --- | --- |
| Codex | Installed the local probe with `codex plugin marketplace add DIR` and `codex plugin add probe@fixture-local`. Default hook trust delivered zero callbacks. In a separate disposable profile with the same installation, `codex exec --dangerously-bypass-hook-trust` explicitly authorized the vetted fixture hooks for that invocation and delivered one callback. | `cwd`, `hook_event_name`, `model`, `permission_mode`, `prompt`, `session_id`, `transcript_path`, `turn_id` |
| Claude | A clean `claude --print` profile delivered zero callbacks. Adding `--plugin-dir DIR` to that invocation loaded the local probe and delivered one callback. Claude documents that print mode skips its interactive workspace trust dialog. The test supplied an isolated, test-owned workspace and used `--setting-sources ""`. | `cwd`, `hook_event_name`, `permission_mode`, `prompt`, `prompt_id`, `session_id`, `transcript_path` |

Both controls completed one normal model request. The authorized probes returned a fresh 37-byte random marker, absent from the input prompt and from the endpoint's fixed reply. The first request carried the marker 5.7 ms after the Codex recorder timestamp and 18.8 ms after the Claude timestamp. The verified surfaces are local Codex exec/resume and local Claude print/resume. Interactive trust dialogs, desktop orchestration, cloud orchestration and host versions outside the table require their own measurements.

The probe submitted this exact text to both CLIs:

```text
BigBrain task
{"task_id": "host-timing", "goal": "Review the installed package in a clean directory."}
```

Both delivered the prompt verbatim with `hook_event_name=UserPromptSubmit` and the absolute workspace in `cwd`. Codex reported `model=gpt-5.4`, `permission_mode=bypassPermissions`, `turn_id=01a22fe8-661c-74e2-b16c-ab32fa95e192` and a null transcript path for the ephemeral probe. Claude reported `permission_mode=default`, `prompt_id=59444ca1-f77b-428d-b5cc-722dc20b5747` and a path inside its disposable profile. The packaged test retained sessions across separate CLI launches. The session ID stayed constant and the submission IDs changed with each turn.

### Packaged task and result

The fixture copied the two shipped manifests and launchers into its local plugin package. A recorder around `scripts/session-hook` forwarded the original stdin and arguments to the original shell command. The CLI executable and the advice database were the ones created for this run.

1. A native executable first failed a clean-directory launch and then passed after its dependency was packaged. The fixture recorded both checks, submitted a candidate and qualified its first revision through the CLI.
2. Each host submitted a complete `BigBrain task` request with BigBrain's default session policy. The registered hook ran once and returned `{}`. The expected advice was absent from that first model input.
3. The test opened the native viewer bound to the host-provided session ID, enabled `task_intent` and `prepare_result` through its authenticated policy endpoint, and confirmed `policy_source=session`. The resumed task delivered exactly the fingerprint and content returned by explicit CLI advice with the same content budget. Both hosts received local family `U3UHHM75J2PDXPP4IDUAVQRUIF`, revision 1, with fingerprint `428b634b03a681fec793cc10664484b435da45d5b2d32ff54eb892a25bb609e4`.
4. The next submitted prompt identified the verified assessment under `BigBrain result`. Both hosts delivered the matching experience, assessment, target, execution, observed result and source snapshot as context. The native timeline read after the three turns matched the original timeline, including applications and assessments.

After binding grants and handoff saves to the database identity, a second run delivered the same 682-byte advice and 339-byte result packets in both hosts. Codex received them in the next model request 9.2 and 12.7 ms after hook output. Claude received them after 21.3 and 22.8 ms.

The event-level gate covers duplicate delivery, interruption, stopped-daemon handling and same-topic eligibility. It also exercises individual reauthorization after database replacement, rotation across two pending handoffs, and recovery of a legacy handoff after restarting its original daemon. [Native trigger acceptance](../../../../tests/acceptance/task_triggers.py)

## Reproduction

This fixture requires macOS with `sandbox-exec`, the two installed CLIs, Python 3, a C compiler, `zstd` and the local BigBrain build dependencies. From the repository root run:

```sh
make build
python3 -B tests/acceptance/trigger_hosts.py --binary build/bigbrain
```

Use `--host codex` or `--host claude` to select one CLI. To retain the hook inputs and outputs, supply `--work-dir` with a new empty directory. Each case writes its callback records to `HOST-MODE/hook.jsonl`. Running without `--binary` executes only the two host capability controls.

The fixture gives each invocation a disposable home and CLI configuration, uses a local API key placeholder for Claude and selects a loopback provider for Codex. A macOS sandbox restricts host network access to loopback and local Unix sockets and denies access to personal profiles and Keychain. The endpoint returns fixed protocol frames and makes no upstream requests.
