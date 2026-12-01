"""Exercise explicit preference precedence through the packaged native CLI."""

import json
import sys
import tempfile
from pathlib import Path

from qualified_loop import (
    Session,
    linkage,
    load,
    qualify,
    save,
    train,
    verify_conflict_controls,
)


class PreferenceSession(Session):
    def operation(self, action, body):
        path = self.dir / "request.json"
        save(path, body)
        scope = "--global" if body["scope"] == "global" else "--current-project"
        args = ["preference", action, scope, "--request", str(path)]
        if action != "read":
            args.extend(["--database-id", self.database_id])
        return self.call(*args)

    def advice(self, task, goal, facts, origins, **options):
        path = self.dir / "task.json"
        query = {
            "user_id": "maintainer",
            "topic": "language",
            **options.pop("query", {}),
        }
        body = {
            "scope": self.scope,
            "include_global": True,
            "task_id": task,
            "goal": goal,
            "context": facts,
            "context_origins": origins,
            "max_content_bytes": 8192,
            "max_items": 5,
            "preference": query,
            **options,
        }
        save(path, body)
        result = self.call("advise", "--current-project", "--task", str(path))
        assert (
            len(result["content"].encode())
            == result["content_bytes"]
            <= body["max_content_bytes"]
        )
        assert len(result["items"]) <= body["max_items"]
        return result


def reject(code, call, *args, **kwargs):
    try:
        call(*args, **kwargs)
    except RuntimeError as error:
        assert code in str(error), error
    else:
        raise AssertionError(f"expected {code}")


def verify(a, b):
    def ask(session, **options):
        return session.advice(
            "language-default", "Edit the active workspace", {}, {}, **options
        )

    def decision(packet, reason, value=None):
        result = packet["preference"]
        assert result["reason"] == reason and result.get("value") == value, result
        if value is not None:
            assert value in packet["content"]

    a.call(
        "record",
        "--current-project",
        "--type",
        "preference",
        "--key",
        "prose",
        "--text",
        "Always use LegacyLang",
        "--source",
        "legacy note",
    )
    decision(ask(a), "NO_APPLICABLE_PREFERENCE")
    shared = dict(
        scope="global",
        key="shared-language",
        user_id="maintainer",
        topic="language",
        value="Go",
        origin="explicit_user",
        source="User declaration for standalone tools",
        expected_revision=0,
        applies_when=None,
        excluded_when=[],
    )
    global_id = a.operation("declare", shared)["id"]
    baseline = ask(b)
    decision(baseline, "GLOBAL_DEFAULT", "Go")
    instructed = ask(a, query={"current_instruction": "Rust"})
    decision(instructed, "CURRENT_INSTRUCTION", "Rust")
    decision(
        ask(a, query={"repository_constraint": "Rust"}), "REPOSITORY_CONSTRAINT", "Rust"
    )
    decision(
        ask(a, query={"current_instruction": "Go", "repository_constraint": "Rust"}),
        "CURRENT_CONSTRAINT_CONFLICT",
    )
    decision(ask(a, include_global=False), "NO_APPLICABLE_PREFERENCE")
    decision(ask(a, query={"user_id": "other"}), "NO_APPLICABLE_PREFERENCE")
    local = dict(
        shared,
        scope=a.scope,
        key="private-language",
        value="Zig",
        source="Private maintainer declaration",
    )
    family = a.operation("declare", local)["id"]
    project_packet = ask(a)
    decision(project_packet, "PROJECT_DEFAULT", "Zig")
    assert project_packet["preference"]["preference_id"] == family
    assert ask(b) == baseline and "Private maintainer" not in json.dumps(baseline)

    correction = dict(
        local,
        preference_id=family,
        expected_revision=1,
        key="amended",
        value="C",
        applies_when={"field": "target.os", "op": "eq", "value": "linux"},
        excluded_when=[{"field": "target.arch", "op": "eq", "value": "arm64"}],
    )
    receipt = a.operation("declare", correction)
    assert receipt["id"] != family and not receipt["replayed"]
    a.call("shutdown")
    assert a.operation("declare", correction) == {**receipt, "replayed": True}
    reject(
        "IDEMPOTENCY_CONFLICT", a.operation, "declare", {**correction, "value": "Swift"}
    )
    reject("STALE_REVISION", a.operation, "declare", {**correction, "key": "stale"})

    def read(session, family_id, ordinal=None):
        return session.operation(
            "read",
            dict(
                scope=session.scope,
                user_id="maintainer",
                preference_id=family_id,
                revision=ordinal,
            ),
        )

    assert read(a, family, 1)["value"] == "Zig"
    assert read(a, family)["revision"] == 2 and read(a, receipt["id"]) == read(
        a, family, 2
    )
    reject("NOT_FOUND", read, b, family)
    reject("NOT_FOUND", read, b, receipt["id"])
    decision(ask(a), "CONTEXT_MISSING")
    assert ask(a)["preference"]["missing_fields"] == ["target.arch", "target.os"]
    assert "Private maintainer" not in json.dumps(ask(a))
    for os_name, arch, reason, value in [
        ("linux", "amd64", "PROJECT_DEFAULT", "C"),
        ("linux", "arm64", "GLOBAL_DEFAULT", "Go"),
        ("darwin", "amd64", "GLOBAL_DEFAULT", "Go"),
    ]:
        facts = {"target.os": os_name, "target.arch": arch}
        origins = {
            key: {"origin": "tool_result", "source": "build target"} for key in facts
        }
        decision(
            a.advice("language-default", "Edit the active workspace", facts, origins),
            reason,
            value,
        )
    assert ask(b) == baseline
    assert ask(a, query={"current_instruction": "Rust"}) == instructed
    assert ask(a)["context_fingerprint"] != project_packet["context_fingerprint"]
    reject("BUDGET_TOO_SMALL", ask, a, max_content_bytes=16)
    # Every knowledge control traverses the same preference-aware task route.
    train(a)
    qualify(a, Path(__file__).with_name("relocation-warning.json"))
    goal = "Relocate the installed native package"
    valid = a.advice("control", goal, *linkage(a))
    assert [(i["revision"], i["disposition"]) for i in valid["items"]] == [
        (1, "recommended")
    ]
    decision(valid, "CONTEXT_MISSING")
    for facts, disposition in [
        ({}, "conditional"),
        ({"build.linkage": "static"}, "withheld"),
    ]:
        origins = {
            key: {"origin": "tool_result", "source": "target linkage"} for key in facts
        }
        items = a.advice("control", goal, facts, origins)["items"]
        assert len(items) == 1 and items[0]["disposition"] == disposition
        assert "statement" not in items[0]
    verify_conflict_controls(
        a, load(a.dir / "review.json")["proposal"], goal, linkage(a)
    )

    erase = dict(
        scope=a.scope,
        preference_id=family,
        user_id="maintainer",
        expected_revision=2,
        key="forget-local",
    )
    assert a.operation("delete", erase)["id"] == family
    a.call("shutdown")
    assert a.operation("delete", erase)["replayed"]
    reject("RESOURCE_DELETED", a.operation, "declare", correction)
    reject("RESOURCE_DELETED", a.operation, "declare", local)
    reject("NOT_FOUND", read, a, receipt["id"])
    decision(ask(a), "GLOBAL_DEFAULT", "Go")
    new_family = a.operation("declare", dict(local, key="new-declaration"))["id"]
    assert new_family not in (global_id, family)
    reject("NOT_FOUND", a.operation, "declare", dict(correction, key="late-correction"))
    assert ask(b) == baseline


if __name__ == "__main__":
    with tempfile.TemporaryDirectory(prefix="bigbrain-preferences-") as work:
        root, binary = Path(work), Path(sys.argv[1]).resolve()
        a = PreferenceSession(root, "A", binary, "prefs-author")
        try:
            b = PreferenceSession(root, "B", binary, "prefs-other")
            verify(a, b)
            print(
                json.dumps(
                    {
                        "passed_checks": [
                            "explicit_preference_precedence",
                            "scoped_correction_and_replay",
                            "preference_advice_controls",
                            "preference_erasure",
                        ]
                    }
                )
            )
        finally:
            a.call("shutdown")
