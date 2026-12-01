"""Verify frozen graph equivalence and continue the same sequential assignments."""

import argparse
import json
import subprocess
from pathlib import Path

from behavior_cases import FROZEN, ONLINE, TASKS
from behavior_pilot import (
    ARMS,
    ASYNC_STOP,
    action,
    ledger_line,
    online_observation,
    seed,
    summarize,
    verify_freeze,
)
from qualified_loop import Session, load, save
from transfer_actor import encoded, sha


def rows(root, name):
    path = root / (name + ".jsonl")
    return (
        [json.loads(line) for line in path.read_text().splitlines()]
        if path.exists()
        else []
    )


def digest(filename):
    return sha(filename.read_bytes())


def snapshot(binary, database):
    return json.loads(
        subprocess.check_output(
            [binary, "--behavior-snapshot", database],
            text=True,
            timeout=20,
        )
    )


def audit_frozen(root, binary):
    output = root / "corpus_audit.json"
    if output.exists():
        return load(output)
    assert not any(item["mode"] == "online" for item in rows(root, "ledger"))
    initial = load(root / "seed.json")
    audit = {}
    for arm in ARMS:
        closed = root / "graphs" / "frozen" / arm / "db/memory.lbug"
        copy = root / "graphs" / "online" / arm / "db/memory.lbug"
        assert digest(copy) == initial[arm]["corpus_sha256"], (
            f"{arm} starting image changed"
        )
        baseline = snapshot(binary, copy)
        observed = snapshot(binary, closed)
        assert baseline == observed, f"{arm} logical rows diverged"
        audit[arm] = {
            "frozen_image_sha256": digest(closed),
            "initial_image_sha256": digest(copy),
            "physical_bytes_identical": digest(closed) == digest(copy),
            "logical_rows_identical": True,
            "logical_sha256": sha(encoded(baseline)),
            "tables": baseline,
        }
    save(output, audit)
    return audit


class PilotSession(Session):
    def start(self, task, goal, facts, origins):
        return super().start(task, goal, facts, origins, key=task + "-start")


def finish_scored_update(root, sessions, row):
    task, arm = row["task"], row["arm"]
    directory = root / "actions" / "online" / task / arm
    if (directory / "update.json").exists():
        update = load(directory / "update.json")
    else:
        label = "online-" + task
        # Recovery before an update begins is safe. For a partial write, retain
        # its artifacts for receipt inspection instead of invoking synthesis twice.
        assert not any(sessions[arm].dir.glob(label + "-*.request.json"))
        assert not (directory / "online-synthesis").exists()
        answer = load(directory / "actor/response.json")
        update = online_observation(
            sessions[arm], arm, task, TASKS[task], row, answer, directory
        )
    ledger_line(
        root / "updates.jsonl", {"mode": "online", "arm": arm, "task": task, **update}
    )


def execute_mode(root, binary, mode, order, blocker):
    schedule = [
        (task, arm)
        for index, task in enumerate(order)
        for arm in ARMS[index % len(ARMS) :] + ARMS[: index % len(ARMS)]
    ]
    recorded = [r for r in rows(root, "ledger") if r["mode"] == mode]
    assert [(r["task"], r["arm"]) for r in recorded] == schedule[: len(recorded)]
    sessions = {
        arm: PilotSession(root / "graphs" / mode / arm, "work", binary, project="pilot")
        for arm in ARMS
    }
    failed = []
    try:
        if mode == "online":
            scored = [r for r in recorded if r["status"] == "scored"]
            updates = rows(root, "updates")
            assert [(r["task"], r["arm"]) for r in updates] == [
                (r["task"], r["arm"]) for r in scored[: len(updates)]
            ]
            assert len(scored) - len(updates) in (0, 1)
            if len(scored) > len(updates):
                last = scored[-1]
                finish_scored_update(root, sessions, last)
                print(
                    "Continued already scored update:",
                    last["task"],
                    last["arm"],
                    flush=True,
                )
        for task, arm in schedule[len(recorded) :]:
            spec = TASKS[task]
            if blocker:
                ledger_line(
                    root / "ledger.jsonl",
                    {
                        "mode": mode,
                        "task": task,
                        "arm": arm,
                        "family": spec["family"],
                        "variant": spec["variant"],
                        "eligible": spec["variant"] == "primary",
                        "complete": False,
                        "status": "blocked",
                        "recurrence": None,
                        "blocker": blocker,
                    },
                )
                continue
            row = action(sessions[arm], root, mode, arm, task)
            print(mode, task, arm, row["status"], row["complete"], flush=True)
            actor = row["actor"]
            if actor["status"] != "delivered" and not actor["usage"]:
                failed.append((task, actor.get("error")))
                failures = failed[-ASYNC_STOP:]
                if (
                    len(failures) == ASYNC_STOP
                    and len({x[0] for x in failures}) > 1
                    and len({x[1] for x in failures}) == 1
                ):
                    blocker = failures[0][1]
            else:
                failed.clear()
    finally:
        for session in sessions.values():
            session.call("shutdown")
    return blocker


def continue_pilot(root, binary, snapshot_binary):
    partition = verify_freeze()
    if not (root / "seed.json").exists():
        seed(root, binary)
    expected = {
        "partitions_sha256": partition,
        "binary_sha256": digest(binary),
        "action_slots": 80,
    }
    manifest = root / "manifest.json"
    if manifest.exists():
        assert load(manifest) == expected
    else:
        save(manifest, expected)
    frozen = [r for r in rows(root, "ledger") if r["mode"] == "frozen"]
    blocker = next((r["blocker"] for r in frozen if "blocker" in r), None)
    if len(frozen) < 40:
        blocker = execute_mode(root, binary, "frozen", FROZEN, blocker)
    complete = [r for r in rows(root, "ledger") if r["mode"] == "frozen"]
    assert len(complete) == 40 and len({(r["task"], r["arm"]) for r in complete}) == 40
    evidence = audit_frozen(root, snapshot_binary)
    print(
        "Frozen corpus comparison:",
        {arm: check["logical_rows_identical"] for arm, check in evidence.items()},
        flush=True,
    )
    execute_mode(root, binary, "online", ONLINE, blocker)
    save(root / "summary.json", summarize(root))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("root", type=Path)
    parser.add_argument("binary", type=Path)
    parser.add_argument("snapshot_binary", type=Path)
    args = parser.parse_args()
    continue_pilot(
        args.root.resolve(), args.binary.resolve(), args.snapshot_binary.resolve()
    )
