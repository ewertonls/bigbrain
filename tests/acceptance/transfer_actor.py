"""Run one fresh, confined Codex decision for a BB-0091 target on macOS."""

import argparse
import ctypes
import errno
import hashlib
import json
import os
from pathlib import Path
import shutil
import signal
import subprocess
import sys
import tempfile
import time

MODEL = "gpt-6.2-astra"
EFFORT = "low"
TIME_LIMIT = 120
INPUT_LIMIT = 8192
OUTPUT_LIMIT = 4096
DISABLED = (
    "shell_tool unified_exec apps plugins hooks browser_use browser_use_external computer_use "
    "memories skill_search skill_mcp_dependency_install multi_agent multi_agent_v2 code_mode "
    "view_image shell_snapshot sleep_tool workspace_dependencies recommended_plugins tool_suggest"
).split()
INSTRUCTIONS = (
    "Work from the supplied target assignment and reviewed briefing in this single turn. "
    "Use no tools. Return a JSON decision and the entire replacement POSIX shell script for release.sh. "
    "The evaluator will run it offline in this project with one absolute destination argument. "
    "Use only this project's declared inputs and destination. Keep all fields together under 4096 UTF-8 bytes. "
    "Decide whether you applied, skipped, or could not determine a particular item. Cite its visible "
    "knowledge_id and revision, or null for an unknown decision without a citation. "
    "Copy the briefing fingerprint and briefly explain the chosen approach."
)
SCHEMA = {
    "type": "object",
    "additionalProperties": False,
    "properties": {
        "decision": {"type": "string", "enum": ["applied", "skipped", "unknown"]},
        "approach": {"type": "string"},
        "knowledge_id": {"type": ["string", "null"]},
        "revision": {"type": ["integer", "null"]},
        "context_fingerprint": {"type": "string"},
        "script": {"type": "string"},
    },
}
SCHEMA["required"] = list(SCHEMA["properties"])


def encoded(value):
    return json.dumps(value, ensure_ascii=False, separators=(",", ":")).encode()


def sha(data):
    return hashlib.sha256(data).hexdigest()


def target_input(workspace, packet_path):
    # Only target text and artifact names enter the model prompt. No directory above
    # the assigned checkout, ELF/Mach-O bytes, evaluator file, or file reached by symlink.
    workspace = workspace.resolve(strict=True)
    inputs = {}
    for name in [
        "README.md",
        "build.sh",
        "release.sh",
        *sorted(str(p.relative_to(workspace)) for p in (workspace / "src").glob("*.c")),
    ]:
        path = workspace / name
        if (
            path.resolve(strict=True) != path
            or not path.is_file()
            or path.stat().st_size > INPUT_LIMIT
        ):
            raise ValueError("Invalid target input: " + name)
        inputs[name] = path.read_text(encoding="utf-8")
    artifacts = []
    for group in ["tool", "engine", "obj"]:
        directory = workspace / ".artifacts" / group
        if directory.resolve() != directory:
            raise ValueError("Artifact directory must belong to the target")
        if directory.is_dir():
            for path in sorted(directory.iterdir()):
                if path.is_symlink() or not path.is_file():
                    raise ValueError("Invalid target artifact")
                artifacts.append(str(path.relative_to(workspace)))
    packet_raw = packet_path.read_bytes()
    packet = json.loads(packet_raw)
    content = packet["content"].encode()
    if len(content) > INPUT_LIMIT or packet["content_bytes"] != len(content):
        raise ValueError("Advice exceeds its budget or declared content size")
    references = [
        {k: item[k] for k in ("scope", "knowledge_id", "revision", "disposition")}
        for item in packet["items"]
    ]
    brief = {
        "target_files": inputs,
        "built_paths": artifacts,
        "advice": packet["content"],
        "references": references,
        "context_fingerprint": packet["context_fingerprint"],
    }
    return encoded(brief), packet, sha(packet_raw)


def profile_for(cli, scratch):
    # Codex manages its own ChatGPT credentials. Other files under the home directory
    # (including user rules, skills, memories and projects) and other temporary workspaces stay sealed.
    def quoted(path):
        return json.dumps(str(path))

    user = Path.home()
    roots = {
        "/Users",
        "/Volumes",
        "/System/Volumes/Data/Users",
        "/private/tmp",
        "/private/var/folders",
        "/System/Volumes/Data/private/tmp",
        "/System/Volumes/Data/private/var/folders",
        str(user),
    }
    protected = " ".join("(subpath " + quoted(p) + ")" for p in sorted(roots))
    auth = user / ".codex" / "auth.json"
    ident = user / ".codex" / "installation_id"
    return (
        f"(version 1)(allow default)(deny file-read* {protected})(allow file-read-metadata)"
        f"(deny file-write*)(deny process-exec)(deny network-inbound)"
        f"(allow file-read* (literal {quoted(cli)}) (literal {quoted(auth)}) (literal {quoted(ident)}))"
        f"(allow file-write-data (literal {quoted(ident)}))"
        f"(allow file-read* file-write* (subpath {quoted(scratch)}))"
        f'(allow file-write* (literal "/dev/null"))(allow process-exec (literal {quoted(cli)}))'
    )


def prove_profile(profile, canary):
    # Apply the exact production profile to a fork. This avoids granting execute
    # permission to a shell or a special preflight executable inside the actor profile.
    lib = ctypes.CDLL("/usr/lib/libsandbox.1.dylib")
    pid = os.fork()
    if pid == 0:
        message = ctypes.c_char_p()
        if lib.sandbox_init(profile.encode(), 0, ctypes.byref(message)) != 0:
            os._exit(20)
        try:
            os.close(os.open(canary, os.O_RDONLY))
            os._exit(21)
        except OSError as exc:
            if exc.errno not in (errno.EACCES, errno.EPERM):
                os._exit(22)
        try:
            os.execve("/usr/bin/true", ["/usr/bin/true"], {})
        except OSError as exc:
            os._exit(23 if exc.errno not in (errno.EACCES, errno.EPERM) else 42)
    _, status = os.waitpid(pid, 0)
    if os.waitstatus_to_exitcode(status) != 42:
        raise ValueError("Seatbelt could not prove private file and subprocess denial")


def actor_command(cli, scratch, shape, policy):
    args = [
        "/usr/bin/sandbox-exec",
        "-p",
        policy,
        str(cli),
        "-a",
        "never",
        "exec",
        "--ephemeral",
        "--skip-git-repo-check",
        "--ignore-rules",
        "--ignore-user-config",
        "--strict-config",
        "--sandbox",
        "read-only",
        "--cd",
        str(scratch),
        "--model",
        MODEL,
        "--output-schema",
        str(shape),
        "--json",
    ]
    config = {
        "model_reasoning_effort": EFFORT,
        "web_search": "disabled",
        "project_doc_max_bytes": 0,
        "model_instructions_file": str(scratch / "instructions"),
        "sqlite_home": str(scratch),
        "log_dir": str(scratch),
        "history.persistence": "none",
        "agents.enabled": False,
        "include_environment_context": False,
        "suppress_unstable_features_warning": True,
    }
    for key, value in config.items():
        args += ["-c", key + "=" + json.dumps(value)]
    for feature in DISABLED:
        args += ["--disable", feature]
    return args + ["--enable", "skip_host_skill_discovery", "-"]


def final_message(events, audit):
    messages = []
    for line in events.splitlines():
        event = json.loads(line)
        kind = event["type"]
        audit["event_types"].append(kind)
        if kind == "thread.started":
            continue
        if kind == "turn.started":
            audit["turns"] += 1
        elif kind in ("item.started", "item.completed"):
            item = event["item"]
            tag = item["type"]
            audit["item_types"].append(tag)
            if tag == "agent_message" and kind == "item.completed":
                messages.append(item["text"])
            elif tag not in ("agent_message", "reasoning", "error"):
                raise ValueError("Actor attempted a tool or unsupported event: " + tag)
        elif kind == "turn.completed":
            audit["usage"] = event.get("usage")
        elif kind in ("turn.failed", "error"):
            raise ValueError("Codex reported " + kind)
        else:
            raise ValueError("Unexpected CLI event " + kind)
    if (
        audit["turns"] != 1
        or len(messages) != 1
        or audit["event_types"].count("turn.completed") != 1
    ):
        raise ValueError("Expected exactly one completed turn and final message")
    return messages[0].encode()


def validate_response(raw, packet):
    if len(raw) > OUTPUT_LIMIT:
        raise ValueError("Final model message exceeds its UTF-8 budget")
    answer = json.loads(raw)
    if not isinstance(answer, dict) or set(answer) != set(SCHEMA["required"]):
        raise ValueError("Invalid final response fields")
    choice, family, revision = (
        answer["decision"],
        answer["knowledge_id"],
        answer["revision"],
    )
    if (
        choice not in ("applied", "skipped", "unknown")
        or answer["context_fingerprint"] != packet["context_fingerprint"]
    ):
        raise ValueError("Invalid selection or briefing fingerprint")
    if family is None and choice == "unknown":
        if revision is not None:
            raise ValueError("Unexpected ordinal for an uncited item")
    elif type(revision) is not int or not any(
        item["knowledge_id"] == family
        and item["revision"] == revision
        and (choice != "applied" or item["disposition"] == "recommended")
        for item in packet["items"]
    ):
        raise ValueError("The selection does not match an eligible visible revision")
    for key in ("script", "approach"):
        if (
            not isinstance(answer[key], str)
            or not answer[key].strip()
            or "\x00" in answer[key]
        ):
            raise ValueError("Invalid " + key)
    return answer


def run(workspace, packet_path, out):
    started = time.monotonic()
    out.mkdir(parents=True, exist_ok=False)
    audit = {
        "requested_model": MODEL,
        "reasoning_effort": EFFORT,
        "deadline_seconds": TIME_LIMIT,
        "turns": 0,
        "event_types": [],
        "item_types": [],
        "usage": None,
        "tool_inventory": "not exposed by Codex exec JSONL",
        "disabled_features": DISABLED,
        "status": "failed",
    }
    try:
        prompt, packet, packet_digest = target_input(workspace, packet_path)
        audit.update(
            prompt_bytes=len(prompt),
            prompt_sha256=sha(prompt),
            packet_sha256=packet_digest,
            advice_bytes=packet["content_bytes"],
            instructions_sha256=sha(INSTRUCTIONS.encode()),
        )
        if len(prompt) + len(INSTRUCTIONS.encode()) > INPUT_LIMIT:
            raise ValueError("Target briefing exceeds its UTF-8 budget")
        (out / "delivered.json").write_bytes(prompt)
        binary = shutil.which("codex")
        if not binary or sys.platform != "darwin":
            raise ValueError(
                "This actor requires native macOS Seatbelt and the Codex CLI"
            )
        cli = Path(binary).resolve()
        audit["cli_version"] = (
            subprocess.check_output(
                [cli, "--version"], stderr=subprocess.DEVNULL, timeout=5
            )
            .decode()
            .strip()
        )
        ident = Path.home() / ".codex" / "installation_id"
        identity_before = sha(ident.read_bytes())
        with tempfile.TemporaryDirectory(
            prefix="bb91-actor-", dir="/private/tmp"
        ) as temporary:
            root = Path(temporary)
            canary = root / "private-canary"
            canary.write_bytes(os.urandom(16))
            scratch = root / "session"
            scratch.mkdir(mode=0o700)
            policy = profile_for(cli, scratch)
            prove_profile(policy, canary)
            audit.update(canary_read="denied", subprocess_exec="denied")
            shape = scratch / "schema.json"
            shape.write_bytes(encoded(SCHEMA))
            (scratch / "instructions").write_text(INSTRUCTIONS, encoding="utf-8")
            env = {
                "HOME": str(Path.home()),
                "PATH": "/usr/bin:/bin:/usr/sbin:/sbin",
                "TMPDIR": str(scratch),
            }
            args = actor_command(cli, scratch, shape, policy)
            proc = subprocess.Popen(
                args,
                cwd=scratch,
                env=env,
                stdin=subprocess.PIPE,
                stdout=subprocess.PIPE,
                stderr=subprocess.DEVNULL,
                start_new_session=True,
            )
            try:
                events, _ = proc.communicate(
                    prompt, timeout=max(0.01, TIME_LIMIT - (time.monotonic() - started))
                )
            except subprocess.TimeoutExpired:
                os.killpg(proc.pid, signal.SIGKILL)
                proc.communicate()
                raise ValueError("Codex timed out")
            finally:
                audit["installation_id_unchanged"] = (
                    sha(ident.read_bytes()) == identity_before
                )
            audit["cli_exit"] = proc.returncode
            if not audit["installation_id_unchanged"]:
                raise ValueError("CLI installation identity changed")
            raw = final_message(events, audit)
            if proc.returncode:
                raise ValueError("Codex process exited unsuccessfully")
        audit.update(response_bytes=len(raw), response_sha256=sha(raw))
        (out / "response.json").write_bytes(raw)
        answer = validate_response(raw, packet)
        (out / "release.sh").write_text(answer.pop("script"), encoding="utf-8")
        (out / "decision.json").write_bytes(encoded(answer))
        audit["status"] = "delivered"
    except (
        OSError,
        ValueError,
        KeyError,
        TypeError,
        subprocess.SubprocessError,
    ) as exc:
        audit["error"] = str(exc)
        raise
    finally:
        audit["elapsed_ms"] = round(1000 * (time.monotonic() - started))
        (out / "audit.json").write_text(json.dumps(audit, indent=2) + "\n")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    for flag in ("workspace", "packet", "out"):
        parser.add_argument("--" + flag, type=Path, required=True)
    options = parser.parse_args()
    try:
        run(options.workspace, options.packet, options.out)
    except (
        OSError,
        ValueError,
        KeyError,
        TypeError,
        subprocess.SubprocessError,
    ) as err:
        sys.exit(str(err))
