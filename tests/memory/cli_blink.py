"""Exercise the compiled CLI, its daemon and an offline Blink directory on Linux or macOS."""
import json
import hashlib
import os
from pathlib import Path
import pty
import shutil
import subprocess
import sys
import tempfile


def main(binary, bundle):
    with tempfile.TemporaryDirectory(prefix="bigbrain-blink-") as tmp:
        root = Path(tmp)
        db = root / "database"
        model = root / "model"
        shutil.copytree(bundle, model)
        subprocess.run(["git", "init", "-q"], cwd=root, check=True)
        env = dict(os.environ, BIGBRAIN_EMBEDDINGS=str(model), BIGBRAIN_VECTOR_INDEX="",
                   BIGBRAIN_VECTOR_MIN_COSINE="", XDG_CONFIG_HOME=str(root / "config"))

        def run(*args, terminal=False):
            cmd = [binary, "--db", str(db), *args]
            if not terminal:
                proc = subprocess.run(cmd, cwd=root, env=env, capture_output=True, check=True)
                return proc.stdout, proc.stderr
            master, slave = pty.openpty()
            try:
                with os.fdopen(slave, "wb") as stderr:
                    assert os.isatty(stderr.fileno())
                    proc = subprocess.run(cmd, cwd=root, env=env, stdout=subprocess.PIPE, stderr=stderr, timeout=60)
                    # macOS can discard pending bytes on the last slave close.
                    # The child has exited, so everything it wrote is ready to drain.
                    os.set_blocking(master, False)
                    output = bytearray()
                    try:
                        while block := os.read(master, 4096):
                            output.extend(block)
                    except BlockingIOError:
                        pass
                if proc.returncode:
                    raise RuntimeError((proc.stdout, bytes(output)))
                return proc.stdout, bytes(output)
            finally:
                os.close(master)

        search = ["--include-global", "--mode", "hybrid", "--text", "queue"]
        query = ["query", "--current-project", *search]
        try:
            run("project", "init", "blink-smoke")
            run("record", "--current-project", "--key", "first", "--text", "queue", "--source", "Queue design")
            raw, bar = run(*query, terminal=True)
            result = json.loads(raw)
            first = result["matches"][0]
            assert first["source"] == "Queue design" and first["reason"]["cosine"] > .999
            assert b"recalculation project:blink-smoke [" in bar and b"1/1" in bar, bar

            run("record", "--global", "--key", "shared", "--text", "queue recovery", "--source", "Global runbook")
            run("record", "--project", "neighbor", "--key", "private", "--text", "queue", "--source", "Neighbor only")
            raw, bar = run("--json", *query, terminal=True)
            result = json.loads(raw)["result"]
            assert b"recalculation global [" in bar and bar.count(b"1/1") == 1, bar
            assert {m["source"] for m in result["matches"]} == {"Queue design", "Global runbook"}
            raw, bar = run("--json", "query", "--project", "neighbor", *search, terminal=True)
            assert b"recalculation project:neighbor [" in bar and bar.count(b"1/1") == 1, bar
            assert b"recalculation global [" not in bar, bar
            assert {m["source"] for m in json.loads(raw)["result"]["matches"]} == {"Neighbor only", "Global runbook"}
            raw, bar = run("--json", *query, terminal=True)
            assert json.loads(raw)["result"] == result and not bar, bar

            # Record the populated cache and live daemon before changing only the cutoff.
            cache = db / "memory.lbug.vectors"
            def cache_state():
                st = cache.stat()
                return st.st_ino, st.st_size, st.st_mtime_ns, st.st_ctime_ns, hashlib.sha256(cache.read_bytes()).digest()
            before = cache_state()
            daemon = json.loads(run("--json", "status")[0])["result"]
            def global_cosine(response):
                return next(m["reason"].get("cosine", 0) for m in response["matches"] if m["source"] == "Global runbook")
            initial = global_cosine(result)
            assert .15 < initial < 1, initial
            run("model", "cutoff", "--set", "1", "--current-project")
            raw, bar = run("--json", *query, terminal=True)
            assert global_cosine(json.loads(raw)["result"]) == 0 and not bar, bar
            run("model", "cutoff", "--reset", "--current-project")
            raw, bar = run("--json", *query, terminal=True)
            assert json.loads(raw)["result"] == result and not bar, bar
            assert cache_state() == before and json.loads(run("--json", "status")[0])["result"] == daemon
            print(f"PID {daemon['pid']}: cutoff .15 -> 1 -> .15, global cosine {initial:.9f} -> absent -> restored, "
                  "zero index progress, same cache bytes and timestamps")

            env["BIGBRAIN_VECTOR_MIN_COSINE"] = "1"
            assert json.loads(run("--json", *query)[0])["result"] == result  # client only
            run("model", "cutoff", "--set", "-1", "--current-project")
            run("shutdown")
            assert global_cosine(json.loads(run("--json", *query)[0])["result"]) == 0  # daemon environment wins
            del env["BIGBRAIN_VECTOR_MIN_COSINE"]
            assert global_cosine(json.loads(run("--json", *query)[0])["result"]) == 0
            run("model", "cutoff", "--reset", "--current-project")
            run("shutdown")
            raw, bar = run("--json", *query, terminal=True)
            assert json.loads(raw)["result"] == result and not bar, bar

            run("record", "--current-project", "--key", "second", "--text", "queue recovery", "--source", "Recovery drill")
            raw, bar = run("--json", *query, terminal=True)
            assert json.loads(raw)["result"]["count"] >= 1 and b"1/1" in bar, bar

            # Update the tokenizer file in place at the bundle path. Even a
            # semantics-preserving byte change selects a fresh fingerprint.
            rules = model / "tokenizer.json"
            replacement = model / "replacement"
            original = rules.read_bytes()
            replacement.write_bytes(original + b"\n")
            replacement.replace(rules)
            raw, diagnostic = run("--json", *query)
            fallback = json.loads(raw)["result"]
            assert fallback.pop("fallback") == "model_cutoff_required" and b"model cutoff --set" in diagnostic
            raw, _ = run("--json", "query", "--current-project", "--include-global", "--mode", "associative", "--text", "queue")
            assert fallback == json.loads(raw)["result"]
            run("model", "cutoff", "--set", ".15", "--global")
            raw, bar = run("--json", *query, terminal=True)
            assert "fallback" not in json.loads(raw)["result"]
            assert b"recalculation project:blink-smoke [" in bar and bar.count(b"2/2") == 1, bar
            assert b"recalculation global [" in bar and b"invalidation" not in bar, bar
            before = cache_state()
            for tokenizer in (original, original + b"\n"):
                replacement.write_bytes(tokenizer)
                replacement.replace(rules)
                raw, bar = run("--json", *query, terminal=True)
                assert "fallback" not in json.loads(raw)["result"] and not bar, bar
                assert cache_state() == before
            print("Both Blink fingerprints reused their project and global vectors with unchanged cache bytes and timestamps")

            run("record", "--current-project", "--key", "third", "--text", "queue audit", "--source", "Audit log")
            context = ["--json", "context", "--text", "queue", "--session", "blink-smoke",
                       "--state-dir", str(root / "context-state")]
            raw, bar = run(*context, terminal=True)
            packet = json.loads(raw)["result"]
            assert any(m["id"] == first["id"] for m in packet["receipt"]["memories"])
            assert b"recalculation project:blink-smoke [" in bar and b"1/1" in bar, bar
            raw, bar = run(*context, "--preview", terminal=True)
            assert json.loads(raw)["result"]["text"] == packet["text"] and not bar, bar

            rules.write_text("{}")
            raw, diagnostic = run("--json", *query)
            assert json.loads(raw)["result"]["fallback"] == "model_unavailable"
            assert b"daemon.log" in diagnostic and "tokenizer.json" in (db / "daemon.log").read_text()
            rules.unlink()
            raw, _ = run("--json", *query)
            assert json.loads(raw)["result"]["fallback"] == "model_unavailable"
        finally:
            run("shutdown")

        controls = [("missing", root / "missing-bundle")]
        if potion := os.environ.get("BIGBRAIN_POTION_BASE_8M_BUNDLE"):
            controls.append(("incompatible", Path(potion).resolve(strict=True)))
        for state, path in controls:
            db = root / f"database-{state}"
            env["BIGBRAIN_EMBEDDINGS"] = str(path)
            try:
                run("record", "--current-project", "--key", "fallback", "--text", "queue", "--source", "Fallback control")
                raw, _ = run("--json", "model", "status", "--current-project")
                active = json.loads(raw)["result"]["active"]
                assert active["state"] == state and not active["ready"], active
                if state == "incompatible":
                    assert "config.json: expected normalized int8 embeddings" in active["problem"], active
                raw, diagnostic = run("--json", *query)
                fallback = json.loads(raw)["result"]
                assert fallback.pop("fallback") == "model_unavailable" and b"daemon.log" in diagnostic
                assert fallback["matches"][0]["source"] == "Fallback control"
                control, _ = run("--json", "query", "--current-project", "--include-global", "--mode", "associative", "--text", "queue")
                assert fallback == json.loads(control)["result"]
                print(f"Local model {state} returned the expected status and associative fallback")
            finally:
                run("shutdown")
    print("CLI passed: Blink cosine, TTY progress, JSON, project isolation, shared global cache, restart, single write, tokenizer replacement and fresh missing-model fallback")


if __name__ == "__main__":
    main(str(Path(sys.argv[1]).resolve()), Path(sys.argv[2]).resolve())
