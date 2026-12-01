"""Compare Explorer's bound reads to the real CLI through the native learning loop."""

import argparse
from contextlib import contextmanager
import json
from pathlib import Path
import subprocess
import tempfile
from urllib.error import HTTPError
from urllib.parse import urldefrag
from urllib.request import Request, urlopen

from qualified_loop import (
    Session,
    train,
    qualify,
    brief,
    apply,
    linkage,
    load,
    save,
    now,
    verify_conflict_controls,
)


@contextmanager
def viewer(
    session, workspace, *, review=False, include_global=False, connect_only=True
):
    process = subprocess.Popen(
        [
            session.binary,
            "--db",
            session.db,
            "ui",
            *(["--connect-only"] if connect_only else []),
            "--include-global=" + str(include_global).lower(),
            *(["--review"] if review else []),
            "--cwd",
            workspace,
            "--session",
            session.name,
        ],
        env=session.env,
        stdout=subprocess.PIPE,
        text=True,
    )
    try:
        address = process.stdout.readline().strip()
        base, token = urldefrag(address)
        assert base.startswith("http://127.0.0.1:") and token

        def read(operation, params=None, code=None):
            body = None if params is None else json.dumps(params).encode()
            req = Request(
                base + "api/" + operation,
                data=body,
                headers={
                    "Origin": base.rstrip("/"),
                    "Authorization": "Bearer " + token,
                    "Content-Type": "application/json",
                },
            )
            try:
                with urlopen(req, timeout=10) as response:
                    result = json.load(response)["result"]
            except HTTPError as e:
                error = json.load(e)["error"]
                if code is None or error["code"] != code:
                    raise AssertionError((operation, error)) from e
                return
            assert code is None, (operation, "expected rejection")
            return result

        yield address, read
    finally:
        process.terminate()
        process.wait(timeout=10)
        process.stdout.close()


class ExplorerSession(Session):
    def advice(self, *args):
        cli = super().advice(*args)
        packet = self.read("briefing", load(self.dir / "intent.json"))
        assert (
            packet == cli and len(packet["content"].encode()) == packet["content_bytes"]
        )
        if args[0] == "pending":
            episode = load(self.dir / "training.json")["episode"]
            (draft,) = self.read("experience", dict(scope=self.scope, id=episode))[
                "candidates"
            ]
            assert (
                draft["status"] == "candidate"
                and "knowledge_id" not in draft
                and not packet["items"]
            )
        return packet


def run_browser(**fixture):
    subprocess.run(
        ["node", Path(__file__).with_suffix(".cjs")],
        input=json.dumps(fixture),
        text=True,
        check=True,
        timeout=90,
    )


def compare(a, b, browser, address):
    scope = a.scope
    train(a)
    draft_file = Path(__file__).with_name("relocation-warning.json")
    qualify(a, draft_file)
    brief(b)
    training, reviewed, target = (
        load(a.dir / "training.json"),
        load(a.dir / "review.json"),
        load(b.dir / "brief.json"),
    )
    family = reviewed["family"]
    choice = b.dir / "choice.json"
    save(
        choice,
        dict(
            approach="Validate the installed package and its bundled library",
            knowledge_id=family,
            revision=1,
            bundle_dependency=True,
        ),
    )
    apply(b, choice)

    def inspect(s, episode):
        data = s.read("experience", dict(scope=scope, id=episode))
        assert data == s.call(
            "experience", "inspect", "--current-project", "--id", episode
        )
        return data

    first = a.read("experiences", dict(scope=scope, limit=1))
    assert first == a.call("experience", "list", "--current-project", "--limit", "1")
    second = a.read(
        "experiences", dict(scope=scope, limit=1, cursor=first["next_cursor"])
    )
    assert {p["experiences"][0]["id"] for p in (first, second)} == {
        training["episode"],
        target["episode"],
    }
    original = inspect(a, training["episode"])
    assert [v["result"] for v in original["assessments"]] == ["failure", "success"]
    assert all(v["independently_verified"] for v in original["assessments"])
    (candidate,) = original["candidates"]
    assert (candidate["status"], candidate["knowledge_id"], candidate["revision"]) == (
        "qualified",
        family,
        1,
    )
    selection = dict(
        scope=scope,
        experience_id=target["episode"],
        include_global=False,
        max_items=5,
        max_content_bytes=8192,
    )
    assert b.read("briefing", selection) == target["packet"]
    exhausted = b.read("briefing", dict(selection, max_content_bytes=100))
    assert (
        not exhausted["items"]
        and exhausted["omitted_items"]
        and "BUDGET_EXCLUDED" in exhausted["reasons"]
    )
    target_view = inspect(b, target["episode"])
    uses = {e["state"]: e for e in target_view["applications"]}
    assert set(uses) == {"seen", "applied", "skipped"}
    (outcome,) = [
        x for x in target_view["assessments"] if x["target_kind"] == "application"
    ]
    assert (
        outcome["independently_verified"]
        and outcome["result"] == "success"
        and outcome["effective_utility"] == "unknown"
    )
    use = uses["applied"]
    decision = dict(scope=scope, application_id=use["application_id"], event_id="")
    receipt = b.read("application", decision)
    assert receipt == b.call(
        "application", "read", "--current-project", "--id", use["application_id"]
    )
    assert (
        receipt["events"][0]["context_fingerprint"]
        == target["packet"]["context_fingerprint"]
    )
    for facts, status in [
        ({}, "conditional"),
        ({"build.linkage": "static"}, "withheld"),
    ]:
        origins = {k: dict(origin="user_statement", source="control") for k in facts}
        (item,) = b.advice("control", target["goal"], facts, origins)["items"]
        assert item["disposition"] == status and "statement" not in item
    verify_conflict_controls(a, reviewed["proposal"], target["goal"], linkage(a))

    # A subsequent revision must change current advice while the old event still opens r1.
    base = dict(knowledge_id=family, expected_revision=1)
    snapshot = a.call(
        "learning",
        "prepare",
        "--current-project",
        "--experience",
        training["episode"],
        "--knowledge",
        family,
        "--expected-revision",
        "1",
    )["source_snapshot"]
    draft = load(draft_file)
    draft["verification_recipe"] += [
        "Repeat the installed check after moving the package."
    ]
    proposal = a.write(
        "learning submit",
        "revision",
        experience_id=training["episode"],
        source_snapshot=snapshot,
        base=base,
        supporting_evidence_ids=training["sources"],
        contrary_evidence_ids=[],
        **draft,
    )
    a.write(
        "knowledge revise",
        "accept-revision",
        **base,
        proposal_id=proposal,
        revert_revision=None,
        source_snapshot=snapshot,
        review=dict(
            reviewer="fixture-reviewer",
            policy_version="fixture-review-1",
            reviewed_at=now(),
        ),
    )
    pending = a.write(
        "learning submit",
        "second-candidate",
        experience_id=training["episode"],
        source_snapshot=a.call(
            "learning",
            "prepare",
            "--current-project",
            "--experience",
            training["episode"],
        )["source_snapshot"],
        base=None,
        supporting_evidence_ids=training["sources"],
        contrary_evidence_ids=[],
        **dict(draft, statement="Use the unreviewed packaging alternative."),
    )
    original = inspect(a, training["episode"])
    assert any(
        c["id"] == pending and c["status"] == "candidate"
        for c in original["candidates"]
    )
    latest = b.read("briefing", selection)
    (current,) = latest["items"]
    assert current["revision"] == 2 and current["disposition"] == "recommended"
    assert (
        pending not in json.dumps(latest)
        and "unreviewed packaging alternative" not in latest["content"]
    )
    historical = dict(
        scope=scope, knowledge_id=family, revision=1, include_global=False
    )
    old = b.read("revision", historical)
    assert old == a.call(
        "knowledge", "read", "--current-project", "--id", family, "--revision", "1"
    )
    assert old["revision"]["lifecycle"] == "superseded"
    assert (
        old["revision"]["approved_source"]
        == target["packet"]["items"][0]["approved_source"]
    )
    assert (
        old["revision"]["applies_when"] == target["packet"]["items"][0]["applies_when"]
    )
    assert b.read("application", decision) == receipt
    proof = dict(scope=scope, id=training["sources"][0])
    evidence = a.read("evidence", proof)
    assert evidence["status"] == "active" and evidence["artifact_status"] == "present"
    assert evidence["check_receipt"]["execution_id"] == "bare"
    if browser:
        # Apply an independently sourced correction while the old timeline is
        # on screen. Opening the receipt must fetch the current assessment.
        correction = load(b.dir / "verified-use.request.json")
        correction.update(
            key="browser-correction",
            supersedes_assessment_id=outcome["id"],
            observed_at=now(),
            result="partial",
            verification=dict(
                kind="agent_assertion",
                assessor="fixture reviewer",
                check_description="Only the launch was checked",
                evidence_ids=[],
            ),
        )
        path = b.dir / "browser-correction.json"
        save(path, correction)
        run_browser(
            address=address,
            training=original,
            target=target_view,
            receipt=latest,
            historical=old,
            evidence=evidence,
            correction=[
                str(b.binary),
                "--json",
                "--db",
                str(b.db),
                "application",
                "outcome",
                "--project",
                b.scope.removeprefix("project:"),
                "--database-id",
                b.database_id,
                "--request",
                str(path),
            ],
        )
    Path(evidence["check_receipt"]["artifact_ref"]).unlink()
    assert a.read("evidence", proof)["artifact_status"] == "missing"
    a.call(
        "invalidate",
        "--current-project",
        "--id",
        proof["id"],
        "--key",
        "retracted-check",
        "--reason",
        "Wrong target",
        "--source",
        "operator",
    )
    assert a.read("evidence", proof)["invalidation"]["reason"] == "Wrong target"
    a.call("delete", "--current-project", "--id", proof["id"], "--key", "removed-proof")
    a.read("evidence", proof, code="NOT_FOUND")
    assert proof["id"] not in inspect(a, training["episode"])["evidence_ids"]
    assert b.read("application", decision) == receipt


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument(
        "--browser",
        action="store_true",
        help="Exercise Chromium through the installed Node Playwright package",
    )
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="bigbrain-learning-view-") as tmp:
        root = Path(tmp).resolve()
        a = ExplorerSession(root, "A", args.binary.resolve())
        try:
            b = ExplorerSession(root, "B", a.binary)
            with viewer(a, a.dir) as (address, a.read), viewer(b, b.dir) as (_, b.read):
                compare(a, b, args.browser, address)
            outsider = Session(root, "other", a.binary, project="separate")
            with viewer(outsider, outsider.dir) as (_, read):
                assert not read("experiences", dict(scope=outsider.scope))[
                    "experiences"
                ]
                episode = load(a.dir / "training.json")["episode"]
                read(
                    "experience",
                    dict(scope=outsider.scope, id=episode),
                    code="NOT_FOUND",
                )
                read(
                    "experience",
                    dict(scope=a.scope, id=episode),
                    code="INVALID_SCOPE",
                )
            unbound = root / "unbound"
            unbound.mkdir()
            with viewer(a, unbound) as (address, read):
                assert read("status")["binding"]["models_only"]
                read("experiences", dict(scope=a.scope), code="PROJECT_UNAVAILABLE")
                if args.browser:
                    run_browser(address=address, modelsOnly=True)
        finally:
            a.call("shutdown")
    print(
        "Explorer matches CLI across draft, review, revision, conflict, evidence and application reads."
    )


if __name__ == "__main__":
    main()
