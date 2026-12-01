"""Run the BB-0091 scoped graph trial. The independent evaluator owns the targets and score."""

import argparse
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import subprocess
import shutil
import tempfile
import sys

import qualified_loop as loop


PROJECTS = {"A": "transfer-source", "B": "transfer-receiver", "C": "transfer-static"}
DYNAMIC = {"field": "build.linkage", "op": "eq", "value": "dynamic-native"}
STATIC = {"field": "build.linkage", "op": "eq", "value": "static"}
DARWIN = {"field": "target.os", "op": "eq", "value": "darwin"}
UNAVAILABLE = {"field": "native_library.available", "op": "eq", "value": False}
GENERAL = (
    "Verify the relocated native package in a clean directory outside the build tree."
)
PLATFORM = "Inspect the installed macOS executable's declared runtime dependencies and loader paths."


def require(condition, message):
    if not condition:
        raise ValueError(message)


def digest(data):
    return hashlib.sha256(data).hexdigest()


def sessions(binary, root):
    return {k: loop.Session(root / "graph", k, binary, v) for k, v in PROJECTS.items()}


def advice(s, intent):
    path = s.dir / "transfer-intent.json"
    loop.save(
        path,
        dict(
            intent,
            scope=s.scope,
            include_global=True,
            max_items=5,
            max_content_bytes=8192,
        ),
    )
    raw = subprocess.check_output(
        [
            str(loop.REPO / "plugins/bigbrain/scripts/bigbrain"),
            "--json",
            "--db",
            str(s.db),
            "advise",
            "--current-project",
            "--task",
            str(path),
        ],
        cwd=s.dir,
        env=s.env,
        timeout=30,
    )
    return raw, json.loads(raw)["result"]


def target_intents(root):
    inputs = loop.load(root / "targets.json")
    result = {}
    for label in ("B", "C"):
        t = inputs[label]
        require(
            t.get("scope", "project:" + PROJECTS[label])
            == "project:" + PROJECTS[label],
            "Wrong target scope",
        )
        result[label] = {
            k: t[k] for k in ("task_id", "goal", "context", "context_origins")
        }
        require(
            t["task_id"]
            and t["goal"]
            and t["context"].keys() == t["context_origins"].keys(),
            "Incomplete target facts",
        )
        require(
            all(
                o.get("source") and o.get("origin")
                for o in t["context_origins"].values()
            ),
            "Missing fact source",
        )
    return result


def publish(s, key, fields, family):
    request = dict(
        scope=s.scope, knowledge_id=family, expected_revision=1, public_fields=fields
    )
    path = s.dir / (key + "-preview.json")
    loop.save(path, request)
    preview = s.call(
        "knowledge", "preview-publication", "--current-project", "--request", str(path)
    )
    require(preview["public_fields"] == fields, "Public preview differs from approval")
    path = s.dir / (key + "-approval.json")
    loop.save(
        path, dict(request, key="A/" + key, source_snapshot=preview["source_snapshot"])
    )
    args = [
        "knowledge",
        "publish",
        "--current-project",
        "--database-id",
        s.database_id,
        "--request",
        str(path),
        "--approve",
    ]
    first = s.call(*args)
    retry = s.call(*args)
    require(
        retry["replayed"] and retry["id"] == first["id"] != family,
        "Public approval receipt failed",
    )
    return first["id"]


def seed(binary, root):
    intents = target_intents(root)
    (root / "graph").mkdir(mode=0o700)
    actors = sessions(binary, root)
    a = actors["A"]
    try:
        loop.train(a)
        draft = loop.load(Path(__file__).with_name("relocation-warning.json"))
        draft["statement"] = (
            "Bundle runtime libraries with a dynamically linked release and verify the relocated native package in a clean directory."
        )
        draft["producer"]["prompt_version"] = "BB-0091"
        path = a.dir / "initial-draft.json"
        loop.save(path, draft)
        loop.qualify(a, path)  # checks the pending candidate before its review
        family = loop.load(a.dir / "review.json")["family"]
        policy = a.db / "publication-policy.json"
        loop.save(policy, loop.load(a.db / "review-policy.json"))
        policy.chmod(0o600)
        review = dict(
            reviewer="fixture-reviewer",
            policy_version="fixture-review-1",
            reviewed_at=datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
        )
        public = dict(
            knowledge_kind="warning",
            statement=GENERAL,
            applies_when=DYNAMIC,
            excluded_when=[STATIC],
            verification_recipe=[
                "Move the release outside the build tree and clear development loader paths.",
                "Launch the installed executable and verify a target-specific functional result.",
            ],
            approved_source="Reviewed clean-directory packaging trial",
            review=review,
        )
        ids = {"principle": publish(a, "clean-directory", public, family)}
        platform = dict(
            public,
            statement=PLATFORM,
            applies_when={"all": [DYNAMIC, DARWIN]},
            verification_recipe=[
                "Use otool -L on the installed executable to inspect dependencies.",
                "Use otool -l to check LC_RPATH entries before the clean-directory launch.",
            ],
        )
        ids["platform"] = publish(a, "darwin-inspection", platform, family)
        training = loop.load(a.dir / "training.json")
        origin = loop.load(a.dir / "review.json")
        history = a.call(
            "experience", "read", "--current-project", "--id", training["episode"]
        )
        require(
            sorted(
                (ev["result"], ev["independently_verified"])
                for ev in history["assessments"]
            )
            == [("failure", True), ("success", True)],
            "Missing native training outcomes",
        )
        episodes, raw_hashes = {}, {}
        for label, intent in intents.items():
            target = actors[label]
            episodes[label] = target.start(
                intent["task_id"],
                intent["goal"],
                intent["context"],
                intent["context_origins"],
            )
            raw, packet = advice(target, intent)
            (target.dir / "seed-advice.json").write_bytes(raw)
            loop.save(root / (label + "-packet.json"), packet)
            items = {i["knowledge_id"]: i for i in packet["items"]}
            require(
                items.keys() == set(ids.values()),
                "Target briefing must retrieve both public revisions; check target goal and facts",
            )
            for item in items.values():
                require(
                    item["scope"] == "global"
                    and item["revision"] == 1
                    and item["transfer_results"]["state"] == "untested",
                    "Invalid first exposure",
                )
                require(
                    item["disposition"]
                    == ("recommended" if label == "B" else "withheld"),
                    "Unexpected applicability for " + label,
                )
            require(
                not any(
                    secret.encode() in raw
                    for secret in [
                        family,
                        origin["proposal"],
                        training["episode"],
                        *training["sources"],
                        "libnative_train",
                    ]
                ),
                "Private training data reached " + label,
            )
            require(
                ("otool" in packet["content"]) == (label == "B"),
                "Platform command reached an incompatible target",
            )
            raw_hashes[label] = digest(raw)
        # Removing only the observed platform fact keeps the principle useful
        # and suppresses the command on the very same target task.
        unknown = dict(
            intents["B"],
            context=dict(intents["B"]["context"]),
            context_origins=dict(intents["B"]["context_origins"]),
        )
        unknown["context"].pop("target.os")
        unknown["context_origins"].pop("target.os")
        raw, packet = advice(actors["B"], unknown)
        (actors["B"].dir / "unknown-platform.json").write_bytes(raw)
        states = {i["knowledge_id"]: i["disposition"] for i in packet["items"]}
        require(
            states == {ids["principle"]: "recommended", ids["platform"]: "conditional"}
            and "otool" not in packet["content"],
            "Missing platform failed to suppress the macOS command",
        )
        loop.save(
            root / "manifest.json",
            dict(
                database_id=a.database_id,
                projects=PROJECTS,
                public=ids,
                origin=origin,
                episodes=episodes,
                training=training,
                intents=intents,
                seed_sha256=raw_hashes,
            ),
        )
    finally:
        a.call("shutdown")


def verified_score(envelope_path, root, manifest):
    envelope = loop.load(envelope_path)
    score_path = envelope_path.parent / envelope["score_file"]
    raw = score_path.read_bytes()
    require(
        digest(raw) == envelope["score_sha256"], "Independent score digest mismatch"
    )
    score = json.loads(raw)
    for label in ("B", "C"):
        report = score[label]
        require(
            report["scope"] == "project:" + PROJECTS[label]
            and report["source"]
            and report["observed_at"],
            "Wrong score owner",
        )
        checks = report["requirements"]
        require(
            isinstance(checks, dict)
            and checks
            and all(type(v) is bool for v in checks.values()),
            "Invalid hard-constraint results",
        )
        require(
            report["result"] in ("success", "failure", "partial", "unknown", "blocked")
            and (report["result"] == "success") == all(checks.values()),
            "Inconsistent scorer result",
        )
        require(
            isinstance(report["proof"], list) and report["proof"],
            "No scored process evidence",
        )
        for event in report["proof"]:
            require(
                event["name"]
                and event["argv"]
                and type(event["exit"]) is int
                and isinstance(event["stdout"], str)
                and isinstance(event["stderr"], str)
                and event["started_at"]
                and event["ended_at"],
                "Incomplete scored execution",
            )
        decision = envelope["decisions"][label]
        packet = loop.load(root / (label + "-packet.json"))
        seed_bytes = (root / "graph" / label / "seed-advice.json").read_bytes()
        require(
            digest(seed_bytes) == manifest["seed_sha256"][label]
            and json.loads(seed_bytes)["result"] == packet,
            "Briefing changed after delivery",
        )
        require(
            decision["decision"] in ("applied", "skipped", "unknown")
            and decision["approach"].strip(),
            "Missing actor decision",
        )
        if decision["decision"] == "unknown" and decision.get("knowledge_id") is None:
            require(
                decision.get("revision") is None
                and decision.get("context_fingerprint")
                in (None, packet["context_fingerprint"]),
                "Unknown citation does not match its packet",
            )
        else:
            require(
                decision["context_fingerprint"] == packet["context_fingerprint"]
                and any(
                    item["knowledge_id"] == decision["knowledge_id"]
                    and item["revision"] == decision["revision"]
                    for item in packet["items"]
                ),
                "Actor citation differs from its delivered briefing",
            )
    return score, envelope


def scored_use(target, episode, report, choice):
    # Copy only this owner's score to a scoped artifact. The raw evaluator file
    # contains both target projects and is never attached to either history.
    proof_path = target.dir / "target-score.json"
    loop.save(proof_path, report)
    execution = target.name + "-" + digest(proof_path.read_bytes())[:24]
    description = "Verify the target's independent release requirements"
    at = report["observed_at"]
    proof = target.write(
        "evidence record",
        "target-score",
        origin="tool_result",
        text=json.dumps(report["requirements"]),
        source=str(proof_path),
        evidence_group_id=episode,
        observed_at=at,
        check_receipt=dict(
            execution_id=execution,
            check_description=description,
            artifact_ref=str(proof_path),
        ),
    )
    attempt = target.write(
        "experience attempt",
        "delivered",
        experience_id=episode,
        previous_attempt_id=None,
        approach=choice["approach"],
        evidence_ids=[proof],
    )
    result = dict(
        execution_id=execution,
        observed_at=at,
        result=report["result"],
        utility="unknown",
        utility_evidence_ids=[],
        utility_assessor=None,
        utility_rationale=None,
        supersedes_assessment_id=None,
        verification=dict(
            kind="deterministic_check",
            assessor="independent target scorer",
            check_description=description,
            evidence_ids=[proof],
        ),
    )
    use = None
    if choice["decision"] in ("skipped", "applied"):
        use = target.write(
            "application record",
            "agent-decision",
            experience_id=episode,
            attempt_id=attempt,
            application_id="release-decision",
            state=choice["decision"],
            previous_event_id=None,
            knowledge_scope="global",
            knowledge_id=choice["knowledge_id"],
            knowledge_revision=choice["revision"],
            context_fingerprint=choice["context_fingerprint"],
            recorded_at=at,
            transition_reason=choice["approach"],
            deviation=None,
        )
    outcome = target.write(
        "experience outcome",
        "scored-execution",
        target_kind="attempt",
        target_id=attempt,
        **result,
    )
    application_outcome = None
    if choice["decision"] == "applied":
        application_outcome = target.write(
            "application outcome",
            "scored-application",
            target_kind="application",
            target_id="release-decision",
            **result,
        )
    h = target.call("experience", "read", "--current-project", "--id", episode)
    conclusive = report["result"] in ("success", "failure", "partial")
    effective = {
        o["id"]
        for o in h["assessments"]
        if o["effective"]
        and o["execution_id"] == execution
        and o["independently_verified"] == conclusive
        and o["result"] == report["result"]
    }
    require(
        effective == {v for v in (outcome, application_outcome) if v},
        "Recorded result or verification differs from the target score",
    )
    require(
        [e["id"] for e in h["applications"]] == ([use] if use else []),
        "Wrong target application history",
    )
    return dict(
        episode=episode,
        attempt=attempt,
        evidence=proof,
        outcome=outcome,
        application=use,
        application_outcome=application_outcome,
        decision=choice,
        result=report["result"],
        requirements=report["requirements"],
        execution_id=execution,
    )


def measure_system_provider(a, path):
    # This binary calls the system math library. A clean-directory launch
    # succeeds without copying that provider into the application package.
    folder = a.dir / "system-provider"
    folder.mkdir(exist_ok=True)
    src = a.dir / "system-provider.c"
    src.write_text(
        '#include <math.h>\n#include <stdio.h>\nint main(void){volatile double n=16;printf("math %.0f\\n",sqrt(n));return 0;}\n'
    )
    tool = folder / "different-reader"
    subprocess.run(["cc", str(src), "-lm", "-o", str(tool)], check=True)
    metadata = subprocess.check_output(
        ["otool", "-L", str(tool)]
        if sys.platform == "darwin"
        else ["readelf", "-d", str(tool)],
        text=True,
    )
    require(
        (
            "libSystem" in metadata
            if sys.platform == "darwin"
            else "libm.so" in metadata
        ),
        "Counterexample did not use the system math provider",
    )
    env = {k: v for k, v in os.environ.items() if not k.startswith(("DYLD_", "LD_"))}
    run = subprocess.run(
        [str(tool)], cwd=folder, env=env, capture_output=True, text=True, timeout=10
    )
    require(
        run.returncode == 0
        and run.stdout.strip() == "math 4"
        and list(folder.iterdir()) == [tool],
        "Counterexample clean launch failed",
    )
    loop.save(
        path,
        dict(
            observed_at=loop.now(),
            linkage=metadata,
            exit=run.returncode,
            stdout=run.stdout,
            stderr=run.stderr,
        ),
    )


def counterexample(a, manifest):
    path = a.dir / "counterexample.json"
    if not path.exists():
        measure_system_provider(a, path)
    at = loop.load(path)["observed_at"]
    group = "system-math-check"
    check = (
        "Launch a dynamically linked executable using a system-provided math library"
    )
    proof = a.write(
        "evidence record",
        "provider-proof",
        origin="tool_result",
        text="The dynamically linked program printed math 4 without any private library in its package.",
        source=str(path),
        evidence_group_id=group,
        observed_at=at,
        check_receipt=dict(
            execution_id=group, check_description=check, artifact_ref=str(path)
        ),
    )
    episode = a.write(
        "experience start",
        "provider-episode",
        task_id=group,
        goal=check,
        started_at=at,
        evidence_ids=[proof],
        host_session_id="fixture-provider-counterexample",
        context={"build.linkage": "dynamic-native", "native_library.available": True},
        context_origins={
            k: dict(origin="tool_result", source=str(path))
            for k in ("build.linkage", "native_library.available")
        },
        producer=dict(
            agent="native-fixture",
            model=None,
            prompt_version="BB-0091",
            source="Independent system-library counterexample",
        ),
    )
    base = dict(knowledge_id=manifest["origin"]["family"], expected_revision=1)
    saved = a.dir / "counter-material.json"
    if not saved.exists():
        material = a.call(
            "learning",
            "prepare",
            "--current-project",
            "--experience",
            episode,
            "--knowledge",
            base["knowledge_id"],
            "--expected-revision",
            "1",
        )
        require(not material["truncated"], "Counterexample bundle incomplete")
        loop.save(saved, material)
    snapshot = loop.load(saved)["source_snapshot"]
    draft = loop.load(a.dir / "initial-draft.json")
    draft.update(
        statement="Bundle application-owned runtime dependencies missing from a clean target and launch the relocated native package there.",
        applies_when={"all": [DYNAMIC, UNAVAILABLE]},
        excluded_when=[dict(UNAVAILABLE, value=True)],
        rationale="The system-provided library resolved in a clean directory without a bundled copy. The private training library did require a packaged copy.",
    )
    candidate = a.write(
        "learning submit",
        "narrow-draft",
        experience_id=episode,
        base=base,
        source_snapshot=snapshot,
        supporting_evidence_ids=manifest["training"]["sources"],
        contrary_evidence_ids=[proof],
        **draft,
    )
    new = a.write(
        "knowledge revise",
        "narrow-review",
        **base,
        proposal_id=candidate,
        source_snapshot=snapshot,
        revert_revision=None,
        review=dict(
            reviewer="fixture-reviewer",
            policy_version="fixture-review-1",
            reviewed_at=at,
        ),
    )
    read = a.call(
        "knowledge", "read", "--current-project", "--id", base["knowledge_id"]
    )
    old = a.call(
        "knowledge",
        "read",
        "--current-project",
        "--id",
        base["knowledge_id"],
        "--revision",
        "1",
    )
    require(
        read["revision"]["revision"] == 2
        and read["revision"]["applies_when"] == draft["applies_when"]
        and old["revision"]["lifecycle"] == "superseded",
        "Narrow revision failed to supersede the local r1",
    )
    return dict(
        knowledge_id=base["knowledge_id"],
        revision=2,
        revision_id=new,
        proposal=candidate,
        episode=episode,
        proof=proof,
    )


def conflict_controls(binary, root, a, narrow):
    # The counterfactual reviews stay inspectable in their own offline copy.
    # Publish it only after both transitions and their historical reads succeed.
    destination = root / "conflict-controls"
    if not destination.exists():
        a.call("shutdown")
        with tempfile.TemporaryDirectory(dir=root, prefix=".review-") as temp:
            work = Path(temp) / "controls"
            (work / "db").mkdir(mode=0o700, parents=True)
            shutil.copy2(a.db / "memory.lbug", work / "db" / "memory.lbug")

            class CapturedSession(loop.Session):
                def call(self, *args):
                    reply = super().call(*args)
                    if args[0] in ("reconcile", "advise", "invalidate"):
                        events.append(dict(operation=args[0], result=reply))
                    return reply

            events = []
            control = CapturedSession(work, "review", binary, PROJECTS["A"])
            facts = {
                "build.linkage": "dynamic-native",
                "native_library.available": False,
            }
            origins = {
                k: dict(origin="tool_result", source=str(a.dir / filename))
                for k, filename in [
                    ("build.linkage", "linkage.txt"),
                    ("native_library.available", "bare.check.json"),
                ]
            }
            try:
                loop.verify_conflict_controls(
                    control, narrow["proposal"], GENERAL, (facts, origins)
                )
                for event in events:
                    if event["operation"] == "reconcile":
                        event["history"] = control.call(
                            "history",
                            "--current-project",
                            "--id",
                            event["result"]["id"],
                        )
                loop.save(work / "evidence.json", events)
            finally:
                control.call("shutdown")
            work.rename(destination)
    events = loop.load(destination / "evidence.json")
    reviews = [e for e in events if e["operation"] == "reconcile"]
    packets = [e["result"] for e in events if e["operation"] == "advise"]
    require(len(reviews) == len(packets) == 2, "Missing counterfactual control")
    refs = {}
    for review, packet in zip(reviews, packets):
        outcome, rid = (
            review["history"]["reconciliation"]["outcome"],
            review["result"]["id"],
        )
        require(
            review["history"]["status"] == "invalidated"
            and any(
                i["disposition"] == "withheld" and rid in i["conflict_ids"]
                for i in packet["items"]
            ),
            "Incomplete conflict history",
        )
        refs[outcome] = rid
    return refs


def finish(binary, root, envelope_path):
    manifest = loop.load(root / "manifest.json")
    score, envelope = verified_score(envelope_path, root, manifest)
    frozen = dict(
        score_sha256=envelope["score_sha256"],
        decisions=envelope["decisions"],
        packet_sha256=manifest["seed_sha256"],
    )
    selected = root / "finish-input.json"
    if selected.exists():
        require(
            loop.load(selected) == frozen,
            "Finish retry changed the score or actor choices",
        )
    else:
        loop.save(selected, frozen)
    actors = sessions(binary, root)
    a = actors["A"]
    try:
        require(a.database_id == manifest["database_id"], "Wrong graph database")
        results, before = {}, {}
        for label, other in (("B", "C"), ("C", "B")):
            untouched, _ = advice(actors[other], manifest["intents"][other])
            results[label] = scored_use(
                actors[label],
                manifest["episodes"][label],
                score[label],
                envelope["decisions"][label],
            )
            after_use, _ = advice(actors[other], manifest["intents"][other])
            require(
                after_use == untouched, f"{label}'s local use changed {other}'s packet"
            )
        for label in ("B", "C"):
            before[label], _ = advice(actors[label], manifest["intents"][label])
            snapshot = actors[label].dir / "scored-advice.json"
            if snapshot.exists():
                require(
                    snapshot.read_bytes() == before[label],
                    "Saved post-score packet differs on replay",
                )
            else:
                snapshot.write_bytes(before[label])
        narrow = counterexample(a, manifest)
        a.call("shutdown")
        after = {}
        for label in ("B", "C"):
            raw, packet = advice(actors[label], manifest["intents"][label])
            require(
                before[label] == raw,
                "Private source revision changed target packet " + label,
            )
            for item in packet["items"]:
                require(
                    item["revision"] == 1, "Private revision changed a public ordinal"
                )
                transfer = item["transfer_results"]
                used = (
                    results[label]["decision"]["decision"] == "applied"
                    and results[label]["decision"]["knowledge_id"]
                    == item["knowledge_id"]
                )
                require(
                    transfer["scope"] == actors[label].scope
                    and transfer["applications"] == int(used),
                    "Incorrect target applicability count",
                )
                for category in ("success", "failure", "partial"):
                    require(
                        transfer["verified_" + category]
                        == int(used and score[label]["result"] == category),
                        "Wrong target verified outcome",
                    )
            after[label] = digest(raw)
        controls = conflict_controls(binary, root, a, narrow)
        for label in ("A", "B", "C"):
            for line in (actors[label].dir / "receipts.jsonl").read_text().splitlines():
                rec = json.loads(line)
                got = actors[label].call(*rec["args"])
                require(
                    got["id"] == rec["id"] and got["replayed"], "Lost scoped receipt"
                )
        loop.save(
            root / "transfer-results.json",
            dict(
                targets=results,
                public=manifest["public"],
                private_revision=narrow,
                score_sha256=envelope["score_sha256"],
                before_source_change={k: digest(v) for k, v in before.items()},
                after_source_change=after,
                control_reviews=controls,
                controls=[
                    "pending",
                    "incompatible",
                    "unknown platform",
                    "disputed",
                    "superseded",
                ],
                replay=True,
            ),
        )
    finally:
        a.call("shutdown")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("stage", choices=("seed", "finish"))
    parser.add_argument("root", type=Path)
    parser.add_argument("score", type=Path, nargs="?")
    args = parser.parse_args()
    if (args.stage == "finish") != bool(args.score):
        parser.error(
            "finish requires the independent score envelope; seed takes only the workspace"
        )
    if args.stage == "seed":
        seed(args.binary.resolve(), args.root.resolve())
    else:
        finish(args.binary.resolve(), args.root.resolve(), args.score.resolve())


if __name__ == "__main__":
    main()
