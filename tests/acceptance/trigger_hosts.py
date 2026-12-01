"""Observe real UserPromptSubmit delivery at an isolated loopback model endpoint."""

import argparse
import contextlib
import gzip
import io
import json
import os
import platform
import shlex
import shutil
import subprocess
import sys
import tempfile
import threading
import time
import uuid
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

REPO = Path(__file__).resolve().parents[2]
PROMPT = "BigBrain task\n" + json.dumps(
    {"task_id": "host-timing", "goal": "Review the installed package in a clean directory."}
)
REPLY = "fixture acknowledged"
EVENT = "UserPromptSubmit"


def save(path, value):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(value), encoding="utf-8")


def hook(record, marker, command):
    raw = sys.stdin.buffer.read()
    payload = json.loads(raw)
    started = time.monotonic_ns()
    if command:
        run = subprocess.run(command, input=raw, capture_output=True, timeout=3, check=True)
        output = json.loads(run.stdout)
    else:
        output = {"hookSpecificOutput": {"hookEventName": EVENT, "additionalContext": marker}}
    if payload["hook_event_name"] == EVENT:
        with record.open("a", encoding="utf-8") as f:
            print(
                json.dumps(
                    {
                        "payload": payload,
                        "response": output,
                        "start_ns": started,
                        "end_ns": time.monotonic_ns(),
                    }
                ),
                file=f,
            )
    print(json.dumps(output))


class Endpoint(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def send(self, mime, body, status=200):
        self.send_response(status)
        self.send_header("Content-Type", mime)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        self.send("application/json", b'{"data":[]}')

    def do_POST(self):
        began = time.monotonic_ns()
        body = self.rfile.read(int(self.headers["Content-Length"]))
        if self.headers.get("Content-Encoding") == "zstd":
            body = subprocess.run(
                ["zstd", "-dq", "-c"], input=body, capture_output=True, check=True
            ).stdout
        elif self.headers.get("Content-Encoding") == "gzip":
            body = gzip.decompress(body)
        data = json.loads(body)
        if self.path.split("?")[0].endswith("/responses"):
            user = data.get("input", [])
            item = {
                "type": "message",
                "id": "msg_local",
                "role": "assistant",
                "status": "completed",
                "content": [{"type": "output_text", "text": REPLY, "annotations": []}],
            }
            response = {
                "id": "resp_local",
                "object": "response",
                "status": "completed",
                "model": data.get("model"),
                "output": [item],
            }
            events = [
                {
                    "type": "response.created",
                    "response": dict(response, status="in_progress", output=[]),
                },
                {
                    "type": "response.output_item.added",
                    "output_index": 0,
                    "item": dict(item, status="in_progress", content=[]),
                },
                {
                    "type": "response.output_text.delta",
                    "item_id": "msg_local",
                    "output_index": 0,
                    "content_index": 0,
                    "delta": REPLY,
                },
                {"type": "response.output_item.done", "output_index": 0, "item": item},
                {"type": "response.completed", "response": response},
            ]
            self.server.inputs.append((began, user, self.path))
            return self.send(
                "text/event-stream",
                "".join("data: " + json.dumps(e) + "\n\n" for e in events).encode(),
            )
        if self.path.split("?")[0].endswith("/messages"):
            self.server.inputs.append((began, data.get("messages", []), self.path))
            msg = {
                "id": "msg_fixture",
                "type": "message",
                "role": "assistant",
                "model": data.get("model"),
                "content": [{"type": "text", "text": REPLY}],
                "stop_reason": "end_turn",
                "stop_sequence": None,
                "usage": {"input_tokens": 1, "output_tokens": 2},
            }
            if not data.get("stream"):
                return self.send("application/json", json.dumps(msg).encode())
            events = [
                {"type": "message_start", "message": dict(msg, content=[], stop_reason=None)},
                {
                    "type": "content_block_start",
                    "index": 0,
                    "content_block": {"type": "text", "text": ""},
                },
                {
                    "type": "content_block_delta",
                    "index": 0,
                    "delta": {"type": "text_delta", "text": REPLY},
                },
                {"type": "content_block_stop", "index": 0},
                {
                    "type": "message_delta",
                    "delta": {"stop_reason": "end_turn", "stop_sequence": None},
                    "usage": {"output_tokens": 2},
                },
                {"type": "message_stop"},
            ]
            return self.send(
                "text/event-stream",
                "".join(
                    "event: " + e["type"] + "\ndata: " + json.dumps(e) + "\n\n" for e in events
                ).encode(),
            )
        self.send("application/json", b"{}")


def visible_roles(messages, needle):
    """Only inspect text in the model-visible input, excluding tool schema and metadata."""
    roles = []
    for message in messages:
        content = message.get("content", [])
        if isinstance(content, str):
            content = [{"text": content}]
        if any(needle in c.get("text", "") for c in content if isinstance(c, dict)):
            roles.append(message["role"])
    return roles


def run_host(argv, env, cwd, timeout=50):
    # This also applies to host subprocesses. Only the fixture endpoint and
    # local Unix sockets are available; prevent Keychain access independently.
    profile = (
        '(version 1)(allow default)(deny network*)(allow network* (remote ip "localhost:*"))'
        "(allow network* (local unix-socket) (remote unix-socket))"
        '(deny mach-lookup (global-name "com.apple.securityd"))'
    )
    for private in (
        ".codex",
        ".claude",
        ".claude.json",
        ".config",
        ".aws",
        ".ssh",
        "Library/Keychains",
    ):
        profile += (
            "(deny file-read* file-write* (subpath " + json.dumps(str(Path.home() / private)) + "))"
        )
    cmd = ["sandbox-exec", "-p", profile, *argv]
    p = subprocess.run(
        cmd,
        cwd=cwd,
        env=env,
        capture_output=True,
        text=True,
        timeout=timeout,
        stdin=subprocess.DEVNULL,
        check=False,
    )
    if p.returncode:
        raise RuntimeError(
            f"{Path(argv[0]).name} exited {p.returncode}: {p.stderr[-1700:]} {p.stdout[-900:]}"
        )
    return p.stdout


def make_plugin(root, host, record, marker, packaged):
    plugin = root / "market" / "plugins" / "probe"
    if packaged:
        shutil.copytree(REPO / "plugins" / "bigbrain", plugin)
        observer = plugin / "scripts" / "session-hook"
        native = observer.with_name("original-session-hook")
        observer.rename(native)
        # The package manifest and CLI launcher stay byte-for-byte intact. The
        # recorder delegates to the shipped hook beside its original launcher.
        script = shlex.join(
            [sys.executable, str(Path(__file__).resolve()), "hook", str(record), ""]
        )
        observer.write_text(
            "#!/bin/sh\nexec " + script + ' "$(dirname "$0")/original-session-hook" "$@"\n'
        )
        name = "bigbrain"
    else:
        name = "probe"
        key = "PLUGIN_ROOT" if host == "codex" else "CLAUDE_PLUGIN_ROOT"
        hookfile = "codex.json" if host == "codex" else "hooks.json"
        manifest = {
            "name": name,
            "version": "0.1.0",
            "description": "Observe one inert local host event.",
        }
        if host == "codex":
            manifest["hooks"] = "./hooks/codex.json"
        save(plugin / ("." + host + "-plugin") / "plugin.json", manifest)
        save(
            plugin / "hooks" / hookfile,
            {
                "hooks": {
                    EVENT: [
                        {
                            "hooks": [
                                {
                                    "type": "command",
                                    "command": '"' + "${" + key + '}/observe"',
                                    "timeout": 3,
                                }
                            ]
                        }
                    ]
                }
            },
        )
        observer = plugin / "observe"
        observer.write_text(
            "#!/bin/sh\nexec "
            + shlex.join(
                [sys.executable, str(Path(__file__).resolve()), "hook", str(record), marker]
            )
            + "\n"
        )
    observer.chmod(0o700)
    save(
        root / "market" / ".agents" / "plugins" / "marketplace.json",
        {
            "name": "fixture-local",
            "interface": {"displayName": "Local test"},
            "plugins": [
                {
                    "name": name,
                    "source": {"source": "local", "path": "./plugins/probe"},
                    "policy": {"installation": "AVAILABLE", "authentication": "ON_INSTALL"},
                    "category": "Developer Tools",
                }
            ],
        },
    )
    return plugin


def run_case(root, host, mode, server, training=None):
    packaged = mode == "packaged"
    prompt = training["prompt"] if packaged else PROMPT
    workspace = training["session"].dir if packaged else None
    case = root / (host + "-" + mode)
    home, work = case / "home", (workspace or case / "workspace")
    for folder in (home, work, case / "codex", case / "claude", case / "tmp"):
        folder.mkdir(parents=True, exist_ok=True)
    home = home.resolve()
    marker = "BB88-" + uuid.uuid4().hex
    url = "http://127.0.0.1:" + str(server.server_port)
    record = case / "hook.jsonl"
    env = {
        "PATH": os.environ["PATH"],
        "HOME": str(home),
        "CODEX_HOME": str(case / "codex"),
        "CLAUDE_CONFIG_DIR": str(case / "claude"),
        "TMPDIR": str(case / "tmp"),
        "LANG": "en_US.UTF-8",
        "TERM": "dumb",
        "ANTHROPIC_BASE_URL": url,
        "ANTHROPIC_API_KEY": "local-fixture",
        "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1",
        "DISABLE_AUTOUPDATER": "1",
        "DISABLE_TELEMETRY": "1",
        "CLAUDE_CODE_DISABLE_BACKGROUND_TASKS": "1",
        "NO_PROXY": "127.0.0.1,localhost",
    }
    if packaged:
        env.update(training["environment"])
    plugin = make_plugin(case, host, record, marker, packaged)
    plugin_name = "bigbrain" if packaged else "probe"
    exe = shutil.which(host)
    if not exe:
        raise RuntimeError(f"{host} executable unavailable")
    version = run_host([exe, "--version"], env, work).strip()
    if host == "codex":
        (case / "codex" / "config.toml").write_text(
            'model="gpt-5.4"\nmodel_provider="fixture"\n[model_providers.fixture]\nname="Loopback"\nwire_api="responses"\nbase_url="'
            + url
            + '/v1"\nsupports_websockets=false\n'
        )
        run_host([exe, "plugin", "marketplace", "add", str(case / "market")], env, work)
        run_host([exe, "plugin", "add", plugin_name + "@fixture-local"], env, work)
        argv = [exe, "exec", "--skip-git-repo-check", "--sandbox", "read-only", "--json"]
        if not packaged:
            argv.append("--ephemeral")
        if mode != "default":
            argv.append("--dangerously-bypass-hook-trust")
        argv.append(prompt)
    else:
        argv = [
            exe,
            "--print",
            "--output-format",
            "json",
            "--strict-mcp-config",
            "--tools",
            "",
            "--setting-sources",
            "",
            "--model",
            "claude-sonnet-4-6",
            "--system-prompt",
            "Respond to this fixture without tools.",
        ]
        if not packaged:
            argv.append("--no-session-persistence")
        # An available directory alone does not install or enable the plugin.
        if mode != "default":
            argv.extend(["--plugin-dir", str(plugin)])
        argv.extend(["--", prompt])
    if packaged:
        return verify_package(host, argv, env, work, record, training, server, version)
    server.inputs.clear()
    out = run_host(argv, env, work)
    if REPLY not in out:
        raise AssertionError(f"{host} did not complete the deterministic model turn: {out[-1000:]}")
    if not server.inputs:
        raise AssertionError(f"{host} made no model request")
    when, messages, path = server.inputs[0]
    assert visible_roles(messages, prompt), f"first {host} model input omitted the task"
    observed = (
        [json.loads(row) for row in record.read_text().splitlines()] if record.exists() else []
    )
    assert bool(observed) == (mode != "default"), (host, mode, observed)
    result = {
        "host": host,
        "version": version,
        "mode": mode,
        "model_requests": len(server.inputs),
        "route": path,
        "callbacks": len(observed),
    }
    if observed:
        assert len(observed) == 1
        e = observed[0]
        data = e["payload"]
        assert (
            data["hook_event_name"] == EVENT
            and data["prompt"] == prompt
            and Path(data["cwd"]).resolve() == work.resolve()
            and data["session_id"]
        )
        context = e["response"].get("hookSpecificOutput", {}).get("additionalContext", "")
        assert context == marker and marker not in prompt and marker not in REPLY
        assert visible_roles(messages, context) and e["end_ns"] <= when, (host, context)
        result.update(
            fields=sorted(data),
            end_to_request_ms=round((when - e["end_ns"]) / 1e6, 1),
            context_bytes=len(context.encode()),
            context_roles=visible_roles(messages, context),
        )
        for name in ("turn_id", "prompt_id", "message_id", "event_id", "uuid", "permission_mode"):
            if name in data:
                result[name] = data[name]
    else:
        assert not visible_roles(messages, marker)
    print(json.dumps(result), flush=True)
    return result


def prepare_native(root, binary):
    from qualified_loop import Session, linkage, load, qualify, train
    from task_triggers import marked, task_context

    class TrainingSession(Session):
        def __init__(self):
            self.name, self.scope, self.binary = "source", "project:host-fixture", binary
            self.dir = root / "workspace"
            self.dir.mkdir()
            self.db = root / "data" / "bigbrain"
            self.env = dict(
                PATH=os.environ["PATH"],
                HOME=str(root),
                CODEX_THREAD_ID="fixture-source",
                LANG="en_US.UTF-8",
                **environment,
            )
            self.call("project", "init", "host-fixture")
            self.call("query", "--current-project", "--id", "preflight")
            self.database_id = self.call("status")["database_id"]

    state = root / "helper-state"
    state.mkdir(mode=0o700)
    (state / "executable.path").write_text(str(binary) + "\n")
    environment = {
        "XDG_DATA_HOME": str(root / "data"),
        "XDG_CONFIG_HOME": str(root / "config"),
        "BIGBRAIN_CODEX_STATE": str(state),
        "BIGBRAIN_VECTOR_INDEX": "off",
    }
    session = TrainingSession()
    try:
        with contextlib.redirect_stdout(io.StringIO()):
            train(session)
            qualify(session, REPO / "tests" / "acceptance" / "relocation-warning.json")
        facts, origins = linkage(session)
        req = {
            "scope": session.scope,
            "include_global": False,
            "task_id": "host-timing",
            "goal": "Relocate the installed native package",
            "context": facts,
            "context_origins": origins,
            "max_content_bytes": 7900,
            "max_items": 5,
        }
        path = session.dir / "advice.json"
        save(
            path,
            dict(
                req, max_content_bytes=req["max_content_bytes"] - len("BigBrain task advice\n") - 65
            ),
        )
        native = session.call("advise", "--current-project", "--task", str(path))
        assert len(native["items"]) == 1 and native["items"][0]["disposition"] == "recommended"
        episode = load(session.dir / "training.json")["episode"]
        timeline = session.call("experience", "inspect", "--current-project", "--id", episode)
        assessed = next(a for a in timeline["assessments"] if a["execution_id"] == "fixed")
        assert assessed["effective"] and assessed["independently_verified"]
        result = {"scope": session.scope, "experience_id": episode, "assessment_id": assessed["id"]}
        material = session.call("learning", "prepare", "--current-project", "--experience", episode)
        return {
            "session": session,
            "environment": environment,
            "prompt": marked("task", req),
            "expected": task_context(native),
            "result_prompt": marked("result", result),
            "resulting": dict(
                **result,
                execution_id="fixed",
                result=assessed["result"],
                target_kind=assessed["target_kind"],
                target_id=assessed["target_id"],
                source_snapshot=material["source_snapshot"],
            ),
            "timeline": timeline,
        }
    except BaseException:
        session.call("shutdown")
        raise


def verify_package(host, argv, env, work, record, training, server, version):
    from explorer_learning import viewer

    def execute(command, prompt):
        server.inputs.clear()
        count = len(record.read_text().splitlines()) if record.exists() else 0
        out = run_host(command, env, work)
        assert REPLY in out and len(server.inputs) == 1, (host, out[-600:], len(server.inputs))
        events = (
            [json.loads(s) for s in record.read_text().splitlines()[count:]]
            if record.exists()
            else []
        )
        assert len(events) == 1 and events[0]["payload"]["prompt"] == prompt, (host, events)
        when, messages, _path = server.inputs[0]
        event = events[0]
        assert event["end_ns"] < when
        data = event["payload"]
        assert data["session_id"] and data["turn_id" if host == "codex" else "prompt_id"]
        assert Path(data["cwd"]).resolve() == work.resolve()
        assert visible_roles(messages, prompt)
        return event, messages, round((when - event["end_ns"]) / 1e6, 1)

    # The host creates a real session. Its first task arrives before opt-in.
    first, initial, _ = execute(argv, training["prompt"])
    sid = first["payload"]["session_id"]
    assert first["response"] == {} and not visible_roles(
        initial, training["expected"]["hookSpecificOutput"]["additionalContext"]
    )
    session = training["session"]
    original_name = session.name
    session.name = sid
    try:
        with viewer(session, work) as (_, api):
            for setting in ("task_intent", "prepare_result"):
                policy = api("policy", {"setting": setting, "enabled": True})
                assert policy["policy_source"] == "session" and policy["policy"][setting]

        def resumed(prompt):
            if host == "codex":
                return [
                    argv[0],
                    "exec",
                    "resume",
                    "--dangerously-bypass-hook-trust",
                    "--skip-git-repo-check",
                    "--json",
                    sid,
                    prompt,
                ]
            return [*argv[:-2], "--resume", sid, "--", prompt]

        metrics = []
        for kind, prompt in (("task", training["prompt"]), ("result", training["result_prompt"])):
            e, actual, lag = execute(resumed(prompt), prompt)
            assert e["payload"]["session_id"] == sid
            additional = e["response"].get("hookSpecificOutput", {}).get("additionalContext", "")
            if kind == "task":
                assert e["response"] == training["expected"], (
                    host,
                    e["response"],
                    training["expected"],
                )
            else:
                prefix = "BigBrain verified result\n"
                assert (
                    additional.startswith(prefix)
                    and json.loads(additional[len(prefix) :]) == training["resulting"]
                ), (host, additional)
            assert visible_roles(actual, additional), (host, kind)
            metrics.append(
                {
                    "kind": kind,
                    "context_bytes": len(additional.encode()),
                    "hook_ms": round((e["end_ns"] - e["start_ns"]) / 1e6, 1),
                    "end_to_request_ms": lag,
                    "context_roles": visible_roles(actual, additional),
                }
            )
        assert (
            session.call(
                "experience",
                "inspect",
                "--current-project",
                "--id",
                training["resulting"]["experience_id"],
            )
            == training["timeline"]
        )
        print(
            json.dumps(
                {
                    "host": host,
                    "version": version,
                    "mode": "packaged",
                    "default_policy": "disabled",
                    "session_id": sid,
                    "turns": metrics,
                }
            ),
            flush=True,
        )
    finally:
        session.name = original_name


def main():
    if sys.argv[1:2] == ["hook"]:
        hook(Path(sys.argv[2]), sys.argv[3], sys.argv[4:])
        return
    args = argparse.ArgumentParser(description=__doc__)
    args.add_argument(
        "--binary",
        type=Path,
        help="Also exercise the installed BigBrain package and compare with native advice and verification",
    )
    args.add_argument("--host", choices=["codex", "claude", "both"], default="both")
    args.add_argument(
        "--work-dir",
        type=Path,
        help="An empty disposable directory for inspecting the retained fixture",
    )
    options = args.parse_args()
    if platform.system() != "Darwin" or not shutil.which("sandbox-exec"):
        raise RuntimeError(
            "This host profile requires macOS sandbox-exec to enforce loopback-only model transport."
        )
    with contextlib.ExitStack() as stack:
        root = options.work_dir or Path(
            stack.enter_context(tempfile.TemporaryDirectory(prefix="bb88-host-"))
        )
        root = root.resolve()
        if root.exists() and any(root.iterdir()):
            raise RuntimeError("The fixture directory must be empty.")
        root.mkdir(parents=True, exist_ok=True)
        server = ThreadingHTTPServer(("127.0.0.1", 0), Endpoint)
        server.inputs = []
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            training = prepare_native(root, options.binary.resolve()) if options.binary else None
            if training:
                stack.callback(training["session"].call, "shutdown")
            for host in ["codex", "claude"] if options.host == "both" else [options.host]:
                for mode in ("default", "authorized"):
                    run_case(root, host, mode, server)
                if training:
                    run_case(root, host, "packaged", server, training)

        finally:
            server.shutdown()
            server.server_close()
            thread.join()


if __name__ == "__main__":
    main()
