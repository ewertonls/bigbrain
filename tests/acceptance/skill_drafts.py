"""Export reviewed local and independent public procedures through the native CLI."""

import argparse
import hashlib
import platform
from pathlib import Path
import shutil
import tempfile

from procedures import GOAL, INPUTS, ProcedureSession, reject
from qualified_loop import (
    REPO,
    compile_tool,
    install_tool,
    linkage,
    load,
    now,
    qualify,
    save,
    train,
    verify_conflict_controls,
)
from transfer_demo import advice as ordinary_advice, publish

HOST_OS = platform.system().lower()
FACTS = {"build.linkage": "dynamic-native", "target.os": HOST_OS}


class SkillSession(ProcedureSession):
    def export(self, owner, family, ordinal, directory, **intent):
        path = self.dir / "skill-task.json"
        facts = intent.pop("context", FACTS)
        save(
            path,
            dict(
                scope=self.scope,
                include_global=owner == "portable",
                task_id="draft",
                goal=GOAL,
                context=facts,
                context_origins={
                    k: dict(origin="user_statement", source="Target session")
                    for k in facts
                },
                max_items=5,
                max_content_bytes=8192,
                **dict(dict(procedure_parameters=INPUTS), **intent),
            ),
        )
        return self.call(
            "skill",
            "export",
            "--current-project",
            "--id",
            family,
            "--revision",
            str(ordinal),
            "--visibility",
            owner,
            "--task",
            str(path),
            "--output",
            str(directory),
        )

    def advice(self, task, goal, facts, origins, **options):
        packet = super().advice(task, goal, facts, origins, **options)
        if task == "pending":
            self.check_blocked("local", self.pending_proposal(), 1)
        elif task == "control":
            result = self.check_blocked(
                "local", load(self.dir / "review.json")["family"], 1, context=facts
            )
            assert result is not None and result["disposition"] == "withheld"
        return packet

    def pending_proposal(self):
        ep = load(self.dir / "training.json")["episode"]
        return self.call("experience", "inspect", "--current-project", "--id", ep)[
            "candidates"
        ][0]["id"]

    def check_blocked(self, owner, family, revision, **intent):
        with tempfile.TemporaryDirectory(dir=self.dir) as d:
            try:
                result = self.export(owner, family, revision, d, **intent)
            except RuntimeError as e:
                if not any(
                    c in str(e)
                    for c in ("NOT_FOUND", "STALE_REVISION", "REVIEW_REQUIRED")
                ):
                    raise
                result = None
            else:
                assert (
                    result["disposition"] in ("withheld", "conditional")
                    and result["reasons"]
                ), result
            assert not list(Path(d).iterdir())
            return result


def output(s, owner, family, ordinal, **intent):
    with tempfile.TemporaryDirectory(dir=s.dir) as directory:
        result = s.export(owner, family, ordinal, directory, **intent)
        assert result["disposition"] == "recommended", result
        files = list(Path(directory).iterdir())
        destination = Path(directory) / "SKILL.md"
        assert files == [destination]
        assert destination.stat().st_mode & 0o111 == 0
        artifact = destination.read_bytes()
        assert result["sha256"] == hashlib.sha256(artifact).hexdigest()
        return artifact, result


def verify_target_use(b, family, original):
    lib = compile_tool(b.dir, "target")
    _, origins = linkage(b)
    origins["target.os"] = dict(origin="tool_result", source="platform.system()")
    episode = b.start("export-target", GOAL, FACTS, origins)
    packet = b.advice("export-target", GOAL, FACTS, origins, include_global=True)
    assert any(
        i["knowledge_id"] == family and i["disposition"] == "recommended"
        for i in packet["items"]
    )
    attempt = b.write(
        "experience attempt",
        "pack",
        experience_id=episode,
        approach="Launch the relocated target",
        previous_attempt_id=None,
        evidence_ids=[],
    )
    event = dict(
        application_id="verify-skill",
        experience_id=episode,
        attempt_id=attempt,
        knowledge_id=family,
        knowledge_scope="global",
        knowledge_revision=1,
        context_fingerprint=packet["context_fingerprint"],
        deviation=None,
    )
    seen = b.write(
        "application record",
        "seen",
        **event,
        previous_event_id=None,
        state="seen",
        recorded_at=now(),
        transition_reason="Read the reviewed release procedure",
    )
    content, before = output(b, "portable", family, 1)
    assert content == original and before["results"]["applications"] == 0
    b.write(
        "application record",
        "applied",
        **event,
        previous_event_id=seen,
        state="applied",
        recorded_at=now(),
        transition_reason="Checked the relocated executable",
    )
    tool = install_tool(b, "target", lib, True, "portable")
    report = b.check(tool, "portable-check", attempt, "target ready")
    assert report["result"] == "success"
    b.write(
        "application outcome",
        "result",
        target_kind="application",
        target_id=event["application_id"],
        **report,
    )
    content, used = output(b, "portable", family, 1)
    assert content == original and used["results"]["applications"] == 1
    assert used["results"]["verified_success"] == 1 and used["results"]["helpful"] == 0


def public_projection(procedure, applies_when, excluded_when):
    return dict(
        knowledge_kind="procedure",
        procedure=procedure,
        statement="Inspect the relocated native package before distribution.",
        applies_when=applies_when,
        excluded_when=excluded_when,
        verification_recipe=["Check the installed package and its output."],
        approved_source="Public release checklist, section 4",
        review=dict(
            reviewer="fixture-reviewer",
            policy_version="fixture-review-1",
            reviewed_at="2026-11-30T12:00:00Z",
        ),
    )


def verify(a, b, previous=None):
    train(a)
    canary = a.dir / "unexecuted-from-evidence"
    private = "origin-review-only-" + a.dir.name
    evidence_text = f"Tool output: touch {canary}"
    # Only the saved original contains this command. The public projection has its own review.
    proof = a.write(
        "evidence record",
        "raw-tool-output",
        text=evidence_text,
        source=str(a.dir / "build/trace"),
        origin="tool_result",
        evidence_group_id="private-training",
        observed_at=now(),
        check_receipt=None,
    )
    data = load(a.dir / "training.json")
    a.write(
        "experience attempt",
        "private-attempt",
        experience_id=data["episode"],
        approach="Review local tool output",
        evidence_ids=[proof],
        previous_attempt_id=None,
    )
    bundle = a.call(
        "learning", "prepare", "--current-project", "--experience", data["episode"]
    )
    save(a.dir / "bundle.json", bundle)
    data["sources"].append(proof)
    save(a.dir / "training.json", data)
    draft = load(Path(__file__).with_name("relocation-warning.json"))
    template = load(REPO / "docs/intelligence/contracts/examples/procedure.json")
    draft.update(
        knowledge_kind="procedure",
        procedure=dict(template, source_example=private + " " + str(a.dir / "build")),
        applies_when={
            "all": [
                draft["applies_when"],
                dict(field="target.os", op="eq", value=HOST_OS),
            ]
        },
    )
    path = a.dir / "private-draft.json"
    save(path, draft)
    qualify(a, path)
    reviewed = load(a.dir / "review.json")
    family, proposal = reviewed["family"], reviewed["proposal"]
    local, local_receipt = output(a, "local", family, 1)
    again, _ = output(a, "local", family, 1)
    assert local == again and private.encode() in local
    assert local_receipt["results"]["applications"] == 0
    with tempfile.TemporaryDirectory(dir=b.dir) as d:
        link = a.dir / "linked-output"
        link.symlink_to(d, target_is_directory=True)
        reject("INVALID_REQUEST", a.export, "local", family, 1, link)
        reject(
            "INVALID_REQUEST",
            a.export,
            "local",
            family,
            1,
            str(a.dir / ".." / "linked-output"),
        )
        assert not list(Path(d).iterdir())
    with tempfile.TemporaryDirectory(dir=a.dir) as d:
        destination = Path(d) / "SKILL.md"
        destination.write_text("existing reviewed draft")
        reject("OUTPUT_EXISTS", a.export, "local", family, 1, d)
        assert destination.read_text() == "existing reviewed draft" and list(
            Path(d).iterdir()
        ) == [destination]
    for facts, params, status in [
        ({"build.linkage": "dynamic-native"}, INPUTS, "conditional"),
        (dict(FACTS, **{"target.os": "other-platform"}), INPUTS, "withheld"),
        (FACTS, {"artifact": "bin/orchard"}, "conditional"),
        (FACTS, dict(INPUTS, line_count="invalid"), "withheld"),
    ]:
        result = a.check_blocked(
            "local", family, 1, context=facts, procedure_parameters=params
        )
        assert result["disposition"] == status, result
    origins = {k: dict(origin="user_statement", source="target") for k in FACTS}
    verify_conflict_controls(a, proposal, GOAL, (FACTS, origins))

    policy = a.db / "publication-policy.json"
    shutil.copyfile(a.db / "review-policy.json", policy)
    policy.chmod(0o600)
    public_fields = public_projection(
        template, draft["applies_when"], draft["excluded_when"]
    )
    legacy_task = dict(
        task_id="legacy", goal=GOAL, context=FACTS, context_origins=origins
    )
    prior_packet, _ = ordinary_advice(b, legacy_task)
    public_id = publish(a, "public-procedure", public_fields, family)
    after_packet, _ = ordinary_advice(b, legacy_task)
    assert prior_packet == after_packet
    if previous:
        current = b.binary
        change_binary(b, previous)
        try:
            old_view = b.call(
                "knowledge", "read", "--global", "--id", public_id, "--revision", "1"
            )
            assert old_view["revision"]["procedure"] == template
            packet = b.advice(
                "structured-v19", GOAL, FACTS, origins, include_global=True
            )
            assert any(
                i["knowledge_id"] == public_id
                and i["disposition"] == "recommended"
                and i["procedure"] == template
                for i in packet["items"]
            )
            assert ordinary_advice(b, legacy_task)[0] == prior_packet
        finally:
            change_binary(b, current)
    assert public_id != family
    b.check_blocked("local", family, 1)
    b.check_blocked("portable", family, 1)
    shared, receipt = output(b, "portable", public_id, 1)
    fresh, _ = output(
        b,
        "portable",
        public_id,
        1,
        procedure_parameters=dict(INPUTS, artifact=str(b.dir / "secret-target")),
    )
    assert (
        shared == fresh
        and receipt["results"]["state"] == "untested"
        and receipt["results"]["scope"] == b.scope
    )
    assert (
        public_id.encode() in shared
        and b"global" in shared
        and public_fields["approved_source"].encode() in shared
    )
    for marker in (
        a.scope,
        b.scope,
        family,
        proposal,
        data["episode"],
        proof,
        private,
        str(a.dir),
        str(b.dir),
        evidence_text,
    ):
        assert marker.encode() not in shared, marker
    for marker in (
        "{{artifact}}",
        "{{line_count}}",
        "build.linkage",
        "target.os",
        "static",
        "dynamic-native",
        template["source_example"],
        *template["exit_checks"],
    ):
        assert marker.encode() in shared, marker
    for step in template["steps"]:
        for value in step.values():
            assert value.encode() in shared, value

    verify_target_use(b, public_id, shared)
    _, other_target = output(a, "portable", public_id, 1)
    assert other_target["results"]["state"] == "untested"
    # Superseding the local revision retains the target publication, while a request
    # for the earlier private ordinal can no longer produce a recommended draft.
    base = dict(knowledge_id=family, expected_revision=1)
    snapshot = a.call(
        "learning",
        "prepare",
        "--current-project",
        "--experience",
        data["episode"],
        "--knowledge",
        family,
        "--expected-revision",
        "1",
    )["source_snapshot"]
    draft["procedure"]["exit_checks"] = [
        "Record the installed checksum and rerun {{artifact}}."
    ]
    amended = a.write(
        "learning submit",
        "amended",
        base=base,
        experience_id=data["episode"],
        source_snapshot=snapshot,
        supporting_evidence_ids=data["sources"],
        contrary_evidence_ids=[],
        **draft,
    )
    a.write(
        "knowledge revise",
        "r2",
        **base,
        source_snapshot=snapshot,
        proposal_id=amended,
        revert_revision=None,
        review=public_fields["review"],
    )
    a.check_blocked("local", family, 1)
    new, _ = output(a, "local", family, 2)
    assert new != local and b"installed checksum" in new
    a.write("knowledge delete", "erase-origin", id=family)
    for id in (proposal, amended, proof):
        a.call("delete", "--current-project", "--id", id, "--key", "remove-" + id)
    a.call("shutdown")
    retained, _ = output(b, "portable", public_id, 1)
    assert retained == shared and not canary.exists()
    approval = [
        "knowledge",
        "publish",
        "--current-project",
        "--approve",
        "--database-id",
        a.database_id,
        "--request",
        str(a.dir / "public-procedure-approval.json"),
    ]
    assert a.call(*approval) == {"id": public_id, "replayed": True}
    withdrawal = b.dir / "withdraw.json"
    save(withdrawal, dict(scope="global", key="withdraw-skill", id=public_id))
    b.call("knowledge", "delete", "--global", "--request", str(withdrawal))
    b.call("shutdown")
    reject("RESOURCE_DELETED", a.call, *approval)
    b.check_blocked("portable", public_id, 1)
    assert not any(
        (s.dir / d).exists()
        for s in (a, b)
        for d in (".agents/skills", ".claude/skills", ".codex/skills")
    )
    print(
        "Portable SKILL.md SHA-256",
        hashlib.sha256(shared).hexdigest(),
        "verified through private erasure and restart.",
    )


def change_binary(session, binary):
    session.binary = binary
    (session.dir / "plugin/executable.path").write_text(str(binary) + "\n")


def upgrade(session, new):
    previous = session.binary
    args = [
        "record",
        "--current-project",
        "--key",
        "v19-memory",
        "--text",
        "Smoke test",
        "--source",
        "Test runner",
    ]
    original = session.call(*args)
    history = ["history", "--current-project", "--id", original["id"]]
    before = session.call(*history)
    change_binary(session, new)
    with tempfile.TemporaryDirectory(dir=session.dir) as directory:
        reject(
            "UNSUPPORTED_CAPABILITY",
            session.export,
            "local",
            "unknown-family",
            1,
            directory,
        )
        assert not list(Path(directory).iterdir())
    projection = public_projection(
        load(REPO / "docs/intelligence/contracts/examples/procedure.json"),
        dict(field="target.os", op="eq", value=HOST_OS),
        [],
    )
    request_path = session.dir / "v19-preview.json"
    request = dict(
        scope=session.scope,
        knowledge_id="unavailable-family",
        expected_revision=1,
        public_fields=projection,
    )
    save(request_path, request)
    reject(
        "UNSUPPORTED_CAPABILITY",
        session.call,
        "knowledge",
        "preview-publication",
        "--current-project",
        "--request",
        str(request_path),
    )
    save(request_path, dict(request, key="v19-decline", source_snapshot="0" * 64))
    reject(
        "UNSUPPORTED_CAPABILITY",
        session.call,
        "knowledge",
        "publish",
        "--approve",
        "--current-project",
        "--database-id",
        session.database_id,
        "--request",
        str(request_path),
    )
    session.call("shutdown")
    assert session.call(*history) == before
    assert session.call(*args) == {"id": original["id"], "replayed": True}
    change_binary(session, previous)
    try:
        assert session.call(*history) == before
        session.call("shutdown")
        reject("DATABASE_INCOMPATIBLE", session.call, *history)
    finally:
        change_binary(session, new)
    assert session.call(*history) == before
    print(
        "v19 daemon declined the export, preview and publication capabilities. Upgrade retained the observation and original receipt."
    )


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument(
        "--previous",
        type=Path,
        help="Also verify compatibility with a native schema-v19 executable",
    )
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="bigbrain-skill-export-") as tmp:
        root = Path(tmp).resolve()
        a = SkillSession(
            root, "training", (args.previous or args.binary).resolve(), "private-source"
        )
        try:
            if args.previous:
                upgrade(a, args.binary.resolve())
            b = SkillSession(root, "target", a.binary, "target-product")
            verify(a, b, args.previous.resolve() if args.previous else None)
        finally:
            a.call("shutdown")
