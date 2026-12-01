"""Run the procedure wire and catalog matrix with explicit v18 and v19 CLI binaries."""

import argparse
import json
import subprocess
import tempfile
from pathlib import Path

from procedures import FACTS, GOAL, INPUTS, reject
from qualified_loop import REPO, Session, load, now, qualify, save, train


def matrix(session, old, new):
    def select(binary):
        session.binary = binary
        (session.dir / "plugin/executable.path").write_text(str(binary) + "\n")

    def wire(*args):
        return subprocess.run(
            [str(session.binary), "--json", "--db", str(session.db), *args],
            cwd=session.dir,
            env=session.env,
            capture_output=True,
            check=True,
            timeout=30,
        ).stdout

    train(session)
    warning = Path(__file__).with_name("relocation-warning.json")
    qualify(session, warning)
    family = load(session.dir / "review.json")["family"]
    read = ["knowledge", "read", "--current-project", "--id"]
    reference_read = wire(*read, family)
    task = dict(
        scope=session.scope,
        include_global=False,
        task_id="check-release",
        goal=GOAL,
        context=FACTS,
        context_origins={
            k: {"origin": "user_statement", "source": "Task"} for k in FACTS
        },
        max_content_bytes=8192,
        max_items=5,
    )
    preference = {
        "user_id": "maintainer",
        "topic": "language",
        "current_instruction": "Rust",
    }
    intents = []
    for name, options in [
        ("local", {}),
        ("global", {"include_global": True}),
        ("preference", {"preference": preference}),
    ]:
        file = session.dir / (name + "-intent.json")
        save(file, {**task, **options})
        intents.append(["advise", "--current-project", "--task", str(file)])
    baseline = [wire(*args) for args in intents]
    assert all(
        json.loads(raw)["result"]["items"][0]["knowledge_id"] == family
        for raw in baseline
    )

    proposal = load(session.dir / "proposal.request.json")
    procedure = load(REPO / "docs/intelligence/contracts/examples/procedure.json")
    proposal.update(
        key="matrix/structured", knowledge_kind="procedure", procedure=procedure
    )
    request = session.dir / "structured.json"
    save(request, proposal)
    submit = [
        "learning",
        "submit",
        "--current-project",
        "--database-id",
        session.database_id,
        "--request",
        str(request),
    ]
    query_file = session.dir / "procedure-intent.json"
    save(query_file, {**task, "preference": preference, "procedure_parameters": INPUTS})
    procedure_advice = ["advise", "--current-project", "--task", str(query_file)]

    # New client on a live v18 daemon. Old operations still return the exact original envelopes.
    select(new)
    assert wire(*read, family) == reference_read
    assert [wire(*args) for args in intents] == baseline
    reject("UNSUPPORTED_CAPABILITY", session.call, *submit)
    reject("UNSUPPORTED_CAPABILITY", session.call, *procedure_advice)
    session.call("shutdown")

    # Upgrade the catalog and qualify a second family for the very same topic.
    assert wire(*read, family) == reference_read
    material = session.call(
        "learning",
        "prepare",
        "--current-project",
        "--experience",
        proposal["experience_id"],
    )
    proposal["source_snapshot"] = material["source_snapshot"]
    save(request, proposal)
    submitted = session.call(*submit)
    assert submitted["replayed"] is False
    policy_path = session.db / "review-policy.json"
    policy = load(policy_path)
    policy["grants"][0]["knowledge_kinds"].append("procedure")
    save(policy_path, policy)
    structured = session.write(
        "learning review",
        "procedure-review",
        proposal_id=submitted["id"],
        source_snapshot=material["source_snapshot"],
        expected_review_id=None,
        decision="accept",
        rationale="The observed launch distinguishes a complete installation.",
        reviewer="fixture-reviewer",
        policy_version=policy["policy_version"],
        reviewed_at=now(),
    )
    assert session.call(*read, structured)["revision"]["procedure"] == procedure
    packet = session.call(*procedure_advice)
    assert packet["preference"]["value"] == "Rust"
    assert any(
        item["knowledge_id"] == structured and item.get("procedure") == procedure
        for item in packet["items"]
    )
    assert [wire(*args) for args in intents] == baseline

    # A v18 reader on the v19 daemon sees the same warning and cannot get a partial procedure.
    select(old)
    assert wire(*read, family) == reference_read
    assert [wire(*args) for args in intents] == baseline
    reject("UNSUPPORTED_CAPABILITY", session.call, *read, structured)
    reject(
        "NOT_FOUND",
        session.call,
        "knowledge",
        "read",
        "--project",
        "somewhere-else",
        "--id",
        structured,
    )
    session.call("shutdown")
    reject("DATABASE_INCOMPATIBLE", session.call, *read, family)

    select(new)
    assert session.call(*submit) == {**submitted, "replayed": True}
    assert session.call(*read, structured)["revision"]["procedure"] == procedure
    print(
        json.dumps(
            {
                "old_daemon_refusals": 2,
                "unchanged_legacy_packets": len(baseline),
                "unchanged_warning_read": True,
                "complete_procedure_read": True,
                "legacy_procedure_read_refused": True,
                "private_identity_hidden": True,
                "older_binary_refused_catalog": True,
                "proposal_replayed_after_restart": True,
            }
        )
    )


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("v18", type=Path)
    parser.add_argument("v19", type=Path)
    args = parser.parse_args()
    old, new = args.v18.resolve(strict=True), args.v19.resolve(strict=True)
    if old.samefile(new):
        parser.error("Supply two different builds.")
    with tempfile.TemporaryDirectory(prefix="bigbrain-procedure-matrix-") as directory:
        s = Session(Path(directory), "A", old, "procedure-matrix")
        try:
            matrix(s, old, new)
        finally:
            (s.dir / "plugin/executable.path").write_text(str(new) + "\n")
            s.call("shutdown")
