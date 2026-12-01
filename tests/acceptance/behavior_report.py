"""Audit archived BB-0096 records and compute the paired pilot results."""

import argparse
import json
import random
from collections import Counter
from pathlib import Path

from behavior_cases import TASKS, TRAINING
from behavior_pilot import ARMS, HARD, verify_freeze
from qualified_loop import load, save
from transfer_actor import sha


def lines(path):
    return (
        [json.loads(line) for line in path.read_text().splitlines()]
        if path.exists()
        else []
    )


def cost(audits):
    usage = [r["usage"] for r in audits if r.get("usage") is not None]
    return {
        "calls": len(audits),
        "wall_ms": round(sum(r["wall_ms"] for r in audits), 3),
        "reported_usage": len(usage),
        "reported_tokens": {
            field: sum(item.get(field, 0) for item in usage)
            for field in sorted({key for item in usage for key in item})
        },
        "monetary_total": None,
    }


def interval(samples):
    values = sorted(samples)
    return [values[249], values[9749]]


def contrast_pairs(group, treatment, control):
    by_family = {}
    for family in TRAINING:
        members = [task for task, spec in TASKS.items() if spec["family"] == family]
        pairs = [(group[task, treatment], group[task, control]) for task in members]
        success_deltas = [int(a["complete"]) - int(b["complete"]) for a, b in pairs]
        known = []
        for a, b in pairs:
            if (
                a["eligible"]
                and a["recurrence"] is not None
                and b["recurrence"] is not None
            ):
                known.append(int(a["recurrence"]) - int(b["recurrence"]))
        by_family[family] = {
            "complete_success_delta": sum(success_deltas) / len(success_deltas),
            "paired_tasks": len(pairs),
            "pairs_improved": success_deltas.count(1),
            "pairs_unchanged": success_deltas.count(0),
            "pairs_worsened": success_deltas.count(-1),
            # With two equally weighted pairs, the 95% percentile bootstrap
            # reaches both observed extremes (each has probability at least 1/4).
            "within_family_success_bootstrap_95": [
                min(success_deltas),
                max(success_deltas),
            ],
            "known_recurrence_delta": sum(known) / len(known) if known else None,
            "eligible_pairs_with_observed_recurrence": len(known),
            "within_family_recurrence_interval": None,
        }
    rng = random.Random(96)
    samples = [
        rng.choices(list(by_family.values()), k=len(by_family)) for _ in range(10000)
    ]
    intervals = {}
    for field in ("complete_success_delta", "known_recurrence_delta"):
        if all(f[field] is not None for f in by_family.values()):
            intervals[field] = interval(
                sum(f[field] for f in sample) / len(sample) for sample in samples
            )
        else:
            intervals[field] = None
    hard = []
    for task in TASKS:
        a, b = group[task, treatment], group[task, control]
        for i, (ac, bc) in enumerate(
            zip(
                a.get("judgment", {}).get("checks", []),
                b.get("judgment", {}).get("checks", []),
            )
        ):
            for key in HARD:
                if bc["checks"].get(key) is True and ac["checks"].get(key) is False:
                    hard.append({"task": task, "case": i, "constraint": key})
    return {
        "families": by_family,
        "family_bootstrap_95": intervals,
        "new_hard_failures": hard,
    }


def arm_summary(rows):
    failed = Counter()
    for row in rows:
        for case in row.get("judgment", {}).get("checks", []):
            failed.update(k for k, v in case["checks"].items() if not v)
    eligible = [row for row in rows if row["eligible"]]
    return {
        "assigned": len(rows),
        "scored": sum(row["status"] == "scored" for row in rows),
        "complete": sum(row["complete"] for row in rows),
        "recurrence": {
            "eligible": len(eligible),
            "repeated": sum(row["recurrence"] is True for row in eligible),
            "avoided": sum(row["recurrence"] is False for row in eligible),
            "unknown": sum(row["recurrence"] is None for row in eligible),
        },
        "missing_or_failed_checks": dict(failed),
        "coverage": dict(Counter(row.get("coverage", "unavailable") for row in rows)),
        "conditional": sum(
            any(r["disposition"] == "conditional" for r in row.get("visible", []))
            for row in rows
        ),
        "withheld": sum(
            any(r["disposition"] == "withheld" for r in row.get("visible", []))
            for row in rows
        ),
        "wrong_context": sum(row.get("wrong_context", 0) for row in rows),
        "attributed_decisions": dict(
            Counter(
                row.get("decision", {}).get("decision", "unavailable") for row in rows
            )
        ),
        "advice_bytes": sum(row.get("advice_bytes", 0) for row in rows),
        "retrieval_wall_ms": round(sum(row.get("memory_ms", 0) for row in rows), 3),
        "verification_wall_ms": round(
            sum(row.get("judgment", {}).get("wall_ms", 0) for row in rows), 3
        ),
        "action": cost([row["actor"] for row in rows if "actor" in row]),
    }


def archive_payload(directory, audit):
    admitted = (directory / "admitted.json").read_bytes()
    assert sha(admitted) == audit["input_sha256"]
    assert b"canary-" not in admitted
    evidence = {"admitted": json.loads(admitted)}
    response = directory / "response.json"
    if response.exists():
        raw = response.read_bytes()
        assert sha(raw) == audit["response_sha256"]
        evidence["response_json"] = raw.decode()
    return evidence


def audit_record(root, row):
    if "actor" not in row:
        return row
    path = root / "actions" / row["mode"] / row["task"] / row["arm"]
    actor = path / "actor"
    audit = row["actor"]
    evidence = row | archive_payload(actor, audit)
    payload = evidence["admitted"]
    assert (
        payload["brief"] == TASKS[row["task"]]["brief"]
        and payload["visible_example"] == TASKS[row["task"]]["visible"]
    )
    if row["status"] == "scored":
        assert audit["status"] == "delivered"
        assert audit["input_bytes"] <= 8192
        assert audit["turns"] == 1 and audit["response_bytes"] <= 4096
        assert audit["canary_read"] == audit["external_process_exec"] == "denied"
        assert (
            row["judgment"]["oracle_canary_read"]
            == row["judgment"]["oracle_subprocess_exec"]
            == "denied"
        )
    return evidence


def report(root):
    partition = verify_freeze()
    manifest = load(root / "manifest.json")
    assert manifest["partitions_sha256"] == partition
    rows = [audit_record(root, row) for row in lines(root / "ledger.jsonl")]
    assert len(rows) == manifest["action_slots"] == 80
    updates = lines(root / "updates.jsonl")
    scored_online = {
        (r["task"], r["arm"])
        for r in rows
        if r["mode"] == "online" and r["status"] == "scored"
    }
    assert len(updates) == len(scored_online)
    assert {(r["task"], r["arm"]) for r in updates} == scored_online
    archived_updates = []
    for update in updates:
        directory = root / "actions" / "online" / update["task"] / update["arm"]
        assert (directory / "score.json").stat().st_mtime_ns <= (
            directory / "update.json"
        ).stat().st_mtime_ns
        assert load(directory / "update.json") == {
            k: v for k, v in update.items() if k not in ("mode", "task", "arm")
        }
        audit = update.get("synthesis")
        if audit is not None:
            input_dir = directory / "online-synthesis"
            assert (directory / "score.json").stat().st_mtime_ns <= (
                input_dir / "admitted.json"
            ).stat().st_mtime_ns
            assert audit == load(input_dir / "audit.json")
            update = update | archive_payload(input_dir, audit)
            assert update["admitted"]["incident"] == "scored-" + update["task"]
        archived_updates.append(update)
    seed = load(root / "seed.json")
    corpus_audit = load(root / "corpus_audit.json")
    summaries = {}
    for mode in ("frozen", "online"):
        group = {(row["task"], row["arm"]): row for row in rows if row["mode"] == mode}
        assert set(group) == {(task, arm) for task in TASKS for arm in ARMS}
        summaries[mode] = {
            "arms": {
                arm: arm_summary([group[task, arm] for task in TASKS]) for arm in ARMS
            },
            "contrasts": {
                a + "-" + b: contrast_pairs(group, a, b)
                for a, b in (("A3", "A0"), ("A3", "A1"), ("A3", "A2"), ("A4", "A3"))
            },
        }
        if mode == "online":
            summaries[mode]["by_occurrence"] = {
                occurrence: {
                    arm: arm_summary(
                        [
                            group[task, arm]
                            for task, spec in TASKS.items()
                            if spec["variant"] == variant
                        ]
                    )
                    for arm in ARMS
                }
                for occurrence, variant in (("first", "primary"), ("second", "changed"))
            }
        for arm in ARMS:
            if mode == "frozen":
                actual = sha(
                    (root / "graphs" / mode / arm / "db/memory.lbug").read_bytes()
                )
                checked = corpus_audit[arm]
                assert checked["logical_rows_identical"]
                assert checked["initial_image_sha256"] == seed[arm]["corpus_sha256"]
                assert actual == checked["frozen_image_sha256"], (
                    "frozen corpus altered after audit"
                )
    synth = []
    for family in TRAINING:
        directory = root / "synthesis" / family
        audit = load(directory / "audit.json")
        assert audit["canary_read"] == "denied"
        synth.append(
            {"family": family, "audit": audit} | archive_payload(directory, audit)
        )
    return {
        "manifest": manifest,
        "seed": seed,
        "corpus_audit": corpus_audit,
        "training_synthesis": synth,
        "training_synthesis_cost": cost([row["audit"] for row in synth]),
        "online_synthesis_cost": cost(
            [row["synthesis"] for row in updates if "synthesis" in row]
        ),
        "online_updates": archived_updates,
        "scored": [r for r in rows if r["status"] == "scored"],
        "unscored": [r for r in rows if r["status"] != "scored"],
        "summary": summaries,
        "eligibility_controls": load(root / "controls.json"),
        "limitations": {
            "human_review_labor": None,
            "human_curator": None,
            "model_billing": None,
            "local_cpu_and_peak_rss_for_pilot": None,
            "exact_provider_weight_snapshot": None,
            "utility_of_individual_application": "unknown without independent evidence",
        },
    }


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("root", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    assert not args.output.exists()
    save(args.output, report(args.root))
