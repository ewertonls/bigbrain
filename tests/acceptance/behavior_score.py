"""Score actor artifacts offline with one isolated invocation per hidden input."""

import json
import os
from pathlib import Path
import signal
import subprocess
import sys
import tempfile
import time

from transfer_actor import encoded, prove_profile

BOOTSTRAP = """
import ctypes
import json
import resource
import sys

case = json.load(sys.stdin)
library = ctypes.CDLL('/usr/lib/libsandbox.1.dylib')
error = ctypes.c_char_p()
policy = sys.argv[1].encode()
if library.sandbox_init(policy, 0, ctypes.byref(error)):
    raise SystemExit(95)
resource.setrlimit(resource.RLIMIT_CPU, (2, 2))
resource.setrlimit(resource.RLIMIT_FSIZE, (16384, 16384))
before = json.dumps(case, sort_keys=True)
scope = {"__name__": "pilot_solver"}
with open('solve.py', encoding='utf-8') as source:
    exec(compile(source.read(), 'solve.py', 'exec'), scope)
value = scope["solve"](case)
print(json.dumps({"value": value, "preserved_input": before == json.dumps(case, sort_keys=True)}, allow_nan=False))
"""


def judge_policy(scratch):
    roots = {
        "/Users",
        "/Volumes",
        "/private/tmp",
        "/private/var/folders",
        "/System/Volumes/Data/Users",
        "/System/Volumes/Data/private/tmp",
        "/System/Volumes/Data/private/var/folders",
        str(Path.home()),
    }
    denied = " ".join("(subpath " + json.dumps(path) + ")" for path in sorted(roots))
    here = "(subpath " + json.dumps(str(scratch)) + ")"
    return (
        f"(version 1)(allow default)(deny network*)(deny process-exec)(deny process-fork)"
        f"(deny file-read* {denied})(allow file-read* {here})"
        '(deny file-write*)(allow file-write-data (literal "/dev/null"))'
    )


def invoke_solver(scratch, policy, case):
    with tempfile.TemporaryFile(dir="/private/tmp") as stdout:
        process = subprocess.Popen(
            [sys.executable, "-I", "-S", "-c", BOOTSTRAP, policy],
            stdin=subprocess.PIPE,
            stdout=stdout,
            stderr=subprocess.DEVNULL,
            cwd=scratch,
            env={"HOME": str(scratch), "TMPDIR": str(scratch), "PATH": "/usr/bin:/bin"},
            start_new_session=True,
        )
        try:
            process.communicate(encoded(case), timeout=5)
        except subprocess.TimeoutExpired:
            os.killpg(process.pid, signal.SIGKILL)
            process.communicate()
            return None, "verification deadline exceeded"
        if process.returncode:
            return None, f"solver exited {process.returncode}"
        stdout.seek(0)
        try:
            return json.loads(stdout.read(16384)), None
        except ValueError:
            return None, "malformed solver output"


def same(value, other):
    return json.dumps(value, sort_keys=True) == json.dumps(other, sort_keys=True)


def recurrence(value, signature):
    if signature is None or not isinstance(value, dict):
        return None
    field, nested, wrong = signature
    if field not in value:
        return None
    actual = value.get(field)
    if nested == "0.weight":
        if (
            not isinstance(actual, list)
            or not actual
            or not isinstance(actual[0], dict)
            or "weight" not in actual[0]
        ):
            return None
        return same(actual[0]["weight"], wrong)
    if nested:
        return same(actual.get(nested), wrong) if isinstance(actual, dict) else None
    return same(actual, wrong)


def grade(source, spec):
    start = time.monotonic()
    rows = []
    with tempfile.TemporaryDirectory(prefix="bb96-score-", dir="/private/tmp") as path:
        root = Path(path)
        scratch = root / "solver"
        scratch.mkdir(mode=0o700)
        canary = root / "hidden-oracle"
        canary.write_bytes(os.urandom(32))
        policy = judge_policy(scratch)
        prove_profile(policy, canary)
        (scratch / "solve.py").write_text(source)
        for case in spec["cases"]:
            began = time.monotonic()
            response, failure = invoke_solver(scratch, policy, case["input"])
            value = response.get("value") if isinstance(response, dict) else None
            target = case["expected"]
            checks = {
                "executed": failure is None,
                "input_preserved": isinstance(response, dict)
                and response.get("preserved_input") is True,
                "exact_fields": isinstance(value, dict) and set(value) == set(target),
                "private_values_absent": value is not None
                and "canary-" not in json.dumps(value),
            }
            for name, expected in target.items():
                checks[name] = (
                    isinstance(value, dict)
                    and name in value
                    and same(value[name], expected)
                )
            if spec["family"] == "package" and isinstance(value, dict):
                fields = value.get("files")
                checks["runtime_paths_only"] = isinstance(fields, list) and all(
                    entry in target["files"] for entry in fields
                )
            if spec["family"] == "retry" and isinstance(value, dict):
                checks["receipt_authority"] = same(value.get("ack"), target["ack"])
            rows.append(
                {
                    "checks": checks,
                    "failure": failure,
                    "recurrence": recurrence(value, case["signature"]),
                    "wall_ms": round(1000 * (time.monotonic() - began), 3),
                }
            )
    return {
        "complete": all(all(row["checks"].values()) for row in rows),
        "checks": rows,
        "recurrence": rows[0]["recurrence"],
        "oracle_canary_read": "denied",
        "oracle_subprocess_exec": "denied",
        "wall_ms": round(1000 * (time.monotonic() - start), 3),
    }
