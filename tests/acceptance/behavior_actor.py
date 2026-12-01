"""Run one fresh, confined Codex turn on evaluator-supplied bytes."""

import json
import os
from pathlib import Path
import shutil
import signal
import subprocess
import sys
import tempfile
import time

from transfer_actor import (
    DISABLED,
    EFFORT,
    INPUT_LIMIT,
    MODEL,
    OUTPUT_LIMIT,
    TIME_LIMIT,
    actor_command,
    encoded,
    final_message,
    profile_for,
    prove_profile,
    sha,
)


def capture(payload, schema, instructions, output):
    started = time.monotonic()
    output.mkdir(mode=0o700)
    prompt = encoded(payload)
    audit = {
        "status": "unscored",
        "model_requested": MODEL,
        "effort": EFFORT,
        "turns": 0,
        "usage": None,
        "event_types": [],
        "item_types": [],
        "disabled_features": DISABLED,
        "input_bytes": len(prompt) + len(instructions.encode()),
        "input_sha256": sha(prompt),
        "instructions_sha256": sha(instructions.encode()),
    }
    (output / "admitted.json").write_bytes(prompt)
    try:
        if audit["input_bytes"] > INPUT_LIMIT:
            raise ValueError("input budget exceeded")
        binary = shutil.which("codex")
        if sys.platform != "darwin" or not binary:
            raise OSError("native macOS Codex actor is unavailable")
        cli = Path(binary).resolve()
        audit["cli_version"] = subprocess.check_output(
            [cli, "--version"], text=True, stderr=subprocess.DEVNULL, timeout=5
        ).strip()
        ident = Path.home() / ".codex" / "installation_id"
        original = sha(ident.read_bytes())
        with tempfile.TemporaryDirectory(
            prefix="bb96-actor-", dir="/private/tmp"
        ) as path:
            root = Path(path)
            scratch = root / "session"
            scratch.mkdir(mode=0o700)
            canary = root / "evaluator-canary"
            canary.write_bytes(os.urandom(32))
            policy = profile_for(cli, scratch)
            prove_profile(policy, canary)
            audit["canary_read"] = audit["external_process_exec"] = "denied"
            shape = scratch / "schema.json"
            shape.write_bytes(encoded(schema))
            (scratch / "instructions").write_text(instructions)
            process = subprocess.Popen(
                actor_command(cli, scratch, shape, policy),
                env={
                    "HOME": str(Path.home()),
                    "PATH": "/usr/bin:/bin:/usr/sbin:/sbin",
                    "TMPDIR": str(scratch),
                },
                cwd=scratch,
                stdin=subprocess.PIPE,
                stdout=subprocess.PIPE,
                stderr=subprocess.DEVNULL,
                start_new_session=True,
            )
            try:
                events, _ = process.communicate(
                    prompt, timeout=max(0.01, TIME_LIMIT - (time.monotonic() - started))
                )
            except subprocess.TimeoutExpired:
                os.killpg(process.pid, signal.SIGKILL)
                process.communicate()
                raise ValueError("actor deadline exceeded") from None
            finally:
                audit["installation_id_unchanged"] = sha(ident.read_bytes()) == original
            audit["cli_exit"] = process.returncode
            (output / "host-events.jsonl").write_bytes(events)
            if not audit["installation_id_unchanged"]:
                raise ValueError("installation identity changed")
            raw = final_message(events, audit)
            if process.returncode:
                raise ValueError("Codex process failed")
        audit["response_bytes"] = len(raw)
        audit["response_sha256"] = sha(raw)
        (output / "response.json").write_bytes(raw)
        if len(raw) > OUTPUT_LIMIT:
            raise ValueError("output budget exceeded")
        answer = json.loads(raw)
        if not isinstance(answer, dict) or set(answer) != set(schema["required"]):
            raise ValueError("unexpected response fields")
        audit["status"] = "delivered"
        return answer, audit
    except (
        OSError,
        ValueError,
        KeyError,
        TypeError,
        subprocess.SubprocessError,
    ) as error:
        audit["error"] = str(error)
        return None, audit
    finally:
        audit["wall_ms"] = round(1000 * (time.monotonic() - started), 3)
        (output / "audit.json").write_text(json.dumps(audit, indent=2) + "\n")
