"""Exercise two bound reviewers, partial results and exact public transfer on the native viewer."""

import argparse
from concurrent.futures import ThreadPoolExecutor
from contextlib import ExitStack
import json
from pathlib import Path
import subprocess
import tempfile
from threading import Barrier

from explorer_learning import viewer
from procedures import reject
from qualified_loop import (
    REPO,
    Session,
    linkage,
    load,
    save,
    train,
    verify_conflict_controls,
)


REVIEW = dict(
    reviewer="fixture-reviewer",
    policy_version="review-v1",
    reviewed_at="2026-11-30T12:00:00Z",
)


class ReviewSession(Session):
    def advice(self, *args):
        packet = super().advice(*args)
        assert self.panel("briefing", load(self.dir / "intent.json")) == packet
        return packet


def item(label, operation, request, **fields):
    return dict(
        id=label, operation=operation, request_json=json.dumps(request), **fields
    )


def submit(s, *items):
    return s.panel(
        "review_batch",
        dict(scope=s.scope, session_id=s.name, database_id=s.database_id, items=items),
    )["items"]


def candidate(s, proposal):
    return s.panel("review_candidate", dict(scope=s.scope, proposal_id=proposal))


def prepare(s, training, definition, key, family=None):
    args = [
        "learning",
        "prepare",
        "--current-project",
        "--experience",
        training["episode"],
    ]
    base = None
    if family:
        base = dict(knowledge_id=family, expected_revision=1)
        args.extend(["--knowledge", family, "--expected-revision", "1"])
    snapshot = s.call(*args)["source_snapshot"]
    proposal = s.write(
        "learning submit",
        key,
        experience_id=training["episode"],
        supporting_evidence_ids=training["sources"],
        contrary_evidence_ids=[],
        base=base,
        source_snapshot=snapshot,
        **definition,
    )
    return proposal, snapshot


def native_error(s, op, body, expected, *, publish=False):
    path = s.dir / "compare-error.json"
    save(path, body)
    reject(
        expected,
        s.call,
        *op.split(),
        "--current-project",
        "--database-id",
        s.database_id,
        "--request",
        str(path),
        *(["--approve"] if publish else []),
    )


def browser_check(**data):
    subprocess.run(
        ["node", Path(__file__).with_suffix(".cjs")],
        input=json.dumps(data),
        text=True,
        timeout=100,
        check=True,
    )


def verify(a, b, target, browser):
    train(a)
    training = load(a.dir / "training.json")
    source = str(a.dir / "private-release-record")
    definition = load(Path(__file__).with_name("relocation-warning.json"))
    definition.update(producer=dict(definition["producer"], source=source))
    policy = dict(
        policy_version=REVIEW["policy_version"],
        grants=[
            dict(
                scope=a.scope,
                reviewer=REVIEW["reviewer"],
                reviewer_origin="human",
                knowledge_kinds=["warning", "procedure"],
            )
        ],
    )
    for filename in ("review-policy.json", "publication-policy.json"):
        path = a.db / filename
        save(path, policy)
        path.chmod(0o600)
    p1, snapshot = prepare(a, training, definition, "original")
    initial = candidate(a, p1)
    assert initial["expected_review_id"] is None and initial["base_status"] == "none"
    assert json.loads(initial["candidate_json"]) == initial["candidate"]
    assert set(initial["candidate"]["supporting_evidence_ids"]) == set(
        training["sources"]
    )
    assert not a.advice("pending", "Relocate the native package", *linkage(a))["items"]
    data = dict(
        scope=a.scope,
        key="ui/qualify",
        proposal_id=p1,
        source_snapshot=snapshot,
        expected_review_id=None,
        decision="accept",
        rationale="The same relocated package passed after bundling the dependency.",
        **REVIEW,
    )
    first = item("initial", "qualify", data)
    (approved,) = submit(a, first)
    family = approved["result"]["id"]
    assert submit(a, first)[0]["result"] == dict(id=family, replayed=True)
    verify_conflict_controls(a, p1, "Relocated native package", linkage(a))
    r2 = dict(
        definition,
        applies_when=dict(
            all=[
                definition["applies_when"],
                dict(field="target.os", op="eq", value="linux"),
            ]
        ),
        verification_recipe=[
            *definition["verification_recipe"],
            "Verify the target OS from the build manifest.",
        ],
    )
    p2, snapshot = prepare(a, training, r2, "amendment", family)
    before = candidate(a, p2)
    assert before == candidate(b, p2)
    assert (
        before["expected_revision_text"] == "1"
        and before["base"]["revision"]["applies_when"] == definition["applies_when"]
    )
    assert before["candidate"]["applies_when"] == r2["applies_when"]
    race = Barrier(2)

    def contend(s):
        write = dict(
            scope=a.scope,
            key=s.name + "/race",
            knowledge_id=family,
            expected_revision=1,
            proposal_id=p2,
            revert_revision=None,
            source_snapshot=snapshot,
            review=REVIEW,
        )
        change = item(s.name, "revise", write)
        race.wait(timeout=10)
        return s, write, change, submit(s, change)[0]

    with ThreadPoolExecutor(max_workers=2) as pool:
        racers = list(pool.map(contend, [a, b]))
    (winner,) = [v for v in racers if "result" in v[3]]
    (loser,) = [
        v for v in racers if v[3].get("error", {}).get("code") == "STALE_REVISION"
    ]
    native_error(loser[0], "knowledge revise", loser[1], "STALE_REVISION")
    after = candidate(a, p2)
    assert (
        after["expected_revision_text"] == "1" and after["current_revision_text"] == "2"
    )
    assert after["base"]["revision"] == dict(
        before["base"]["revision"], lifecycle="superseded"
    )
    for facts, disposition in [
        ({"build.linkage": "dynamic-native"}, "conditional"),
        ({"build.linkage": "static", "target.os": "linux"}, "withheld"),
        ({"build.linkage": "dynamic-native", "target.os": "linux"}, "recommended"),
    ]:
        (advice,) = a.advice(
            "target",
            "Relocated native package",
            facts,
            {k: dict(origin="user_statement", source="Target") for k in facts},
        )["items"]
        assert advice["revision"] == 2 and advice["disposition"] == disposition
        assert ("statement" in advice) == (disposition == "recommended")

    fields = dict(
        knowledge_kind="warning",
        statement="Inspect the relocated package before distribution.",
        applies_when=r2["applies_when"],
        excluded_when=r2["excluded_when"],
        verification_recipe=["Verify startup outside the build tree."],
        approved_source="Public package checklist",
        review=REVIEW,
    )
    pub = dict(
        scope=a.scope, knowledge_id=family, expected_revision=2, public_fields=fields
    )
    saved = a.dir / "pub-preview.json"
    save(saved, pub)
    native = a.call(
        "knowledge", "preview-publication", "--current-project", "--request", str(saved)
    )
    preview = a.panel(
        "publication_preview", dict(scope=a.scope, request_json=json.dumps(pub))
    )
    assert (
        json.loads(preview["public_fields_json"])
        == preview["public_fields"]
        == native["public_fields"]
        == fields
    )
    assert preview["source_snapshot"] == native["source_snapshot"]
    write = dict(pub, key="ui/public", source_snapshot=native["source_snapshot"])
    changed = dict(
        write,
        key="ui/edited",
        public_fields=dict(fields, statement="Edited after review"),
    )
    bad, ok, denied = submit(
        a,
        item("changed", "publish", changed, approve=True),
        item("public", "publish", write, approve=True),
        item("missing-approval", "publish", write),
    )
    assert bad["error"]["code"] == "STALE_SNAPSHOT" and "error" in denied
    native_error(a, "knowledge publish", changed, "STALE_SNAPSHOT", publish=True)
    global_id = ok["result"]["id"]
    replay = submit(
        b, loser[2], item("public", "publish", write, approve=True), winner[2]
    )
    assert [x["id"] for x in replay] == [loser[2]["id"], "public", winner[2]["id"]]
    assert replay[0]["error"]["code"] == "STALE_REVISION" and replay[1][
        "result"
    ] == dict(id=global_id, replayed=True)
    assert replay[2]["result"] == dict(id=winner[3]["result"]["id"], replayed=True)
    public = target.panel(
        "revision",
        dict(
            scope=target.scope,
            include_global=True,
            knowledge_scope="global",
            knowledge_id=global_id,
            revision=1,
        ),
    )
    for key, value in fields.items():
        assert public["revision"][key] == value
    for private in (
        source,
        family,
        p1,
        p2,
        training["episode"],
        *training["sources"],
        a.scope,
    ):
        assert private not in json.dumps(public), private
    target.panel(
        "review_candidate", dict(scope=target.scope, proposal_id=p2), code="NOT_FOUND"
    )
    with viewer(a, a.dir) as (_, readonly):
        assert not readonly("status")["learning_review_writable"]
        readonly(
            "review_batch",
            dict(
                scope=a.scope,
                session_id=a.name,
                database_id=a.database_id,
                items=[first],
            ),
            code="REVIEW_REQUIRED",
        )
    body = load(REPO / "docs/intelligence/contracts/examples/procedure.json")
    proc, material = prepare(
        a,
        training,
        dict(
            definition,
            knowledge_kind="procedure",
            procedure=dict(body, source_example=source),
        ),
        "procedure",
    )
    private_revision = submit(
        a,
        item(
            "procedure",
            "qualify",
            dict(
                data, key="procedure-review", proposal_id=proc, source_snapshot=material
            ),
        ),
    )[0]["result"]["id"]
    portable = dict(fields, knowledge_kind="procedure", procedure=body)
    projection = dict(
        scope=a.scope,
        knowledge_id=private_revision,
        expected_revision=1,
        public_fields=portable,
    )
    checked = a.panel(
        "publication_preview", dict(scope=a.scope, request_json=json.dumps(projection))
    )
    assert json.loads(checked["public_fields_json"]) == portable
    approved_proc = submit(
        a,
        item(
            "procedure-public",
            "publish",
            dict(
                projection,
                key="procedure-public",
                source_snapshot=checked["source_snapshot"],
            ),
            approve=True,
        ),
    )[0]["result"]["id"]
    received = target.panel(
        "revision",
        dict(
            scope=target.scope,
            include_global=True,
            knowledge_scope="global",
            knowledge_id=approved_proc,
            revision=1,
        ),
    )
    assert received["revision"]["procedure"] == body and source not in json.dumps(
        received
    )
    if browser:
        followup, _ = prepare(a, training, definition, "followup-review")
        a.call("shutdown")
        with viewer(a, a.dir, review=True, include_global=True, connect_only=False) as (
            address,
            _,
        ):
            browser_check(
                address=address,
                proposal=p2,
                followup=followup,
                family=family,
                fields=fields,
                review=REVIEW,
            )
        decisions = candidate(a, followup)["candidate"]["reviews"]
        assert [entry["decision"] for entry in decisions] == ["dispute", "narrow"]
        assert decisions[1]["expected_review_id"] == decisions[0]["id"]
    print(
        "Explorer review verified concurrent r1 edits, native stale errors, mixed results, retry, scoped preview and public transfer."
    )


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("--browser", action="store_true")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="bigbrain-explorer-review-") as temporary:
        root = Path(temporary).resolve()
        sessions = [
            ReviewSession(root, name, args.binary.resolve(), project)
            for name, project in [
                ("first-editor", "release"),
                ("second-editor", "release"),
                ("receiver", "receiver"),
            ]
        ]
        a, b, target = sessions
        try:
            with ExitStack() as stack:
                for s in sessions:
                    _, s.panel = stack.enter_context(
                        viewer(s, s.dir, review=s != target, include_global=True)
                    )
                    assert s.panel("status")["learning_review_writable"] == (
                        s != target
                    )
                verify(a, b, target, args.browser)
        finally:
            a.call("shutdown")


if __name__ == "__main__":
    main()
