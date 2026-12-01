"""Exercise recommendation integrity through the pilot's native briefing path."""

import argparse
import tempfile
from pathlib import Path

from behavior_cases import TASKS
from behavior_pilot import packet, review_policy
from behavior_synthesis import facts, install, observe_training
from qualified_loop import Session, load, now, save


def controls(s, draft):
    spec = TASKS["config-layer"]
    family = spec["family"]
    observation = observe_training(family)
    review_policy(s)
    current = install(
        s, "control-original", family, "primary", observation, draft, False
    )[0]
    identifier = current["family"]
    first = packet(s, "A3", "r1", spec)
    assert [
        (i["knowledge_id"], i["revision"], i["disposition"]) for i in first["items"]
    ] == [(identifier, 1, "recommended")]
    values, origins = facts(family, "primary")
    key = "control-counterexample"
    artifact = s.dir / "observed.json"
    save(artifact, {"staged_check": {"explicit_false": False, "explicit_clear": None}})
    evidence = s.write(
        "evidence record",
        key + "-evidence",
        text="The settings precedence check also observed a false value and a missing key.",
        source="Independent settings fixture",
        origin="tool_result",
        evidence_group_id=key,
        observed_at=now(),
        check_receipt={
            "execution_id": key,
            "check_description": "Compare explicit and omitted settings",
            "artifact_ref": str(artifact),
        },
    )
    episode = s.write(
        "experience start",
        key + "-episode",
        task_id=key,
        goal="Check settings precedence with false and missing values",
        context=values,
        context_origins=origins,
        started_at=now(),
        evidence_ids=[evidence],
        host_session_id=None,
        producer={
            "agent": "pilot control",
            "model": None,
            "prompt_version": "1",
            "source": "offline test",
        },
    )
    base = {"knowledge_id": identifier, "expected_revision": 1}
    bundle = s.call(
        "learning",
        "prepare",
        "--current-project",
        "--experience",
        episode,
        "--knowledge",
        identifier,
        "--expected-revision",
        "1",
    )
    assert not bundle["truncated"]
    statement = "Settings precedence distinguishes explicit clears, false values, and omissions."
    candidate = s.write(
        "learning submit",
        "control-replacement",
        experience_id=episode,
        source_snapshot=bundle["source_snapshot"],
        base=base,
        knowledge_kind="warning",
        statement=statement,
        applies_when={
            "all": [{"field": k, "op": "eq", "value": v} for k, v in values.items()]
        },
        excluded_when=[],
        verification_recipe=["Compare the final setting for each declared case."],
        supporting_evidence_ids=[evidence],
        contrary_evidence_ids=[],
        rationale="Retain the observed explicit values.",
        limitations=["Observed settings format."],
        producer={
            "agent": "pilot control",
            "model": None,
            "prompt_version": "1",
            "source": "offline test",
        },
    )
    pending = packet(s, "A3", "pending", spec)
    assert all(i["revision"] == 1 for i in pending["items"])
    assert statement not in pending["content"]
    revision = s.write(
        "knowledge revise",
        "control-advance",
        **base,
        proposal_id=candidate,
        revert_revision=None,
        source_snapshot=bundle["source_snapshot"],
        review={
            "reviewer": "pilot-evaluator",
            "policy_version": "pilot-1",
            "reviewed_at": now(),
        },
    )
    selected = packet(s, "A3", "r2", spec)
    assert [
        (i["knowledge_id"], i["revision"], i["disposition"]) for i in selected["items"]
    ] == [(identifier, 2, "recommended")]
    assert (
        statement in selected["content"]
        and first["items"][0]["statement"] not in selected["content"]
    )
    previous = s.call(
        "knowledge", "read", "--current-project", "--id", identifier, "--revision", "1"
    )
    assert previous["revision"]["lifecycle"] == "superseded"
    incompatible = packet(s, "A3", "changed", TASKS["config-default"])
    assert all(
        i["disposition"] == "withheld" and not i.get("statement")
        for i in incompatible["items"]
    )
    (item,) = incompatible["items"]
    assert "CONTEXT_MISMATCH" in item["reasons"]
    partial = {"library.name": values["library.name"]}
    missing = s.advice(
        "missing", "settings precedence", partial, {k: origins[k] for k in partial}
    )
    (item,) = missing["items"]
    assert (
        item["disposition"] == "conditional"
        and "deployment.mode" in item["missing_fields"]
    )
    assert not item.get("statement")
    contrary = s.call(
        "record",
        "--current-project",
        "--key",
        "counterclaim",
        "--text",
        "Another settings contract interprets the same key as inherit.",
        "--source",
        "Scoped counterexample",
    )["id"]
    dispute = s.call(
        "reconcile",
        "--current-project",
        "--supporting",
        candidate,
        "--contrary",
        contrary,
        "--key",
        "dispute",
        "--outcome",
        "disputed",
        "--text",
        "Conflicting settings precedence",
        "--applies-when",
        "This configuration format",
        "--rationale",
        "The two stated merge semantics differ.",
        "--author",
        "pilot-evaluator",
        "--source",
        "fixture",
    )["id"]
    disputed = packet(s, "A3", "disputed", spec)
    (item,) = disputed["items"]
    assert (
        item["disposition"] == "withheld"
        and not item.get("statement")
        and dispute in item["conflict_ids"]
    )
    return {
        "family": identifier,
        "new_revision_receipt": revision,
        "dispute": dispute,
        "pending_only_selected_r1": True,
        "historical_r1": previous["revision"]["lifecycle"],
        "current_r2": selected,
        "incompatible": incompatible,
        "missing": missing,
        "disputed": disputed,
    }


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("training_response", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    assert not args.output.exists()
    with tempfile.TemporaryDirectory(prefix="bb96-controls-") as directory:
        session = Session(
            Path(directory), "fixture", args.binary.resolve(), project="control"
        )
        try:
            save(args.output, controls(session, load(args.training_response)))
        finally:
            session.call("shutdown")
