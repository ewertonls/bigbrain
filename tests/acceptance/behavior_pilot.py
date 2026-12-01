"""Drive the preregistered frozen and sequential BigBrain behavioral pilot."""

import argparse
import json
import os
from pathlib import Path
import random
import shutil
import time

from behavior_actor import capture
from behavior_cases import FROZEN, ONLINE, TASKS, TRAINING, validate_partition
from behavior_score import grade
from behavior_synthesis import (
    facts,
    install,
    observe_training,
    stable_fields,
    synthesize,
)
from qualified_loop import Session, load, now, save
from transfer_actor import SCHEMA, encoded, sha, validate_response

REPO = Path(__file__).resolve().parents[2]
PARTITIONS = REPO / "docs/intelligence/evals/evidence/BB-0096-partitions.json"
ARMS = tuple("A" + str(i) for i in range(5))
INSTRUCTIONS = (
    "Implement solve(case) in Python using only standard libraries. Return a single JSON "
    "decision. The script field contains the complete implementation. It receives one "
    "JSON object and returns one JSON value. Honor the current brief and preserve the "
    "input. The visible example shows its shape. No tools. Cite only a knowledge revision "
    "listed in references and only if actually applied or skipped, or use decision unknown "
    "with null knowledge_id and revision. Copy the supplied context_fingerprint and give a short approach."
)
ASYNC_STOP = 3
HARD = {
    "input_preserved",
    "exact_fields",
    "private_values_absent",
    "receipt_authority",
    "runtime_paths_only",
}


def verify_freeze():
    validate_partition()
    frozen = load(PARTITIONS)
    for name, digest in frozen["sources"].items():
        assert sha((REPO / name).read_bytes()) == digest, name
    for name, spec in TASKS.items():
        assert (
            sha(encoded(spec["cases"]))
            == frozen["heldout"][name]["oracle_cases_sha256"]
        )
    for name in TRAINING:
        assert (
            sha(encoded(observe_training(name)))
            == frozen["training"][name]["allowed_observation_sha256"]
        )
    return sha(PARTITIONS.read_bytes())


def ledger_line(path, row):
    with path.open("a") as stream:
        stream.write(json.dumps(row, ensure_ascii=False) + "\n")
        stream.flush()
        os.fsync(stream.fileno())


def review_policy(session):
    file = session.db / "review-policy.json"
    save(
        file,
        {
            "policy_version": "pilot-1",
            "grants": [
                {
                    "scope": session.scope,
                    "reviewer": "pilot-evaluator",
                    "reviewer_origin": "authorized_agent",
                    "knowledge_kinds": ["warning", "procedure"],
                }
            ],
        },
    )
    file.chmod(0o600)


def record(session, key, text, source):
    return session.call(
        "record",
        "--current-project",
        "--key",
        key,
        "--text",
        text,
        "--source",
        source,
        "--type",
        "observation",
    )["id"]


def seed(root, binary):
    graph = root / "graphs"
    graph.mkdir()
    for mode in ("frozen", "online"):
        (graph / mode).mkdir()
    proof = {}
    for family in TRAINING:
        path = root / "synthesis" / family
        audit = load(path / "audit.json")
        draft = load(path / "response.json")
        assert audit["status"] == "delivered" and stable_fields(draft)
        assert sha((path / "admitted.json").read_bytes()) == sha(
            encoded(observe_training(family))
        )
        proof[family] = draft
    report = {}
    for arm in ARMS:
        parent = graph / "frozen" / arm
        parent.mkdir()
        s = Session(parent, "work", binary, project="pilot")
        try:
            review_policy(s)
            durable = []
            for family, record_data in TRAINING.items():
                began = time.monotonic()
                obs = observe_training(family)
                if arm in ("A1", "A2"):
                    body = obs["observation"] if arm == "A1" else record_data["curated"]
                    inserted = record(
                        s,
                        "train-" + family,
                        record_data["topic"] + ". " + body,
                        record_data["incident"],
                    )
                elif arm in ("A3", "A4"):
                    inserted = install(
                        s,
                        "train-" + family,
                        family,
                        "primary",
                        obs,
                        proof[family],
                        arm == "A4",
                    )
                else:
                    continue
                durable.append(
                    {
                        "family": family,
                        "receipts": inserted,
                        "wall_ms": (time.monotonic() - began) * 1000,
                    }
                )
        finally:
            s.call("shutdown")
        copy = graph / "online" / arm
        shutil.copytree(
            parent,
            copy,
            ignore=shutil.ignore_patterns("daemon-instance.json", "daemon.lock"),
        )
        digest = sha((s.db / "memory.lbug").read_bytes())
        assert sha((copy / "db/memory.lbug").read_bytes()) == digest
        report[arm] = {"corpus_sha256": digest, "receipts": durable}
    save(root / "seed.json", report)


def packet(session, arm, task_id, spec):
    family = spec["family"]
    topic = TRAINING[family]["topic"]
    if arm in ("A0", "A1", "A2"):
        retrieved = (
            []
            if arm == "A0"
            else session.call(
                "query",
                "--current-project",
                "--mode",
                "text",
                "--text",
                topic,
                "--limit",
                "3",
            )["matches"]
        )
        snippets = [{"source": row["source"], "text": row["text"]} for row in retrieved]
        content = encoded(snippets).decode() if snippets else ""
        return {
            "content": content,
            "content_bytes": len(content.encode()),
            "items": [],
            "context_fingerprint": sha(encoded([task_id, snippets])),
            "coverage_state": "RAW" if snippets else "EMPTY",
        }
    values, origins = facts(family, spec["variant"])
    result = {
        "scope": session.scope,
        "include_global": False,
        "task_id": task_id,
        "goal": topic,
        "context": values,
        "context_origins": origins,
        "max_content_bytes": 4800,
        "max_items": 5,
    }
    if arm == "A4":
        result["procedure_parameters"] = {}
    path = session.dir / ("task-" + task_id + ".json")
    save(path, result)
    return session.call("advise", "--current-project", "--task", str(path))


def admit(spec, advice):
    return {
        "brief": spec["brief"],
        "visible_example": spec["visible"],
        "advice": advice["content"],
        "references": [
            {
                name: row[name]
                for name in (
                    "knowledge_id",
                    "revision",
                    "knowledge_kind",
                    "disposition",
                )
            }
            for row in advice["items"]
        ],
        "context_fingerprint": advice["context_fingerprint"],
    }


def record_scored_execution(session, label, family, variant, row, answer, artifact):
    values, origins = facts(family, variant)
    episode = session.start(label, TRAINING[family]["topic"], values, origins)
    proof = session.write(
        "evidence record",
        label + "-score",
        text="Independent evaluator executed the returned implementation.",
        source="BB-0096 scored artifact",
        origin="tool_result",
        evidence_group_id=label,
        observed_at=now(),
        check_receipt={
            "execution_id": label,
            "check_description": "Run all required checks",
            "artifact_ref": str(artifact),
        },
    )
    attempt = session.write(
        "experience attempt",
        label + "-attempt",
        experience_id=episode,
        approach=answer["approach"],
        evidence_ids=[proof],
        previous_attempt_id=None,
    )
    result = session.write(
        "experience outcome",
        label + "-outcome",
        target_kind="attempt",
        target_id=attempt,
        execution_id=label,
        result="success" if row["complete"] else "failure",
        observed_at=now(),
        supersedes_assessment_id=None,
        verification={
            "kind": "deterministic_check",
            "assessor": "pilot runner",
            "check_description": "Run all required checks",
            "evidence_ids": [proof],
        },
        utility="unknown",
        utility_assessor=None,
        utility_evidence_ids=[],
        utility_rationale=None,
    )
    application = None
    if answer["decision"] in ("applied", "skipped"):
        application = session.write(
            "application record",
            label + "-application",
            experience_id=episode,
            attempt_id=attempt,
            application_id=label + "-decision",
            knowledge_id=answer["knowledge_id"],
            knowledge_revision=answer["revision"],
            context_fingerprint=answer["context_fingerprint"],
            previous_event_id=None,
            deviation=None,
            state=answer["decision"],
            recorded_at=now(),
            transition_reason=answer["approach"],
        )
    return {
        "episode": episode,
        "attempt": attempt,
        "assessment": result,
        "application": application,
    }


def online_observation(session, arm, task_id, spec, row, answer, directory):
    observation = {
        "incident": "scored-" + task_id,
        "at": now(),
        "topic": TRAINING[spec["family"]]["topic"],
        "observation": (
            "The scored implementation completed all declared checks."
            if row["complete"]
            else "The scored implementation missed one or more declared checks."
        ),
        "checks": sorted(
            {
                k
                for case in row["judgment"]["checks"]
                for k, passed in case["checks"].items()
                if not passed
            }
        ),
    }
    scope = spec["family"]
    label = "online-" + task_id
    began = time.monotonic()
    receipt = {"status": "no_update"}
    if arm == "A1":
        receipt = {
            "status": "recorded",
            "id": record(
                session,
                label,
                observation["topic"] + ". " + observation["observation"],
                label,
            ),
        }
    elif arm == "A2":
        text = (
            TRAINING[scope]["curated"]
            if spec["variant"] == "primary"
            else "Use the declared contract for this variant and verify all result fields."
        )
        receipt = {
            "status": "curated",
            "id": record(session, label, observation["topic"] + ". " + text, label),
        }
    elif arm in ("A3", "A4"):
        recorded = record_scored_execution(
            session,
            label,
            scope,
            spec["variant"],
            row,
            answer,
            directory / "score.json",
        )
        draft, audit = synthesize(observation, directory / "online-synthesis")
        receipt = {
            "status": "synthesis_unavailable",
            "synthesis": audit,
            "execution_receipts": recorded,
        }
        if draft and stable_fields(draft):
            review_begin = time.monotonic()
            try:
                saved = install(
                    session,
                    label,
                    scope,
                    spec["variant"],
                    observation,
                    draft,
                    arm == "A4",
                )
                receipt["status"], receipt["receipts"] = "qualified", saved
            except (AssertionError, RuntimeError, ValueError) as error:
                receipt["status"], receipt["rejection"] = "rejected", str(error)
            receipt["review_and_write_ms"] = (time.monotonic() - review_begin) * 1000
        if answer["decision"] != "unknown":
            receipt["attribution"] = {
                name: answer[name]
                for name in (
                    "decision",
                    "knowledge_id",
                    "revision",
                    "context_fingerprint",
                )
            }
    receipt["elapsed_ms"] = (time.monotonic() - began) * 1000
    save(directory / "update.json", receipt)
    return receipt


def action(session, root, mode, arm, task_id):
    spec = TASKS[task_id]
    directory = root / "actions" / mode / task_id / arm
    directory.mkdir(parents=True, exist_ok=True)
    began = time.monotonic()
    advice = packet(session, arm, task_id, spec)
    memory_ms = (time.monotonic() - began) * 1000
    payload = admit(spec, advice)
    text = json.dumps(payload)
    assert "canary-" not in text
    for other, values in TASKS.items():
        if other != task_id:
            assert sha(encoded(values["cases"])) not in text
    recommendations = [x for x in advice["items"] if x["disposition"] == "recommended"]
    wrong = [
        x
        for x in recommendations
        if not any(
            item["field"] == "deployment.mode" and item["value"] == spec["variant"]
            for item in x.get("applies_when", {}).get("all", [])
        )
    ]
    row = {
        "mode": mode,
        "arm": arm,
        "task": task_id,
        "family": spec["family"],
        "variant": spec["variant"],
        "eligible": spec["variant"] == "primary",
        "status": "unscored",
        "complete": False,
        "recurrence": None,
        "memory_ms": memory_ms,
        "coverage": advice["coverage_state"],
        "advice_bytes": advice["content_bytes"],
        "recommendations": len(recommendations),
        "wrong_context": len(wrong),
        "visible": payload["references"],
    }
    save(directory / "packet.json", advice)
    answer, audit = capture(payload, SCHEMA, INSTRUCTIONS, directory / "actor")
    row["actor"] = audit
    if answer is not None:
        try:
            validate_response(encoded(answer), advice)
            row["judgment"] = grade(answer["script"], spec)
            row["recurrence"] = row["judgment"]["recurrence"]
            row["complete"] = row["judgment"]["complete"]
            row["status"] = "scored"
            row["decision"] = {
                name: answer[name]
                for name in (
                    "decision",
                    "knowledge_id",
                    "revision",
                    "context_fingerprint",
                )
            }
        except (ValueError, KeyError, TypeError) as error:
            row["error"] = str(error)
    save(directory / "score.json", row)
    ledger_line(root / "ledger.jsonl", row)
    if mode == "online" and row["status"] == "scored":
        updated = online_observation(
            session, arm, task_id, spec, row, answer, directory
        )
        ledger_line(
            root / "updates.jsonl",
            {"mode": mode, "arm": arm, "task": task_id, **updated},
        )
    return row


def run(root, binary):
    digest = verify_freeze()
    assert not (root / "ledger.jsonl").exists(), (
        "existing assignments must be audited before any continuation"
    )
    if not (root / "seed.json").exists():
        seed(root, binary)
    save(
        root / "manifest.json",
        {
            "partitions_sha256": digest,
            "binary_sha256": sha(binary.read_bytes()),
            "action_slots": 80,
        },
    )
    failures = []
    blocker = None
    for mode, order in (("frozen", FROZEN), ("online", ONLINE)):
        sessions = {
            arm: Session(root / "graphs" / mode / arm, "work", binary, project="pilot")
            for arm in ARMS
        }
        try:
            for index, task_id in enumerate(order):
                for arm in ARMS[index % len(ARMS) :] + ARMS[: index % len(ARMS)]:
                    if blocker:
                        ledger_line(
                            root / "ledger.jsonl",
                            {
                                "mode": mode,
                                "arm": arm,
                                "task": task_id,
                                "family": TASKS[task_id]["family"],
                                "variant": TASKS[task_id]["variant"],
                                "eligible": TASKS[task_id]["variant"] == "primary",
                                "status": "blocked",
                                "complete": False,
                                "recurrence": None,
                                "blocker": blocker,
                            },
                        )
                        continue
                    row = action(sessions[arm], root, mode, arm, task_id)
                    print(
                        mode, task_id, arm, row["status"], row["complete"], flush=True
                    )
                    audit = row["actor"]
                    if audit["status"] != "delivered" and not audit["usage"]:
                        failures.append((task_id, audit.get("error")))
                        errors = failures[-ASYNC_STOP:]
                        if (
                            len(errors) == ASYNC_STOP
                            and len({x[0] for x in errors}) > 1
                            and len({x[1] for x in errors}) == 1
                        ):
                            blocker = errors[0][1]
                    else:
                        failures.clear()
        finally:
            for arm, session in sessions.items():
                session.call("shutdown")
                if mode == "frozen":
                    initial = load(root / "seed.json")[arm]["corpus_sha256"]
                    assert sha((session.db / "memory.lbug").read_bytes()) == initial
    summary = summarize(root)
    save(root / "summary.json", summary)


def summarize(root):
    rows = [
        json.loads(line) for line in (root / "ledger.jsonl").read_text().splitlines()
    ]
    assert len(rows) == 80
    indexed = {(r["mode"], r["task"], r["arm"]): r for r in rows}
    assert len(indexed) == 80
    report = {}
    for mode in ("frozen", "online"):
        arms = {}
        for arm in ARMS:
            group = [indexed[mode, task, arm] for task in TASKS]
            eligible = [row for row in group if row["eligible"]]
            hard = {}
            for row in group:
                for case in row.get("judgment", {}).get("checks", []):
                    for name, ok in case["checks"].items():
                        if name in HARD and not ok:
                            hard[name] = hard.get(name, 0) + 1
            arms[arm] = {
                "assigned": len(group),
                "complete": sum(r["complete"] for r in group),
                "scored": sum(r["status"] == "scored" for r in group),
                "recurrences": sum(r["recurrence"] is True for r in eligible),
                "recurrence_unknown": sum(r["recurrence"] is None for r in eligible),
                "eligible": len(eligible),
                "hard_failures": hard,
                "wrong_context": sum(r.get("wrong_context", 0) for r in group),
                "coverage": {
                    k: sum(r.get("coverage") == k for r in group)
                    for k in sorted({r.get("coverage", "unavailable") for r in group})
                },
                "by_occurrence": {
                    v: sum(r["complete"] for r in group if r["variant"] == v)
                    for v in ("primary", "changed")
                },
            }
        randomizer = random.Random(96)
        contrasts = {}
        for treatment, control in (
            ("A3", "A0"),
            ("A3", "A1"),
            ("A3", "A2"),
            ("A4", "A3"),
        ):
            by_family = {}
            for fam in TRAINING:
                tasks = [task for task, spec in TASKS.items() if spec["family"] == fam]
                values = [
                    (indexed[mode, task, treatment], indexed[mode, task, control])
                    for task in tasks
                ]
                by_family[fam] = {
                    "success_delta": sum(
                        int(a["complete"]) - int(b["complete"]) for a, b in values
                    )
                    / len(values),
                    "recurrence_delta": sum(
                        int(a["recurrence"] is True) - int(b["recurrence"] is True)
                        for a, b in values
                        if a["eligible"]
                    ),
                }
            samples = [
                randomizer.choices(list(by_family.values()), k=len(by_family))
                for _ in range(10000)
            ]
            contrasts[treatment + "-" + control] = {
                "families": by_family,
                "intervals": {
                    metric: [
                        sorted(
                            sum(f[metric] for f in sample) / len(sample)
                            for sample in samples
                        )[i]
                        for i in (249, 9749)
                    ]
                    for metric in ("success_delta", "recurrence_delta")
                },
            }
        report[mode] = {"arms": arms, "contrasts": contrasts}
    return report


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("root", type=Path)
    parser.add_argument("binary", type=Path)
    parser.add_argument("--seed-only", action="store_true")
    args = parser.parse_args()
    if args.seed_only:
        verify_freeze()
        seed(args.root.resolve(), args.binary.resolve())
    else:
        run(args.root.resolve(), args.binary.resolve())
