"""Measure native advice under a verified Linux 2-vCPU/8-GiB profile."""

import argparse
import hashlib
import json
import math
import os
from pathlib import Path
import platform
import resource
import signal
import subprocess
import sys
import tempfile
import time
from types import SimpleNamespace

from explorer_learning import viewer

SCOPE = "project:A"
GOALS = (
    "Verify the external resource in the relocated package after installation",
    "Check installed output for the external resource in the relocated package",
    "Bundle and verify the external resource in a relocated package",
)
BUDGET = 8192
HOOK_HEADING = "BigBrain task advice\n"
COLD = 6
WARM = 24


def command(*args):
    return subprocess.check_output(args, text=True, timeout=15).strip()


def field(path, name):
    with path.open() as source:
        return next(line.split()[1:] for line in source if line.startswith(name + ":"))


def environment(root):
    cpus = len(os.sched_getaffinity(0))
    memory_kib = int(field(Path("/proc/meminfo"), "MemTotal")[0])
    if cpus != 2 or not 7.5 * 1024**2 <= memory_kib <= 8 * 1024**2:
        raise RuntimeError(
            f"Expected 2 schedulable CPUs and an 8 GiB guest, got {cpus}/{memory_kib} KiB"
        )
    cgroup = Path("/sys/fs/cgroup")
    if (cgroup / "cpu.max").exists():
        quota, period = (cgroup / "cpu.max").read_text().split()
        assert quota == "max" or int(quota) >= 2 * int(period)
        limit = (cgroup / "memory.max").read_text().strip()
        assert limit == "max" or int(limit) == 8 * 1024**3
    assert not Path("/dev/dri/renderD128").exists(), "GPU render device present"
    return {
        "system": platform.uname()._asdict(),
        "os_release": Path("/etc/os-release").read_text(),
        "schedulable_cpus": cpus,
        "mem_total_kib": memory_kib,
        "swap_total_kib": int(field(Path("/proc/meminfo"), "SwapTotal")[0]),
        "disk": command("findmnt", "-no", "SOURCE,FSTYPE", "-T", str(root)),
        "devices": command("lsblk", "-ndo", "NAME,SIZE,ROTA,MODEL"),
        "go": command("go", "version"),
        "glibc": command("getconf", "GNU_LIBC_VERSION"),
        "clock_ticks_per_s": os.sysconf("SC_CLK_TCK"),
    }


def snapshot(pid):
    directory = Path("/proc") / str(pid)
    counters = (directory / "stat").read_text().rsplit(")", 1)[1].split()
    return {
        "cpu_ms": (int(counters[11]) + int(counters[12]))
        * 1000
        / os.sysconf("SC_CLK_TCK"),
        "rss_kib": int(field(directory / "status", "VmRSS")[0]),
        "rss_anon_kib": int(field(directory / "status", "RssAnon")[0]),
        "peak_rss_kib": int(field(directory / "status", "VmHWM")[0]),
    }


def elapsed_ms(start):
    return round((time.monotonic_ns() - start) / 1e6, 3)


def cpu():
    value = resource.getrusage(resource.RUSAGE_CHILDREN)
    return (value.ru_utime + value.ru_stime) * 1000


def percentile(values, rank):
    return sorted(values)[math.ceil(len(values) * rank) - 1]


def summarize(samples):
    times = [row["wall_ms"] for row in samples]
    peaks = [row["peak_rss_kib"] for row in samples]
    return {
        "n": len(samples),
        "p50_ms": percentile(times, 0.50),
        "p95_ms": percentile(times, 0.95),
        "max_ms": max(times),
        "peak_rss_kib": max(peaks),
        "max_bytes": max(row["bytes"] for row in samples),
        "samples": samples,
    }


def task(index, mode="external", budget=BUDGET):
    facts = {"target.os": "linux"}
    if mode is not None:
        facts["deployment.mode"] = mode
    return {
        "scope": SCOPE,
        "include_global": False,
        "task_id": f"resource-{index}",
        "goal": GOALS[index % len(GOALS)],
        "context": facts,
        "context_origins": {
            name: {"origin": "user_statement", "source": "Release brief"}
            for name in facts
        },
        "max_content_bytes": budget,
        "max_items": 5,
    }


class Study:
    def __init__(self, args, root):
        self.binary = args.binary.resolve()
        self.seeder = args.seeder.resolve()
        self.model = args.model.resolve()
        self.dir = root / "workspace"
        self.dir.mkdir()
        self.db = root / "database"
        self.taskfile = root / "task.json"
        self.env = os.environ | {
            "XDG_CONFIG_HOME": str(root / "config"),
            "XDG_DATA_HOME": str(root / "data"),
            "BIGBRAIN_CODEX_STATE": str(root / "state"),
            "BIGBRAIN_VECTOR_MIN_COSINE": "",
            "BIGBRAIN_EMBEDDINGS": str(root / "absent-model"),
            "BIGBRAIN_VECTOR_INDEX": "off",
        }
        for name in ("GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE"):
            self.env.pop(name, None)
        self.session = SimpleNamespace(
            binary=self.binary, db=self.db, dir=self.dir, name="resources", env=self.env
        )
        self.call("project", "init", "A")

    def run(self, *args, data=None, timeout=30):
        return subprocess.run(
            [self.binary, "--db", self.db, *args],
            input=data,
            env=self.env,
            cwd=self.dir,
            capture_output=True,
            text=True,
            check=True,
            timeout=timeout,
        ).stdout

    def call(self, *args):
        return json.loads(self.run("--json", *args))["result"]

    def shutdown(self):
        self.call("shutdown")
        assert not self.call("status")["running"]

    def select_model(self, available, vector=True):
        assert not self.call("status")["running"]
        self.env["BIGBRAIN_EMBEDDINGS"] = str(
            self.model if available else self.dir / "absent"
        )
        self.env["BIGBRAIN_VECTOR_INDEX"] = "on" if vector else "off"

    def seed(self, first, count, heads):
        self.select_model(False, False)
        self.call("query", "--project", "A", "--id", "preflight")
        subprocess.run(
            [
                self.seeder,
                "--advice-resource-seed",
                self.binary,
                self.dir,
                self.db,
                str(first),
                str(count),
                str(heads),
            ],
            cwd=self.dir,
            env=self.env,
            check=True,
            timeout=1500,
        )
        self.meta = json.loads((self.dir / "seed.json").read_text())

    def advice(self, request):
        self.taskfile.write_text(json.dumps(request))
        return self.call("advise", "--project", "A", "--task", self.taskfile)

    def check_packet(self, packet, request, expected):
        size = len(packet["content"].encode("utf-8"))
        assert (
            size == packet["content_bytes"] <= request["max_content_bytes"]
            and len(packet["items"]) <= 5
        )
        direct = [row for row in packet["items"] if row["disposition"] == "recommended"]
        if expected:
            assert [
                (row["scope"], row["knowledge_id"], row["revision"]) for row in direct
            ] == [(SCOPE, self.meta["family"], 1)], packet
        else:
            assert not direct, packet
        assert "could be ignored pending review" not in packet["content"]
        return size

    def series(self, n, *, cold=False, rebuild=False, missing=False, stop_at_kib=None):
        rows = []
        cache = self.db / "memory.lbug.vectors"
        pid = None
        if not cold:
            pid = self.call("status")["pid"]
        for iteration in range(n):
            if cold:
                self.shutdown()
            if rebuild and cache.exists():
                cache.rename(cache.with_name(f"stashed-vectors-{iteration}"))
            before = snapshot(pid)["cpu_ms"] if not cold else 0
            request = task(iteration)
            child_before = cpu()
            start = time.monotonic_ns()
            packet = self.advice(request)
            wall, cli_cpu = elapsed_ms(start), cpu() - child_before
            if cold:
                pid = self.call("status")["pid"]
            stats = snapshot(pid)
            assert ("RETRIEVAL_FALLBACK" in packet["reasons"]) == missing, packet
            size = self.check_packet(packet, request, True)
            rows.append(
                {
                    "wall_ms": wall,
                    "daemon_cpu_ms": stats["cpu_ms"] - before,
                    "rss_kib": stats["rss_kib"],
                    "rss_anon_kib": stats["rss_anon_kib"],
                    "peak_rss_kib": stats["peak_rss_kib"],
                    "cli_cpu_ms": round(cli_cpu, 3),
                    "bytes": size,
                    "coverage": packet["coverage_state"],
                    "reasons": packet["reasons"],
                    "fingerprint": packet["context_fingerprint"],
                    "cache_bytes": cache.stat().st_size if cache.exists() else 0,
                }
            )
            if stop_at_kib is not None and stats["peak_rss_kib"] >= stop_at_kib:
                break
        return summarize(rows)

    def hook(self, request):
        prompt = "BigBrain task\n" + json.dumps(request)
        event = json.dumps(
            {
                "cwd": str(self.dir),
                "session_id": self.session.name,
                "hook_event_name": "UserPromptSubmit",
                "turn_id": request["task_id"],
                "prompt": prompt,
            }
        )
        start = time.monotonic_ns()
        response = json.loads(self.run("plugin", "hook", data=event, timeout=3))
        duration = elapsed_ms(start)
        assert duration < 2000, duration
        return duration, response.get("hookSpecificOutput", {}).get(
            "additionalContext", ""
        )

    def degraded(self):
        # Known scoped checks in the absent-model process. This also observes the
        # difference between exhausted selection and a complete small search.
        result = {}
        for label, mode in (("missing_fact", None), ("incompatible", "unrelated")):
            request = task(0, mode, 8192)
            packet = self.advice(request)
            self.check_packet(packet, request, False)
            dispositions = sorted({row["disposition"] for row in packet["items"]})
            expected = "conditional" if mode is None else "withheld"
            assert expected in dispositions, packet
            result[label] = dict(
                coverage=packet["coverage_state"],
                reasons=packet["reasons"],
                dispositions=dispositions,
            )
        if self.meta["qualified_heads"] > 128:
            assert "CANDIDATE_BUDGET_EXHAUSTED" in result["incompatible"]["reasons"]
        with viewer(self.session, self.dir) as (_, api):
            assert api("policy", {"setting": "task_intent", "enabled": True})["policy"][
                "task_intent"
            ]
        for limit in (8192, 760):
            request = task(limit, budget=limit)
            wall, text = self.hook(request)
            manual = self.advice(
                dict(request, max_content_bytes=limit - len(HOOK_HEADING) - 65)
            )
            assert (
                text
                == HOOK_HEADING
                + manual["context_fingerprint"]
                + "\n"
                + manual["content"]
            )
            assert "RETRIEVAL_FALLBACK" in text and len(text.encode()) <= limit
            result[f"fallback_{limit}"] = {"wall_ms": wall, "bytes": len(text.encode())}
        pid = self.call("status")["pid"]
        os.kill(pid, signal.SIGSTOP)
        try:
            stalled = self.hook(task(11))
            assert stalled[1] == ""
        finally:
            os.kill(pid, signal.SIGCONT)
        resumed = self.hook(task(11))
        assert resumed[1]
        self.shutdown()
        stopped = self.hook(task(12))
        assert stopped[1] == "" and not self.call("status")["running"]
        self.check_packet(self.advice(task(12)), task(12), True)
        result["cancel_then_retry_ms"] = [stalled[0], resumed[0]]
        result["stopped_daemon_ms"] = stopped[0]
        return result

    def foreground_during_producer(self):
        request = task(91)
        start = time.monotonic_ns()
        bundle = self.call(
            "learning",
            "prepare",
            "--project",
            "A",
            "--experience",
            self.meta["episode"],
        )
        preparation_ms = elapsed_ms(start)
        assert not bundle["truncated"] and bundle["source_snapshot"]
        # A deterministic stand-in holds the material outside the daemon for
        # a fixed think time. Keep it off the measured foreground path.
        source = "import json,sys,time; b=json.load(sys.stdin); print('ready',flush=True); time.sleep(2.5); print(b['source_snapshot'])"
        start = time.monotonic_ns()
        with subprocess.Popen(
            [sys.executable, "-c", source],
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            text=True,
        ) as producer:
            json.dump(bundle, producer.stdin)
            producer.stdin.close()
            assert producer.stdout.readline() == "ready\n"
            foreground_start = time.monotonic_ns()
            self.check_packet(self.advice(request), request, True)
            foreground_ms = elapsed_ms(foreground_start)
            assert producer.poll() is None, (
                "foreground read did not complete while producer was pending"
            )
            assert producer.stdout.readline().strip() == bundle["source_snapshot"]
            assert producer.wait(timeout=4) == 0
        return {
            "bundle_preparation_ms": preparation_ms,
            "foreground_advice_ms": foreground_ms,
            "stand_in_wall_ms": elapsed_ms(start),
            "synthesis_model": None,
            "source_snapshot": bundle["source_snapshot"],
        }

    def verify_stale_after_rebuild(self):
        request = task(31)
        self.select_model(True)
        self.check_packet(self.advice(request), request, True)
        self.call(
            "invalidate",
            "--project",
            "A",
            "--id",
            self.meta["evidence"],
            "--key",
            "retire-benchmark-proof",
            "--reason",
            "The source was superseded",
            "--source",
            "BB-0095 coherence check",
        )
        observed = []
        for name in (
            "same_daemon_and_cache",
            "after_restart_with_cache",
            "after_restart_with_missing_model",
        ):
            packet = self.advice(request)
            self.check_packet(packet, request, False)
            assert "EVIDENCE_STALE" in packet["content"], packet
            observed.append(
                {
                    "state": name,
                    "coverage": packet["coverage_state"],
                    "fingerprint": packet["context_fingerprint"],
                }
            )
            self.shutdown()
            if name == "after_restart_with_cache":
                self.select_model(False)
        # The same model must produce the same packet across restart. A
        # different encoder may reorder lower-ranked, ineligible candidates.
        assert observed[0]["fingerprint"] == observed[1]["fingerprint"], observed
        return observed

    def measure(self, first, count, heads):
        self.session.name = f"resources-{count}"
        self.seed(first, count, heads)
        print(f"Seeded {count} raw memories and {heads} qualified heads", flush=True)
        self.select_model(True)
        runs = {"process_cold_rebuild": self.series(COLD, cold=True, rebuild=True)}
        runs["process_cold_cache_on_disk"] = self.series(COLD, cold=True)
        runs["warm_reuse"] = self.series(WARM)
        foreground = self.foreground_during_producer()
        active_model = self.call("model", "status", "--project", "A")["active"]
        assert active_model["ready"], active_model
        self.shutdown()
        self.select_model(False)
        runs["absent_model_process_cold"] = self.series(COLD, cold=True, missing=True)
        runs["absent_model_warm"] = self.series(WARM, missing=True)
        degraded = self.degraded()
        self.shutdown()
        return {
            "raw_memories": count,
            "qualified_heads": heads,
            "scope": SCOPE,
            "seed": self.meta,
            "runs": runs,
            "degraded": degraded,
            "model": active_model,
            "external_producer_control": foreground,
            "database_bytes": (self.db / "memory.lbug").stat().st_size,
        }

    def sustained(self, missing=False):
        self.select_model(not missing)
        self.check_packet(self.advice(task(0)), task(0), True)
        limit = 4 * 1024**2
        result = self.series(96, missing=missing, stop_at_kib=limit)
        result["planning_limit_kib"] = limit
        result["planning_limit_reached"] = result["peak_rss_kib"] >= limit
        self.shutdown()
        return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("seeder", type=Path)
    parser.add_argument("model", type=Path)
    parser.add_argument("report", type=Path)
    parser.add_argument("--sha", required=True)
    parser.add_argument("--sustained", action="store_true")
    args = parser.parse_args()
    assert not args.report.exists()
    assert platform.system() == "Linux"
    with tempfile.TemporaryDirectory(
        prefix="advice-resources-", dir="/tmp"
    ) as directory:
        root = Path(directory)
        study = Study(args, root)
        try:
            report = {
                "base_sha": args.sha,
                "env": environment(root),
                "encoder": {},
                "measurements": [],
            }
            for name in ("config.json", "tokenizer.json", "model.safetensors"):
                with (args.model / name).open("rb") as f:
                    report["encoder"][name] = hashlib.file_digest(
                        f, "sha256"
                    ).hexdigest()
            for first, count, heads in ((0, 1000, 16), (1000, 10000, 140)):
                row = study.measure(first, count, heads)
                report["measurements"].append(row)
                args.report.write_text(
                    json.dumps(report, ensure_ascii=False, indent=2) + "\n"
                )
                if args.sustained:
                    row["sustained_blink"] = study.sustained()
                    row["sustained_absent"] = study.sustained(missing=True)
                if count == 10000:
                    report["cache_coherence"] = study.verify_stale_after_rebuild()
                args.report.write_text(
                    json.dumps(report, ensure_ascii=False, indent=2) + "\n"
                )
                print(
                    {name: values["p95_ms"] for name, values in row["runs"].items()},
                    flush=True,
                )
        finally:
            study.shutdown()


if __name__ == "__main__":
    main()
