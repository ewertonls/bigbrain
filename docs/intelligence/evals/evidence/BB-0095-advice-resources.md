# BB-0095 · Local advice resource measurements

The 1,000-memory, 16-head workload completed 96 consecutive advice reads with a warm p95 of 76.2 ms with Blink and 76.8 ms with the model absent. Peak daemon RSS reached 810.0 and 699.9 MiB. At 10,000 memories and 140 heads, warm p95 exceeded the provisional 500 ms target. Both sustained growth runs crossed 4 GiB of daemon RSS and stopped at the diagnostic threshold. [Recorded samples](BB-0095-advice-resources.json)

## Environment and workload

- December 1, 2026. BigBrain runtime `966652c4643688259297eafce007f6b0813ce8ca`, Go 1.27.4, LadybugDB 0.17.0, glibc 2.39. Ubuntu 24.04.5 LTS arm64, Linux 6.8.0-147-generic, Lima 2.3.0 on Apple Virtualization.framework. The VM had two schedulable vCPUs and an 8 GiB allocation, with 8,113,932 KiB visible to Linux and no swap or GPU render device. The host was an Apple M5 Pro with 48 GiB of RAM and an APFS SSD. The guest benchmark used its 16 GiB virtual disk, with the graph and cache in ext4. [Lima VM configuration](https://lima-vm.io/docs/config/vmtype/vz/)
- The shipped daemon accepted 1,000 then 10,000 raw memories through its ordinary record route, with 70% in project A, 20% in project B and 10% global. Review and preparation added 16 then 140 local qualified heads, one pending candidate and their learning artifacts. Each eligible briefing used project A only and had one expected current revision. The other qualified heads advertised incompatible deployment facts. Three related intents rotated in a fixed order.
- Blink multilingual 64M int8, revision `de97a396996d93b039aa48463ab34f5459657529`, 256 dimensions and cosine cutoff 0.15 from the catalog. The report records the model files' SHA-256 hashes and the active configuration. An absent-model environment override exercised lexical and graph fallback.
- Cold means a stopped daemon followed by the first successful CLI advice request. The cache-on-disk cases reused the vector sidecar. Rebuild cases moved the sidecar aside before the first read. Guest and host filesystem page caches remained in place. Rebuild here covers vectors demanded by the advice workload. The persistent graph occupied 7.28 MB and 19.05 MB at the two scales. The vector sidecar occupied 128 and 512 KiB.
- Wall time includes the CLI subprocess and Unix socket. Daemon CPU comes from Linux process counters at 10 ms resolution. RSS and its high-water mark come from Linux process status. The report includes CLI CPU, daemon RSS and anonymous RSS per sample. It omits total host memory, physical graph rows traversed and hardware cache misses.

## Latency, CPU and resident memory

Each row reports nearest-rank percentiles. For six cold samples, p95 is the observed maximum. Sustained rows began with a separate warm-up request.

| Memories / heads | Cache and model | n | p50 / p95 wall ms | Median daemon CPU ms | Peak daemon RSS MiB | Max UTF-8 bytes |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| 1,000 / 16 | Process cold with rebuild | 6 | 233.4 / 257.0 | 225 | 222.9 | 1,046 |
| 1,000 / 16 | Process cold with cache on disk | 6 | 230.0 / 235.6 | 220 | 220.3 | 1,046 |
| 1,000 / 16 | Warm Blink | 24 | 69.8 / 72.6 | 70 | 369.9 | 1,046 |
| 1,000 / 16 | Model absent, process cold | 6 | 139.1 / 147.1 | 125 | 134.5 | 1,066 |
| 1,000 / 16 | Model absent, warm | 24 | 68.7 / 73.5 | 60 | 283.4 | 1,066 |
| 1,000 / 16 | Sustained Blink | 96 | 69.6 / 76.2 | 70 | 810.0 | 1,046 |
| 1,000 / 16 | Sustained model absent | 96 | 69.6 / 76.8 | 70 | 699.9 | 1,066 |
| 10,000 / 140 | Process cold with rebuild | 6 | 702.2 / 769.8 | 665 | 266.7 | 1,074 |
| 10,000 / 140 | Process cold with cache on disk | 6 | 695.7 / 718.2 | 670 | 266.5 | 1,074 |
| 10,000 / 140 | Warm Blink | 24 | 538.4 / 568.9 | 520 | 1,313.3 | 1,074 |
| 10,000 / 140 | Model absent, process cold | 6 | 600.5 / 628.7 | 570 | 182.8 | 1,094 |
| 10,000 / 140 | Model absent, warm | 24 | 537.7 / 557.3 | 520 | 1,184.6 | 1,094 |
| 10,000 / 140 | Sustained Blink | 91 | 562.9 / 610.5 | 540 | 4,126.9 | 1,074 |
| 10,000 / 140 | Sustained model absent | 94 | 563.0 / 597.9 | 550 | 4,099.2 | 1,094 |

The growth runs hit their 128-head inspection budget and returned `INCOMPLETE` with `CANDIDATE_BUDGET_EXHAUSTED`. They still returned the sole compatible, reviewed revision in matching cases. Missing and incompatible facts remained conditional and withheld, respectively. A prior full run measured 64.8 and 579.2 ms warm p95 with Blink at the same scales. Peak sustained anonymous RSS in the growth runs reached 4,099 and 4,071 MiB, respectively.

A diagnostic held the graph fixed at 1,000 raw memories and 140 qualified heads, used no model, and took 40 warm samples per variant. With the original native settings, p95 was 461.2 ms and peak RSS was 1,846.0 MiB. A separate build setting only `lbug.SystemConfig.BufferPoolSize` to 512 MiB measured 451.7 ms and 1,837.4 MiB. Anonymous RSS grew by about 1.6 GiB in each case. Lowering the pool did not resolve the measured growth. Its allocation source remains unidentified. [Diagnostic samples](BB-0095-advice-resources.json)

## Correctness and fallback

- The native learning gate on the same guest verified pending candidates, superseded revisions, visible disputes, current revision selection, scoped transfer and invalidation. The timed fixture independently held the pending candidate out and checked conditional and withheld text in both corpora.
- The absent-model hook delivered 1,152 and 1,180 bytes under the 8,192-byte cap across the two corpora. At the reduced 760-byte cap it delivered 678 and 706 bytes. The verifier compared the full UTF-8 hook body, including its heading and fingerprint, to the CLI packet serialized with the remaining budget.
- Stopping the daemon process temporarily caused silent hook cancellation after 1,011 and 1,016 ms. Retrying the same delivery after resuming the daemon returned the scoped packet in 73 and 580 ms. With the daemon fully stopped, the hook skipped in 4.0 and 3.3 ms. Explicit CLI advice then started it. The suspension test measures the client cutoff and recovery at daemon discovery.
- After a source invalidation on the growth graph, the warm process, a restart with the same sidecar and a restart without a model all withheld that revision. The two Blink reads retained the same fingerprint. The absent encoder could change which ineligible items ranked into the packet while preserving the stale-evidence decision.
- A local external-producer stand-in held a prepared snapshot for 2.5 seconds. Snapshot preparation took 29.3 and 31.5 ms. Foreground advice returned in 69.9 and 549.3 ms while the producer was still pending. These are a lock-isolation check and a separate wall-time measurement for the stand-in. Remote synthesis cost is outside these measurements.

The provisional operating envelope for this 2-vCPU/8-GiB target is the small workload sampled here, up to 1,000 raw memories, 16 local qualified heads and 96 sustained reads per measured daemon run. The small series still exhibited RSS growth. Continuous-operation behavior and intermediate scales remain unmeasured. Promote the growth workload only after addressing sustained RSS growth and repeating the gate. The tested 8 KiB and two-second hook limits held at both scales.

## Reproduction

On an isolated Linux arm64 guest with two vCPUs, 8 GiB of RAM, no render device, a native toolchain and a verified Blink directory, run the following from the repository root. Supply absolute paths for the model and the new report file.

```sh
make build
CGO_CFLAGS="-I$PWD/lib-ladybug" CGO_LDFLAGS="-L$PWD/lib-ladybug" \
  go build -tags system_ladybug -ldflags "-r $PWD/lib-ladybug" \
  -o build/resource-seed ./tests/acceptance
python3 -B tests/acceptance/advice_resources.py build/bigbrain build/resource-seed \
  /path/to/verified/blink /path/to/new-report.json --sha "$(git rev-parse HEAD)" --sustained
BIGBRAIN_VECTOR_INDEX=off build/resource-seed --learning "$PWD/build/bigbrain"
```

The runner creates disposable databases on the guest's `/tmp` filesystem. Each sustained series stops after 96 measured reads or the first observed daemon RSS high-water mark at or above 4 GiB.
