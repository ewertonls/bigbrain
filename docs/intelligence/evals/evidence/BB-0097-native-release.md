# BB-0097 · Native release evidence

[Recorded package checks, receipts and environment](BB-0097-native-release.json)

## Hard constraints

The macOS ARM64 release consists of the executable, the adjacent LadybugDB 0.17.0 library and both dependency licenses. The executable resolves `@rpath/liblbug.0.dylib` through `@executable_path/../lib`. Both Mach-O files declare macOS 13.3 as their deployment minimum. The original package build inherited the build host's 27.2 SDK deployment target. The package target now sets 13.3 explicitly.

The packaged binaries were built on macOS 27.2.1 arm64 with Go 1.27.4. The current archive came from `8903437` with the deployment-target pin above. The old archive came from `8380ea4`, the v8 runtime. The acceptance VM used Tart 2.42.0 and the vanilla Tahoe image at digest `sha256:eeec54bfe1f076e27786c5d92b89187a05b1d109b5071eb2dcdf02d596e34640`. The guest had four vCPUs and 8 GiB RAM. The test mounted only the acceptance media and the output directory. The network was host-only during setup. The Ethernet service and link were disabled before copying the package to local storage. The recorded routing table contained only local routes and macOS interface-scoped IPv6 tunnel defaults. Xcode, Command Line Tools, Go and Docker were absent. Portable Python, Git and the precompiled test programs belonged to the test kit. [Tart VM and share documentation](https://tart.run/quick-start/)

| Environment | Coverage |
| --- | --- |
| macOS Tahoe 26.6.2 arm64, build 25G83 | Clean offline package suite exited zero. Archive hashes matched the build host. The executable without the adjacent library failed to load. The full bundle loaded its own library. |
| macOS 27.2.1 arm64, build 26B131 | Build host. The copied package passed the two-runtime upgrade, the native qualified loop and the transfer, export, recovery and integration fixtures before verification in the VM. The repository gates also passed here. |
| Linux ARM64 | The separate source-built performance workload ran in Ubuntu. The current Docker-built distribution and its upgrade from v8 were untested. |
| Other macOS versions, Intel, Linux x86-64 and Windows | No clean distribution verification for this release. The declared deployment minimum is binary metadata. Gatekeeper quarantine, signing and notarization were outside the local archive check. |

On the guest, v8 wrote the initial data, the successful receipt, the tombstone and the reviewed handoff. Both clients replayed legacy operations across daemon versions. The upgraded database preserved the data and original IDs across restart. The receiving session recovered the cited handoff within 444 bytes. Project B could not retrieve A's private data. Global retrieval required explicit inclusion. An unavailable model yielded `model_unavailable` and deterministic text retrieval. After the old runtime rejected the migrated database, the stopped v8 image and plugin-state backup restored the original behavior with the matching binary.

The precompiled training app failed with a missing library and exited zero with the library restored. A reviewed warning reached a different session before the task. That session applied revision 1, relocated a distinct app and independently verified exit zero with `target ready`. The recorded application utility remained unknown. The same-topic control exercised pending, superseded, incompatible, missing and disputed guidance. Only the compatible current revision recommended an action.

The guest also passed the structured publication, target-local outcomes, scoped deletion, crash recovery, local Explorer transport, explicit preference and deterministic skill export fixtures. The native hooks passed 59 measured invocations with a maximum of 1,861 ms, plus duplicate delivery, replay, opt-in, pause, saturation and physical database replacement controls. Separate Codex 0.172.0 and Claude Code 2.1.326 runs in BB-0088 established the hook order through each supported CLI host. [Host evidence](../../../../tasks/11-intelligence-release/01-hook-adapters.md)

| Surface | Accepted behavior | Evidence |
| --- | --- | --- |
| F01 · Experience learning | Capture evidence, record an attempt and its checked result, qualify a proposal, receive pre-task advice and record an exact application. Recovery and receipts preserve unknown utility. | [Qualified loop and gates](../../../../tests/acceptance/qualified_loop.py) |
| F02 · Negative knowledge | Recommend only the current reviewed revision in compatible context. Leave pending and superseded content out of the recommendation. | [Eligibility controls](BB-0096-behavioral.md#execution-and-eligibility-checks) |
| F03 · Anticipatory recall | Show bounded pre-task advice. The Codex and Claude Code trigger requires opt-in for the session and physical database. Handoff and deterministic fallback work without a model. | [Host verification](../../../../tasks/11-intelligence-release/01-hook-adapters.md) |
| F04 · Cross-project learning | An approved public projection transfers to a different project. Private evidence and target outcomes stay local. Removing the source preserves the independent publication. | [Transfer verification](../../../../tasks/09-revision-transfer/06-transfer-evaluation.md) |
| F05 · Adaptive strategies | Compare exact revisions, reject a stale editor, preserve application history and restore previous content as a new revision. | [CLI contract](../../contracts/learning-wire-v1.md) |
| F06 · User modeling | An explicit scoped preference can override a global default and be corrected. Inferred preference candidates are deferred under BB-0089. | [Product feature](../../product/FEATURES.md#f06-user-modeling) |
| F07 · Knowledge reconciliation | A recorded dispute withholds a directive. An explicit context split can narrow its eligibility. | [Product feature](../../product/FEATURES.md#f07-knowledge-reconciliation) |
| F08 · Skill distillation | Export a deterministic, review-bound Markdown draft. Shared export uses the independently approved public revision. Host installation adapters are outside the export contract. | [Export contract](../../contracts/learning-wire-v1.md#portable-procedure-drafts) |
| F09 · Uncertainty and gaps | Missing facts yield conditional advice. Incompatibility and dispute yield withheld advice. The reply carries reasons without a directive. | [Eligibility controls](BB-0096-behavioral.md#execution-and-eligibility-checks) |

The optional base MCP parity fixture still runs. New learning operations over MCP (BB-0094) and leased synthesis jobs (BB-0093) remain deferred. The verified native workflow uses the CLI, daemon and approved files. Only the optional synthesis step in the behavioral experiment used a model service.

## Behavioral and resource results

The 80-slot behavioral pilot passed all tasks in both modes across all five arms. The no-memory control had zero recurrence. The pilot provides evidence for the tested eligibility rules, no measured improvement in success or recurrence, and no basis for broader benefit claims. [Behavioral results](BB-0096-behavioral.md)

On a separate two-vCPU, 8 GiB Linux ARM64 VM, 1,000 memories and 16 qualified heads measured warm p95 of 76.2 ms with Blink and 76.8 ms with the model absent. At 10,000 memories and 140 heads, p95 exceeded 500 ms and sustained runs hit the 4 GiB RSS stop condition. Those measurements cover the source-built benchmark and its workload. Continuous use at the larger workload remains unverified. [Resource results](BB-0095-advice-resources.md)

## Operating policy

Install the complete bundle in its own directory and update the plugin's absolute executable pointer. Local Git is needed for binding multiple worktrees. Use explicit reviewed task facts and outcome evidence. Enable automatic advice and result delivery only for the relevant session and database. Preserve conditional and withheld status when rendering advice. Keep review, task success and usefulness as separate records. A portable skill export is a draft for review.

Before upgrading, stop the old daemon and back up the stopped database directory and its private plugin state. Retain the matching old executable and native library. Install the new package alongside it, switch the pointer and start with a scoped read. Confirm the expected IDs, the reviewed handoff and the daemon capabilities before enabling new writes.

To roll back an upgrade, stop the new daemon, keep a separate copy of the upgraded graph and restore the pre-upgrade database and its plugin state. Select the matching old executable and library. An old writer refuses the migrated catalog with `DATABASE_INCOMPATIBLE`. Restore from the stopped backup before reopening with the old runtime. Session authorizations tied to a physical database must be checked if the restored database directory has a new identity. [Migration and rollback contract](../../implementation/MIGRATION-AND-COMPATIBILITY.md#7-upgrade-and-rollback-validation)

## Reproduction

On a build host, run `make package-macos-arm64` for the current checkout. Build the v8 source at `8380ea4` with `MACOSX_DEPLOYMENT_TARGET=13.3 make package-macos-arm64`. Archive the resulting `bin`, `lib` and `licenses` directories as `bigbrain-current.tar.gz` and `bigbrain-v8.tar.gz`.

Prepare the separate acceptance kit with the build host toolchain. To make the test drivers relocatable, build `./tests/acceptance` with `system_ladybug` and `./cmd/bigbrain` with `system_ladybug,foundation_acceptance` and the package's relative rpath. Place them under `kit/bin` as `acceptance` and `bigbrain-faults`. Copy the same LadybugDB library to `kit/lib`. Include a portable Git in `kit/bin` and Python 3 with its standard library in `kit/python`. Copy the acceptance Python fixtures and `relocation-warning.json` under `kit/tests/acceptance`, `integrations` and `plugins/bigbrain` under `kit`, and the procedure example to `kit/docs/intelligence/contracts/examples/procedure.json`.

Use `compile_tool` in [the qualified-loop fixture](../../../../tests/acceptance/qualified_loop.py) on empty `kit/fixtures/train` and `kit/fixtures/target` directories with those two fixture names. Use `compile_static_target` on `kit/fixtures/target/build`. The fixture executables must target the guest's OS version. Put the settings training synthesis from [BB-0096](BB-0096-behavioral.json) in `kit/settings-synthesis.json`. The test drivers and their dependencies are separate from the release archives.

Copy the archives, the kit and [the offline runner](../../../../tests/acceptance/release_macos.sh) to the clean machine. Disconnect networking before installing. The runner checks for inactive physical links, the absence of routable addresses and gateways, and the absence of a compiler toolchain and Docker. It unpacks the archives in a new local directory and records the loader, upgrade, demo and integration results.

```sh
sh release_macos.sh "$media_directory" "$new_work_directory"
```

Repository gates run separately from the installed-package test. Use `make test test-learning test-experience test-integration` and `go vet -tags system_ladybug ./...` with the same LadybugDB flags as the Makefile.
