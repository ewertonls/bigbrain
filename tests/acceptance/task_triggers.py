"""Exercise opt-in host events against native advice and verifier-backed outcomes."""

import argparse
import json
import select
import subprocess
import tempfile
import time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from threading import Barrier
from uuid import uuid4

from explorer_learning import viewer
from qualified_loop import (
    Session,
    linkage,
    load,
    now,
    qualify,
    save,
    train,
    verify_conflict_controls,
)


class TriggerSession(Session):
    def __init__(self, root, binary, name="trigger-session"):
        super().__init__(root, name, binary)
        self.durations = []

    def intent(
        self, task, facts, origins, goal="Relocate the installed native package"
    ):
        return {
            "scope": self.scope,
            "include_global": False,
            "task_id": task,
            "goal": goal,
            "context": facts,
            "context_origins": origins,
            "max_content_bytes": 7900,
            "max_items": 5,
        }

    def explicit(self, request, *, hook_budget=False):
        if hook_budget:
            reserve = len("BigBrain task advice\n") + 64 + 1
            request = dict(
                request, max_content_bytes=request["max_content_bytes"] - reserve
            )
        path = self.dir / "trigger-intent.json"
        save(path, request)
        return self.call("advise", "--current-project", "--task", str(path))

    def event(self, prompt, name="UserPromptSubmit", **changes):
        if "prompt_id" not in changes:
            changes.setdefault("turn_id", str(uuid4()))
        return {
            "session_id": self.name,
            "cwd": str(self.dir),
            "hook_event_name": name,
            "prompt": prompt,
        } | changes

    def hook(self, event):
        began = time.monotonic()
        output = subprocess.run(
            [self.binary, "--db", self.db, "plugin", "hook"],
            input=json.dumps(event),
            cwd=self.dir,
            env=self.env,
            capture_output=True,
            text=True,
            check=True,
            timeout=3,
        )
        elapsed = time.monotonic() - began
        assert elapsed < 2, (elapsed, event["hook_event_name"])
        self.durations.append(elapsed)
        return json.loads(output.stdout)

    def compare_task(self, request):
        native = self.explicit(request, hook_budget=True)
        event = self.event(marked("task", request))
        actual = self.hook(event)
        expected = task_context(native)
        assert actual == expected, (actual, expected)
        assert (
            len(actual["hookSpecificOutput"]["additionalContext"].encode())
            <= request["max_content_bytes"]
        )
        assert self.hook(event) == {}, "ordinary duplicate emitted context"
        assert self.hook(self.event(event["prompt"], prompt_id=str(uuid4()))) == {}, (
            "unchanged material reemitted for a fresh delivery"
        )
        return native

    def advice(self, task, goal, facts, origins):
        # qualify() uses this while the only candidate is pending;
        # verify_conflict_controls() uses it while each dispute is active.
        return self.compare_task(self.intent(task, facts, origins, goal))

    def concurrent(self, event, expected):
        workers = 6
        barrier = Barrier(workers)

        def deliver(_):
            barrier.wait(timeout=8)
            return self.hook(event)

        with ThreadPoolExecutor(max_workers=workers) as pool:
            packets = list(pool.map(deliver, range(workers)))
        assert packets.count(expected) == 1 and packets.count({}) == workers - 1, (
            packets
        )
        assert self.hook(event) == {}, "fresh process forgot the delivery"


def marked(kind, body):
    return "BigBrain " + kind + "\n" + json.dumps(body)


def context(text):
    assert len(text.encode()) <= 8192
    return {
        "hookSpecificOutput": {
            "hookEventName": "UserPromptSubmit",
            "additionalContext": text,
        }
    }


def task_context(native):
    return context(
        "BigBrain task advice\n"
        + native["context_fingerprint"]
        + "\n"
        + native["content"]
    )


def interrupt_input(s, event):
    start = time.monotonic()
    with subprocess.Popen(
        [s.binary, "--db", s.db, "plugin", "hook"],
        cwd=s.dir,
        env=s.env,
        stdin=subprocess.PIPE,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
    ) as child:
        child.stdin.write(json.dumps(event).encode()[:-1])
        child.stdin.flush()
        # Host left the command's stdin open partway through an event.
        readable, _, _ = select.select([child.stdout], [], [], 2)
        assert readable, "partial stdin prevented the hook from releasing the host"
        assert json.loads(child.stdout.readline()) == {}
        elapsed = time.monotonic() - start
        assert elapsed < 2, elapsed
        s.durations.append(elapsed)
        child.wait(timeout=1)
        assert child.returncode == 0 and not child.stdout.read()


def inspected(s, episode):
    return s.call("experience", "inspect", "--current-project", "--id", episode)


def prepared(s, episode):
    return s.call("learning", "prepare", "--current-project", "--experience", episode)


def outcomes(s, api, episode):
    timeline = inspected(s, episode)
    verified = next(
        row for row in timeline["assessments"] if row["execution_id"] == "fixed"
    )
    assert verified["effective"] and verified["independently_verified"]
    body = {"scope": s.scope, "experience_id": episode, "assessment_id": verified["id"]}
    event = s.event(marked("result", body))
    assert s.hook(event) == {}, "result preparation was enabled without opt-in"
    policy = api("policy", {"setting": "prepare_result", "enabled": True})
    assert (
        policy["policy"]["prepare_result"]
        and policy["prepare_result_state"] == "enabled"
    )
    assert s.hook(s.event(marked("result", body), "Stop")) == {}
    assert s.hook(s.event(marked("result", dict(body, experience_id="missing")))) == {}

    bundle = prepared(s, episode)
    expected = dict(
        **body,
        execution_id=verified["execution_id"],
        result=verified["result"],
        target_id=verified["target_id"],
        target_kind=verified["target_kind"],
        source_snapshot=bundle["source_snapshot"],
    )
    packet = s.hook(event)
    text = packet["hookSpecificOutput"]["additionalContext"]
    prefix = "BigBrain verified result\n"
    assert text.startswith(prefix) and json.loads(text[len(prefix) :]) == expected, (
        packet
    )
    assert packet == context(text) and s.hook(event) == {}
    assert inspected(s, episode) == timeline and prepared(s, episode) == bundle

    # A new unverified assertion changes the material but cannot itself authorize a trigger.
    self_report = s.write(
        "experience outcome",
        "unverified-assertion",
        target_kind="experience",
        target_id=episode,
        execution_id="unverified",
        result="success",
        verification={
            "kind": "agent_assertion",
            "assessor": "producer",
            "check_description": "Claimed success.",
            "evidence_ids": [],
        },
        observed_at=now(),
        supersedes_assessment_id=None,
        utility="unknown",
        utility_evidence_ids=[],
        utility_assessor=None,
        utility_rationale=None,
    )
    assert (
        s.hook(s.event(marked("result", dict(body, assessment_id=self_report)))) == {}
    )
    refreshed = prepared(s, episode)
    assert refreshed["source_snapshot"] != bundle["source_snapshot"]
    assert s.hook(event) == {}, (
        "a previously delivered event picked up a later snapshot"
    )
    new_event = s.event(marked("result", body), prompt_id=str(uuid4()))
    renewed = s.hook(new_event)
    replay_text = renewed["hookSpecificOutput"]["additionalContext"]
    assert replay_text.startswith(prefix)
    assert json.loads(replay_text[len(prefix) :]) == dict(
        expected, source_snapshot=refreshed["source_snapshot"]
    )
    assert renewed == context(replay_text) and s.hook(new_event) == {}
    assert prepared(s, episode) == refreshed


def verify(s, api):
    train(s)
    training = load(s.dir / "training.json")
    episode, goal = training["episode"], "Relocate the installed native package"
    facts, origins = linkage(s)
    request = s.intent("release", facts, origins, goal)
    event = s.event(marked("task", request))
    assert s.explicit(request)["items"] == []
    defaults = api("automation", {})
    assert (
        defaults["policy_source"] == "default"
        and defaults["task_intent_state"] == "disabled"
    )
    assert (
        defaults["prepare_result_state"] == "disabled"
        and defaults["authorized_pending"] == 0
    )
    assert s.hook(event) == {}, "task briefing was enabled without opt-in"
    policy = api("policy", {"setting": "task_intent", "enabled": True})
    assert policy["policy"]["task_intent"] and policy["policy_source"] == "session"
    assert policy["authorized_pending"] == 0 and policy["hook_retry_limit"] == 1
    for invalid in [
        s.event("Please relocate the installed package"),
        {key: value for key, value in event.items() if key != "turn_id"},
        s.event(marked("task", request), turn_id="native-turn", prompt_id="other-host"),
        s.event(marked("task", request), "FutureIntent"),
        s.event(marked("task", dict(request, scope="project:other"))),
        s.event(marked("task", dict(request, task_id=""))),
        s.event(marked("task", {k: v for k, v in request.items() if k != "task_id"})),
        s.event(marked("task", request), session_id="unbound"),
    ]:
        assert s.hook(invalid) == {}, invalid
    initial = s.compare_task(request)
    assert initial["items"] == []

    fixture = Path(__file__).with_name("relocation-warning.json")
    qualify(s, fixture)
    reviewed = load(s.dir / "review.json")
    family = reviewed["family"]
    active = s.compare_task(request)
    assert [
        (item["knowledge_id"], item["revision"], item["disposition"])
        for item in active["items"]
    ] == [(family, 1, "recommended")]
    assert active["context_fingerprint"] != initial["context_fingerprint"]

    verify_conflict_controls(s, reviewed["proposal"], goal, (facts, origins))

    base = {"knowledge_id": family, "expected_revision": 1}
    snapshot = s.call(
        "learning",
        "prepare",
        "--current-project",
        "--experience",
        episode,
        "--knowledge",
        family,
        "--expected-revision",
        "1",
    )["source_snapshot"]
    definition = load(fixture)
    definition["applies_when"] = {
        "all": [
            definition["applies_when"],
            {"field": "target.os", "op": "eq", "value": "linux"},
        ]
    }
    proposal = s.write(
        "learning submit",
        "amend-proposal",
        experience_id=episode,
        supporting_evidence_ids=training["sources"],
        contrary_evidence_ids=[],
        source_snapshot=snapshot,
        base=base,
        **definition,
    )
    s.write(
        "knowledge revise",
        "approve-amendment",
        proposal_id=proposal,
        revert_revision=None,
        source_snapshot=snapshot,
        review={
            "reviewer": "fixture-reviewer",
            "policy_version": "fixture-review-1",
            "reviewed_at": now(),
        },
        **base,
    )
    for context_facts, disposition in [
        (facts, "conditional"),
        ({"build.linkage": "static", "target.os": "linux"}, "withheld"),
        (dict(facts, **{"target.os": "linux"}), "recommended"),
    ]:
        sites = {
            key: origins.get(
                key, {"origin": "user_statement", "source": "Target manifest"}
            )
            for key in context_facts
        }
        changed = s.intent("release", context_facts, sites, goal)
        packet = s.compare_task(changed)
        (item,) = packet["items"]
        assert (item["knowledge_id"], item["revision"], item["disposition"]) == (
            family,
            2,
            disposition,
        )
        assert ("statement" in item) == (disposition == "recommended")
        assert packet["context_fingerprint"] != active["context_fingerprint"]

    small = s.compare_task(
        dict(changed, task_id="narrow-budget", max_content_bytes=256)
    )
    assert small["content_bytes"] < 256
    before, original = inspected(s, episode), prepared(s, episode)
    assert not before["applications"]
    retry = dict(changed, task_id="interrupted")
    interrupted = s.event(marked("task", retry))
    interrupt_input(s, interrupted)
    s.concurrent(interrupted, task_context(s.explicit(retry, hook_budget=True)))
    assert inspected(s, episode) == before and prepared(s, episode) == original

    outcomes(s, api, episode)
    paused_state = api("policy", {"setting": "paused", "enabled": True})
    assert (
        paused_state["task_intent_state"]
        == paused_state["prepare_result_state"]
        == "paused"
    )
    paused = dict(changed, task_id="paused")
    assert s.hook(s.event(marked("task", paused))) == {}
    assert s.explicit(paused)["items"][0]["disposition"] == "recommended"
    api("policy", {"setting": "paused", "enabled": False})
    api("policy", {"setting": "task_intent", "enabled": False})
    assert s.hook(s.event(marked("task", paused))) == {}
    api("policy", {"setting": "task_intent", "enabled": True})
    stopped = dict(changed, task_id="stopped")
    s.call("shutdown")
    assert s.hook(s.event(marked("task", stopped))) == {}
    assert api("status")["daemon"]["state"] == "stopped"
    s.compare_task(
        stopped
    )  # Explicit path can start the daemon; hook can then deliver.
    print(
        "Native hooks preserved pending, disputed, superseded, compatible and conditional guidance; "
        "duplicate and interrupted delivery added no assessment, application or support."
    )
    print(
        json.dumps(
            {
                "hook_processes": len(s.durations),
                "max_hook_ms": round(max(s.durations) * 1000),
            }
        )
    )


def saturate(s):
    with viewer(s, s.dir) as (_, api):
        api("policy", {"setting": "task_intent", "enabled": True})
        facts = {"build.linkage": "dynamic-native", "target.os": "linux"}
        origins = {
            k: {"origin": "user_statement", "source": "capacity fixture"} for k in facts
        }
        for index in range(64):
            task = s.intent(f"cap-{index}", facts, origins)
            event = s.event(marked("task", task))
            response = s.hook(event)
            assert response.get("hookSpecificOutput", {}).get("additionalContext"), (
                index,
                response,
            )
        assert api("automation", {})["task_delivery_limit_reached"]
        assert s.hook(event) == {}, "saturation forgot the last receipt"
        overflow = s.intent("cap-overflow", facts, origins)
        assert s.hook(s.event(marked("task", overflow))) == {}
        assert s.explicit(overflow)["items"][0]["disposition"] == "recommended"
    print(
        "Session emitted at most 64 unique deliveries; replay stayed silent and explicit guidance remained available."
    )


def exercise_pending_handoffs(s, marker):
    def handoff(operation, *args, body=None):
        process = subprocess.run(
            [
                s.binary,
                "--db",
                s.db,
                "--json",
                "handoff",
                operation,
                "--session",
                s.name,
                *args,
            ],
            input=json.dumps(body) if body else None,
            env=s.env,
            cwd=s.dir,
            text=True,
            capture_output=True,
            check=False,
            timeout=10,
        )
        envelope = json.loads(process.stdout)
        assert (process.returncode != 0) == ("error" in envelope), envelope
        return envelope

    def stage(text):
        return handoff(
            "stage",
            body={
                "producer": "trigger fixture",
                "memory": {
                    "type": "decision",
                    "text": text,
                    "source": "Original database review",
                },
            },
        )["result"]["id"]

    def save_review(id, *args):
        return handoff("save", "--id", id, "--revision", "1", *args)

    seed = stage("Previous confirmed handoff")
    assert save_review(seed)["result"]["status"] == "saved"
    first = stage(marker)
    # An explicit save freezes the write before the daemon rejects its conflicting key.
    s.call(
        "record",
        "--current-project",
        "--key",
        first + "/decision",
        "--type",
        "decision",
        "--text",
        "A different saved intent.",
        "--source",
        "Original database review",
    )
    assert save_review(first)["error"]["code"] == "IDEMPOTENCY_CONFLICT"
    second = stage("Another authorized decision")
    (pointer,) = Path(s.env["BIGBRAIN_CODEX_STATE"]).glob("latest-*.json")
    backup = pointer.with_suffix(".backup")
    pointer.rename(backup)
    pointer.mkdir()
    try:
        assert "error" in save_review(second)
    finally:
        pointer.rmdir()
        backup.rename(pointer)

    def statuses():
        return {row["id"]: row["status"] for row in handoff("list")["result"]}

    prior = statuses()
    assert (prior[first], prior[second]) == ("uncertain", "partial")
    for name in ("Stop", "PreCompact"):
        assert s.hook(s.event("", name)) == {}
    after = statuses()
    assert after[second] == "saved" and after[first] == "uncertain", after

    legacy = stage("Reviewed handoff from a previous build")
    pointer.rename(backup)
    pointer.mkdir()
    try:
        assert "error" in save_review(legacy)
    finally:
        pointer.rmdir()
        backup.rename(pointer)
    (drafts_file,) = Path(s.env["BIGBRAIN_CODEX_STATE"]).glob("drafts-*.json")
    drafts = load(drafts_file)
    manifest = next(d["manifest"] for d in drafts if d["id"] == legacy)
    original_ids = manifest["ids"]
    assert (
        original_ids
        and all(original_ids)
        and manifest.pop("database_id") == s.database_id
    )
    save(drafts_file, drafts)
    assert s.hook(s.event("", "Stop")) == {}
    assert statuses()[legacy] == "partial"
    assert save_review(legacy)["error"]["code"] == "REVIEW_REQUIRED"
    assert (
        save_review(legacy, "--database-id", "wrong-database")["error"]["code"]
        == "DATABASE_MISMATCH"
    )
    s.call("shutdown")
    saved = save_review(legacy, "--database-id", s.database_id)["result"]
    assert saved["status"] == "saved" and saved["manifest"]["ids"] == original_ids
    replay = save_review(legacy)["result"]
    assert replay == saved
    print(
        "Legacy retry required the original database ID and recovered its acknowledgements across restart."
    )


def replaced_database(source, destination):
    # The fresh source session authorizes its own database. The replacement
    # already contains the qualified revision and checked execution from verify().
    with viewer(source, source.dir) as (_, api):
        for setting in ("task_intent", "prepare_result"):
            api("policy", {"setting": setting, "enabled": True})
    marker = "OriginalBankHandoffMarker"
    exercise_pending_handoffs(source, marker)

    episode = load(destination.dir / "training.json")["episode"]
    checked = next(
        o
        for o in inspected(destination, episode)["assessments"]
        if o["execution_id"] == "fixed" and o["effective"]
    )
    source.call("shutdown")
    destination.call("shutdown")
    original = source.db.with_name("original-db")
    source.db.rename(original)
    destination.db.rename(source.db)
    try:
        facts = {"build.linkage": "dynamic-native", "target.os": "linux"}
        origins = {
            name: {"origin": "user_statement", "source": "Release request"}
            for name in facts
        }
        request = source.intent("replacement", facts, origins)
        assert source.explicit(request)["items"][0]["disposition"] == "recommended"
        assert (
            source.call("status")["database_id"]
            == destination.database_id
            != source.database_id
        )
        result = {
            "scope": source.scope,
            "experience_id": episode,
            "assessment_id": checked["id"],
        }
        crossed = {
            "task advice": bool(source.hook(source.event(marked("task", request)))),
            "verified outcome": bool(
                source.hook(source.event(marked("result", result)))
            ),
        }
        for event_name in ("PreCompact", "Stop"):
            assert source.hook(source.event("", event_name)) == {}
        matches = source.call(
            "query", "--current-project", "--text", marker, "--mode", "text"
        )["matches"]
        crossed["handoff write"] = any(m["text"] == marker for m in matches)
        assert not any(crossed.values()), crossed
        with viewer(source, source.dir) as (_, api):
            disabled = api("automation", {})
            assert (
                disabled["task_intent_state"]
                == disabled["prepare_result_state"]
                == "database_unavailable"
            )
            fresh = api("policy", {"setting": "task_intent", "enabled": True})
            assert (
                fresh["policy"]["task_intent"] and not fresh["policy"]["prepare_result"]
            )
        source.compare_task(request)
        assert source.hook(source.event(marked("result", result))) == {}
    finally:
        source.call("shutdown")
        source.db.rename(destination.db)
        original.rename(source.db)
    print(
        "Replacement database received no previous handoff and exposed no task or verified result through an earlier opt-in."
    )


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="bigbrain-trigger-") as root:
        session = TriggerSession(Path(root).resolve(), args.binary.resolve())
        try:
            with viewer(session, session.dir) as (_, api):
                verify(session, api)
            saturate(
                TriggerSession(
                    Path(root).resolve(), args.binary.resolve(), "saturation-session"
                )
            )
            isolated = Path(root).resolve() / "original-binding"
            isolated.mkdir()
            replaced_database(
                TriggerSession(isolated, args.binary.resolve(), "bound-source"), session
            )
        finally:
            session.call("shutdown")


if __name__ == "__main__":
    main()
