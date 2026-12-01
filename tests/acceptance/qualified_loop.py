"""Native two-session acceptance, using the packaged launcher and disposable state."""

import argparse
import datetime
import json
import os
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

PROJECT = "qualified-loop"
SCOPE = "project:" + PROJECT
CHECK = "Launch the relocated executable and compare its output"
REPO = Path(__file__).resolve().parents[2]


def save(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n")


def load(path):
    return json.loads(path.read_text())


def now():
    return datetime.datetime.now(datetime.timezone.utc).isoformat()


class Session:
    def __init__(self, root, name, binary, project=PROJECT):
        self.dir = root / name
        self.dir.mkdir(exist_ok=True)
        self.db = root / "db"
        self.binary = binary
        self.name = name
        self.scope = "project:" + project
        plugin = self.dir / "plugin"
        plugin.mkdir(exist_ok=True)
        (plugin / "executable.path").write_text(str(binary) + "\n")
        self.env = dict(
            os.environ,
            PLUGIN_DATA=str(plugin),
            BIGBRAIN_CODEX_STATE=str(self.dir / "host-state"),
            CODEX_THREAD_ID=os.environ.get("LOOP_HOST_SESSION", "fixture-" + name),
            BIGBRAIN_VECTOR_INDEX="off",
        )
        # An enclosing user checkout must never become the fixture project.
        for key in ("GIT_DIR", "GIT_COMMON_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"):
            self.env.pop(key, None)
        subprocess.run(["git", "init", "--quiet"], cwd=self.dir, env=self.env, check=True)
        self.call("project", "init", project)
        self.call("query", "--current-project", "--id", "fixture-preflight")
        self.database_id = self.call("status")["database_id"]

    def call(self, *args):
        proc = subprocess.run(
            [
                str(REPO / "plugins/bigbrain/scripts/bigbrain"),
                "--json",
                "--db",
                str(self.db),
                *args,
            ],
            cwd=self.dir,
            env=self.env,
            check=False,
            capture_output=True,
            text=True,
            timeout=30,
        )
        if proc.returncode:
            raise RuntimeError(f"{args}: {proc.stdout} {proc.stderr}")
        return json.loads(proc.stdout)["result"]

    def write(self, operation, key, **fields):
        req = self.dir / (key + ".request.json")
        body = dict(scope=self.scope, key=self.name + "/" + key, **fields)
        if req.exists() and load(req) != body:
            raise ValueError("Saved request already exists with different content: " + str(req))
        save(req, body)
        args = [
            *operation.split(),
            "--current-project",
            "--database-id",
            self.database_id,
            "--request",
            str(req),
        ]
        result = self.call(*args)
        with (self.dir / "receipts.jsonl").open("a") as f:
            f.write(json.dumps({"args": args, "id": result["id"]}) + "\n")
        return result["id"]

    def start(self, task, goal, facts, origins, *, key="start"):
        return self.write(
            "experience start",
            key,
            task_id=task,
            goal=goal,
            context=facts,
            context_origins=origins,
            producer={
                "agent": "native-fixture",
                "model": None,
                "prompt_version": "1",
                "source": "release request",
            },
            started_at=now(),
            evidence_ids=[],
            host_session_id=self.env["CODEX_THREAD_ID"],
        )

    def advice(self, task, goal, facts, origins):
        path = self.dir / "intent.json"
        save(
            path,
            {
                "scope": self.scope,
                "include_global": False,
                "task_id": task,
                "goal": goal,
                "context": facts,
                "context_origins": origins,
                "max_content_bytes": 8192,
                "max_items": 5,
            },
        )
        return self.call("advise", "--current-project", "--task", str(path))

    def check(self, tool, suffix, group, expected):
        # The process runs outside the build tree with only the packaged dependencies.
        env = {k: v for k, v in os.environ.items() if not k.startswith(("DYLD_", "LD_"))}
        proc = subprocess.run(
            [str(tool)],
            cwd=tool.parent,
            env=env,
            capture_output=True,
            text=True,
            timeout=10,
            check=False,
        )
        artifact = self.dir / (suffix + ".check.json")
        receipt = {
            "execution": suffix,
            "executable": tool.name,
            "exit_code": proc.returncode,
            "stdout": proc.stdout.strip(),
            "stderr": proc.stderr,
        }
        save(artifact, receipt)
        success = proc.returncode == 0 and receipt["stdout"] == expected
        observed = now()
        proof = self.write(
            "evidence record",
            suffix + "-proof",
            origin="tool_result",
            source=str(artifact),
            text=f"{tool.name} exit {proc.returncode}: "
            + (receipt["stdout"] if success else proc.stderr[:900]),
            evidence_group_id=group,
            observed_at=observed,
            check_receipt={
                "execution_id": suffix,
                "check_description": CHECK,
                "artifact_ref": str(artifact),
            },
        )
        return {
            "execution_id": suffix,
            "observed_at": observed,
            "result": "success" if success else "failure",
            "utility": "unknown",
            "utility_evidence_ids": [],
            "supersedes_assessment_id": None,
            "utility_assessor": None,
            "utility_rationale": None,
            "verification": {
                "kind": "deterministic_check",
                "assessor": "native runner",
                "check_description": CHECK,
                "evidence_ids": [proof],
            },
        }


def compile_tool(directory, name):
    build = directory / "build"
    mac = sys.platform == "darwin"
    lib = "libnative_" + name + (".dylib" if mac else ".so")
    if fixtures := os.environ.get("BIGBRAIN_ACCEPTANCE_FIXTURE_TOOLS"):
        source = Path(fixtures) / name
        build.mkdir()
        for item in (name, lib):
            shutil.copy2(source / "build" / item, build / item)
        shutil.copyfile(source / "linkage.txt", directory / "linkage.txt")
        return lib
    build.mkdir()
    (build / "library.c").write_text(f'const char *answer(void) {{ return "{name} ready"; }}\n')
    (build / "main.c").write_text(
        "#include <stdio.h>\nextern const char *answer(void);\nint main(void){puts(answer());return 0;}\n"
    )
    flags = (
        ["-dynamiclib", "-Wl,-install_name,@rpath/" + lib]
        if mac
        else ["-shared", "-fPIC", "-Wl,-soname," + lib]
    )
    subprocess.run(["cc", *flags, "library.c", "-o", lib], cwd=build, check=True)
    subprocess.run(
        [
            "cc",
            "main.c",
            "-L.",
            "-lnative_" + name,
            "-Wl,-rpath," + ("@loader_path" if mac else "$ORIGIN") + "/../lib",
            "-o",
            name,
        ],
        cwd=build,
        check=True,
    )
    inspection = subprocess.check_output(
        ["otool", "-L", name] if mac else ["readelf", "-d", name], cwd=build, text=True
    )
    assert lib in inspection
    (directory / "linkage.txt").write_text(inspection)
    return lib


def compile_static_target(build):
    subprocess.run(["cc", "-c", "library.c", "-o", "static.o"], cwd=build, check=True)
    subprocess.run(["ar", "rcs", "libtarget.a", "static.o"], cwd=build, check=True)
    subprocess.run(["cc", "main.c", "libtarget.a", "-o", "static-target"], cwd=build, check=True)
    inspection = subprocess.check_output(
        ["otool", "-L", "static-target"]
        if sys.platform == "darwin"
        else ["readelf", "-d", "static-target"],
        cwd=build,
        text=True,
    )
    (build / "static-linkage.txt").write_text(inspection)


def install_tool(s, name, lib, bundle, suffix):
    staging = s.dir / ("stage-" + suffix)
    (staging / "bin").mkdir(parents=True)
    shutil.copy2(s.dir / "build" / name, staging / "bin" / name)
    if bundle:
        (staging / "lib").mkdir()
        shutil.copy2(s.dir / "build" / lib, staging / "lib" / lib)
    installed = s.dir / ("installed-" + suffix)
    staging.rename(installed)
    return installed / "bin" / name


def linkage(s):
    return {"build.linkage": "dynamic-native"}, {
        "build.linkage": {"origin": "tool_result", "source": str(s.dir / "linkage.txt")}
    }


def train(s):
    lib = compile_tool(s.dir, "train")
    episode = s.start(
        "release-train", "Relocate the training application with its native dependency", *linkage(s)
    )
    previous, sources = None, []
    for suffix, approach, bundle in [
        ("bare", "Install the executable alone", False),
        ("fixed", "Include the native dependency at its loader-relative path", True),
    ]:
        run = s.check(install_tool(s, "train", lib, bundle, suffix), suffix, episode, "train ready")
        observed = load(s.dir / (suffix + ".check.json"))
        assert (run["result"] == "success") == bundle
        if not bundle:
            assert lib in observed["stderr"] and observed["exit_code"] != 0
        # Attempt assessments cite an original already attached to that attempt.
        # Record the completed approach with the observed check, then assess it.
        checked = s.write(
            "experience attempt",
            suffix + "-checked",
            experience_id=episode,
            approach=approach,
            previous_attempt_id=previous,
            evidence_ids=run["verification"]["evidence_ids"],
        )
        s.write(
            "experience outcome",
            suffix + "-result",
            target_kind="attempt",
            target_id=checked,
            **run,
        )
        previous = checked
        sources.extend(run["verification"]["evidence_ids"])
    material = s.call("learning", "prepare", "--current-project", "--experience", episode)
    save(s.dir / "bundle.json", material)
    save(s.dir / "training.json", {"episode": episode, "sources": sources})
    assert not material["truncated"]
    print(
        json.dumps(
            {
                "episode": episode,
                "checks": [load(s.dir / (k + ".check.json")) for k in ("bare", "fixed")],
                "source_snapshot": material["source_snapshot"],
            }
        )
    )


def qualify(s, draft):
    training, material = load(s.dir / "training.json"), load(s.dir / "bundle.json")
    candidate = load(draft)
    proposal = s.write(
        "learning submit",
        "proposal",
        experience_id=training["episode"],
        source_snapshot=material["source_snapshot"],
        base=None,
        supporting_evidence_ids=training["sources"],
        contrary_evidence_ids=[],
        **candidate,
    )
    before = s.advice("pending", "Relocate the installed native package", *linkage(s))
    assert not before["items"]
    policy = s.db / "review-policy.json"
    save(
        policy,
        {
            "policy_version": "fixture-review-1",
            "grants": [
                {
                    "scope": s.scope,
                    "reviewer": "fixture-reviewer",
                    "reviewer_origin": "authorized_agent",
                    "knowledge_kinds": [candidate["knowledge_kind"]],
                }
            ],
        },
    )
    policy.chmod(0o600)
    family = s.write(
        "learning review",
        "approve",
        proposal_id=proposal,
        source_snapshot=material["source_snapshot"],
        expected_review_id=None,
        decision="accept",
        rationale="The standalone launch failed and the corrected package with its dependency passed the same check.",
        reviewer="fixture-reviewer",
        policy_version="fixture-review-1",
        reviewed_at=now(),
    )
    save(s.dir / "review.json", {"family": family, "proposal": proposal})
    print(json.dumps({"family": family, "revision": 1}))


def brief(s):
    lib = compile_tool(s.dir, "target")
    goal = "Relocate the target executable and test its installed native package"
    facts, origins = linkage(s)
    episode = s.start("release-target", goal, facts, origins)
    packet = s.advice("release-target", goal, facts, origins)
    assert (
        len(packet["items"]) == 1
        and packet["items"][0]["disposition"] == "recommended"
        and "RETRIEVAL_FALLBACK" in packet["reasons"]
    )
    assert packet["items"][0]["applies_when"]["field"] == "build.linkage"
    save(
        s.dir / "brief.json",
        {"episode": episode, "goal": goal, "library": lib, "packet": packet, "received_at": now()},
    )
    print(packet["content"])


def apply(s, decision):
    brief = load(s.dir / "brief.json")
    choice = load(decision)
    selected = brief["packet"]["items"][0]
    assert (
        choice["knowledge_id"] == selected["knowledge_id"]
        and choice["revision"] == selected["revision"]
    )
    assert isinstance(choice["bundle_dependency"], bool)
    applied = choice["bundle_dependency"]
    attempt = s.write(
        "experience attempt",
        "chosen",
        experience_id=brief["episode"],
        approach=choice["approach"],
        evidence_ids=[],
        previous_attempt_id=None,
    )
    app = {
        "experience_id": brief["episode"],
        "attempt_id": attempt,
        "knowledge_id": selected["knowledge_id"],
        "knowledge_revision": selected["revision"],
        "context_fingerprint": brief["packet"]["context_fingerprint"],
        "previous_event_id": None,
        "deviation": None,
    }
    # Two control decisions measure exposure and skipping. The actual
    # decision records what the caller chose before the target was launched.
    for label, state in [
        ("seen", "seen"),
        ("skipped", "skipped"),
        ("applied", "applied" if applied else "skipped"),
    ]:
        s.write(
            "application record",
            "use-" + label,
            application_id="decision-" + label,
            state=state,
            recorded_at=now(),
            transition_reason=choice["approach"] if label == "applied" else "Attribution control",
            **app,
        )
    tool = install_tool(s, "target", brief["library"], choice["bundle_dependency"], "release")
    result = s.check(tool, "target-run", attempt, "target ready")
    if applied:
        s.write(
            "application outcome",
            "verified-use",
            target_kind="application",
            target_id="decision-applied",
            **result,
        )
    # An overall successful task is a separate report with no application attribution.
    s.write(
        "experience outcome",
        "overall",
        target_kind="experience",
        target_id=brief["episode"],
        execution_id="overall",
        observed_at=now(),
        result=result["result"],
        utility="unknown",
        utility_evidence_ids=[],
        supersedes_assessment_id=None,
        utility_assessor=None,
        utility_rationale=None,
        verification={
            "kind": "agent_assertion",
            "assessor": "fixture",
            "check_description": "Task completed",
            "evidence_ids": [],
        },
    )


def inspect_loop(s, root):
    train, review, brief = (
        load(root / "A/training.json"),
        load(root / "A/review.json"),
        load(root / "B/brief.json"),
    )

    def read(ep):
        return s.call("experience", "read", "--current-project", "--id", ep)

    original, target = read(train["episode"]), read(brief["episode"])
    assert original["experience"]["host_session_id"] != target["experience"]["host_session_id"]
    assert len(original["attempts"]) == 2
    candidate = s.call("history", "--current-project", "--id", review["proposal"])["candidate"]
    assert set(candidate["supporting_evidence_ids"]) == set(train["sources"])
    knowledge = s.call(
        "knowledge", "read", "--current-project", "--id", review["family"], "--revision", "1"
    )
    assert (
        knowledge["support_status"] == "current"
        and knowledge["review"]["proposal_id"] == review["proposal"]
    )
    assert sorted((a["result"], a["independently_verified"]) for a in original["assessments"]) == [
        ("failure", True),
        ("success", True),
    ]
    uses = {u["application_id"]: u for u in target["applications"] if u["current"]}
    assert (
        uses["decision-seen"]["state"] == "seen" and uses["decision-skipped"]["state"] == "skipped"
    )
    assert len(target["assessments"]) == 2 and any(
        a["target_kind"] == "experience"
        and a["result"] == "success"
        and not a["independently_verified"]
        for a in target["assessments"]
    )
    verified = [
        a
        for a in target["assessments"]
        if a["target_kind"] == "application"
        and a["effective"]
        and a["independently_verified"]
        and uses[a["target_id"]]["state"] == "applied"
    ]
    assert (
        len(uses) == 3
        and len(verified) == 1
        and verified[0]["execution_id"] == "target-run"
        and verified[0]["result"] == "success"
        and verified[0]["effective_utility"] == "unknown"
    )
    u = uses["decision-applied"]
    assert (
        u["knowledge_id"] == review["family"]
        and u["knowledge_revision"] == 1
        and u["context_fingerprint"] == brief["packet"]["context_fingerprint"]
    )
    assert (
        datetime.datetime.fromisoformat(u["recorded_at"].replace("Z", "+00:00"))
        >= datetime.datetime.fromisoformat(brief["received_at"])
        and len(target["attempts"]) == 1
        and u["attempt_id"] == target["attempts"][0]["id"]
    )
    proof = s.call(
        "history", "--current-project", "--id", verified[0]["verification"]["evidence_ids"][0]
    )
    artifact = load(Path(proof["memory"]["source"]))
    assert (
        artifact["execution"] == verified[0]["execution_id"]
        and artifact["exit_code"] == 0
        and artifact["stdout"] == "target ready"
    )
    for name in ("A", "B"):
        for line in (root / name / "receipts.jsonl").read_text().splitlines():
            rec = json.loads(line)
            again = s.call(*rec["args"])
            assert again["replayed"] and again["id"] == rec["id"]
    goal = brief["goal"]
    # Link the application's own dependency from an archive and inspect the
    # resulting executable. System libraries on macOS can still be dynamic.
    build = s.dir / "build"
    if fixtures := os.environ.get("BIGBRAIN_ACCEPTANCE_FIXTURE_TOOLS"):
        source = Path(fixtures) / "target" / "build"
        for item in ("static-target", "static-linkage.txt"):
            shutil.copy2(source / item, build / item)
    else:
        compile_static_target(build)
    inspected = (build / "static-linkage.txt").read_text()
    assert brief["library"] not in inspected
    standalone = s.dir / "standalone-control"
    shutil.copy2(build / "static-target", standalone)
    assert (
        subprocess.check_output([str(standalone)], cwd=s.dir, text=True).strip() == "target ready"
    )
    static_log = s.dir / "static-linkage.txt"
    static_log.write_text(inspected)
    for facts, origins, reason in [
        (
            {"build.linkage": "static"},
            {"build.linkage": {"origin": "tool_result", "source": str(static_log)}},
            "CONTEXT_MISMATCH",
        ),
        ({}, {}, "CONTEXT_MISSING"),
    ]:
        result = s.advice("control", goal, facts, origins)
        assert len(result["items"]) == 1
        item = result["items"][0]
        assert reason in item["reasons"] and "statement" not in item
        assert item["disposition"] == ("withheld" if facts else "conditional")
        if not facts:
            assert "build.linkage" in item["missing_fields"] and item["next_check"]
    # Run counterfactual writes on an offline copy so the observed database
    # and its replay receipts can be inspected again in another process.
    s.call("shutdown")
    with tempfile.TemporaryDirectory(prefix="bigbrain-conflict-") as work:
        copied = Path(work)
        (copied / "db").mkdir(mode=0o700)
        shutil.copy2(s.db / "memory.lbug", copied / "db/memory.lbug")
        control = Session(copied, "controls", s.binary)
        try:
            verify_conflict_controls(control, review["proposal"], goal, linkage(s))
        finally:
            control.call("shutdown")
    print(
        json.dumps(
            {
                "revision": u["knowledge_revision"],
                "verified_uses": len(verified),
                "utility": verified[0]["effective_utility"],
                "training": ["failure", "success"],
                "target": "target ready",
                "controls": ["pending", "static", "unknown", "disputed", "superseded"],
                "replay": True,
            }
        )
    )


def verify_conflict_controls(s, proposal, goal, facts):
    contrary = s.call(
        "record",
        "--current-project",
        "--key",
        "contrary",
        "--text",
        "Another release used a different runtime layout",
        "--source",
        "counterexample",
    )["id"]
    args = [
        "reconcile",
        "--current-project",
        "--supporting",
        proposal,
        "--contrary",
        contrary,
        "--text",
        "Loader behavior depends on the package layout",
        "--applies-when",
        "Target release",
        "--rationale",
        "Two packaging layouts differ",
        "--author",
        "fixture-reviewer",
        "--source",
        "control",
    ]
    for outcome in ("disputed", "supersedes"):
        extra = ["--superseding-side", "contrary"] if outcome == "supersedes" else []
        rid = s.call(*args, "--key", outcome, "--outcome", outcome, *extra)["id"]
        packet = s.advice("control", goal, *facts)
        assert (
            all(i["disposition"] == "withheld" for i in packet["items"])
            and rid in packet["items"][0]["conflict_ids"]
        )
        s.call(
            "invalidate",
            "--current-project",
            "--id",
            rid,
            "--key",
            "withdraw-" + outcome,
            "--reason",
            "Control complete",
            "--source",
            "fixture",
        )


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("binary", type=Path)
    p.add_argument("stage", choices=["demo", "train", "qualify", "brief", "apply", "inspect"])
    p.add_argument("root", type=Path, nargs="?")
    p.add_argument("input", type=Path, nargs="?")
    args = p.parse_args()
    binary = args.binary.resolve()
    if args.stage == "demo":
        with tempfile.TemporaryDirectory(prefix="bigbrain-qualified-") as work:
            root = Path(work)

            def run(stage, *inputs):
                subprocess.run(
                    [sys.executable, __file__, str(binary), stage, str(root), *map(str, inputs)],
                    check=True,
                )

            run("train")
            run("qualify", Path(__file__).with_name("relocation-warning.json"))
            run("brief")
            chosen = load(root / "B/brief.json")["packet"]["items"][0]
            choice = root / "B/choice.json"
            save(
                choice,
                {
                    "knowledge_id": chosen["knowledge_id"],
                    "revision": chosen["revision"],
                    "bundle_dependency": True,
                    "approach": "Place the target library at the inspected loader path and run the relocated executable.",
                },
            )
            run("apply", choice)
            run("inspect")
        return
    if args.root is None or args.stage in ("qualify", "apply") and args.input is None:
        p.error(
            "Supply a disposable workspace and the input JSON for qualification or application."
        )
    root = args.root.resolve()
    root.mkdir(exist_ok=True)
    marker = root / ".qualified-loop-fixture"
    if args.stage == "train":
        if any(root.iterdir()):
            p.error("Start the training run in an empty fixture directory.")
        marker.write_text(PROJECT)
    elif not marker.is_file() or marker.read_text() != PROJECT:
        p.error("Choose the disposable workspace created by the training stage.")
    s = Session(root, "A" if args.stage in ("train", "qualify") else "B", binary)
    try:
        if args.stage == "train":
            train(s)
        elif args.stage == "qualify":
            qualify(s, args.input)
        elif args.stage == "brief":
            brief(s)
        elif args.stage == "apply":
            apply(s, args.input)
        else:
            inspect_loop(s, root)
    finally:
        s.call("shutdown")


if __name__ == "__main__":
    main()
