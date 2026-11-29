"""Check live model settings using a built CLI and two supplied offline fixtures."""
import gzip
import json
import math
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile


def glove_cosine(path):
    words = {}
    with gzip.open(path, "rt", encoding="utf-8") as stream:
        for line in stream:
            word, _, coords = line.partition(" ")
            if word in ("king", "queen"):
                words[word] = [float(v) for v in coords.split()]
                if len(words) == 2:
                    break
    a, b = words["king"], words["queen"]
    return sum(x * y for x, y in zip(a, b, strict=True)) / (math.hypot(*a) * math.hypot(*b))


def bundle_files(path):
    files = {}
    for entry in path.iterdir():
        stat = entry.stat()
        files[entry.name] = (stat.st_ino, stat.st_size, stat.st_mtime_ns)
    return files


def check(binary, blink, glove, root):
    env = dict(os.environ, XDG_DATA_HOME=str(root / "data-A"), XDG_CONFIG_HOME=str(root / "config"),
               GIT_CEILING_DIRECTORIES=str(root.parent),
               BIGBRAIN_EMBEDDINGS="", BIGBRAIN_VECTOR_INDEX="", BIGBRAIN_VECTOR_MIN_COSINE="")
    data_b = {"XDG_DATA_HOME": str(root / "data-B")}
    settings = root / "config/bigbrain/models.json"

    def run(*args, client=None, cwd=root):
        p = subprocess.run([binary, "--json", "--db", str(root / "db"), *args],
                           env=env | (client or {}), cwd=cwd, capture_output=True, timeout=60)
        assert p.returncode == 0, (args, p.stdout, p.stderr)
        result = json.loads(p.stdout)["result"]
        if args[0] == "query" and result.get("fallback") in ("model_missing", "model_incompatible", "model_settings_invalid"):
            assert os.fsencode(root / "db/daemon.log") in p.stderr, p.stderr
        return result

    def query(project, text="queue", client=None, cwd=root):
        scope = ["--project", project] if project else ["--current-project"]
        return run("query", *scope, "--include-global", "--mode", "hybrid", "--text", text, client=client, cwd=cwd)

    def blink_hit(project, **kwargs):
        result = query(project, **kwargs)
        hits = {m["source"] for m in result["matches"] if m["reason"].get("cosine", 0) > .999}
        assert "fallback" not in result and hits == {project, "shared"}, result

    entry, = run("model", "search")
    model_id, revision = entry["id"], entry["revision"]
    default_dir = Path(run("model", "dir")["models_directory"])
    directory = root / "shared models"
    run("model", "dir", str(directory))
    path = directory / model_id / revision
    session = {"BIGBRAIN_EMBEDDINGS": str(glove), "BIGBRAIN_VECTOR_INDEX": "off"}
    repo, first, second = (root / name for name in ("repo", "worktree-one", "worktree-two"))
    subprocess.run(["git", "init", "-q", repo], check=True)
    subprocess.run(["git", "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
                    "-c", "commit.gpgSign=false", "commit", "--allow-empty", "-qm", "Fixture"], cwd=repo, check=True)
    for worktree in (first, second):
        subprocess.run(["git", "worktree", "add", "-q", "--detach", worktree, "HEAD"], cwd=repo, check=True)
    outside = subprocess.run(["git", "rev-parse", "--is-inside-work-tree"], cwd=root, env=env, capture_output=True)
    assert outside.returncode != 0
    try:
        run("project", "init", "A", cwd=first)
        for p in ("A", "B"):
            run("record", "--project", p, "--key", "item-" + p, "--text", "queue", "--source", p)
        run("record", "--global", "--key", "item-global", "--text", "queue", "--source", "shared")
        run("record", "--project", "A", "--key", "royal", "--text", "king", "--source", "royal")
        daemon = run("status")
        # A started the daemon. B shares its config home and explicit database, with its own data home.
        shutil.copytree(blink, path)
        installed = run("model", "install", model_id, client=data_b)
        assert installed["path"] == str(path) and run("model", "list", client=data_b) == run("model", "list") == [installed]
        inode = path.stat().st_ino
        files = bundle_files(path)
        assert set(files) == {"config.json", "tokenizer.json", "model.safetensors"}
        assert list(path.parent.iterdir()) == [path]
        assert not default_dir.exists() and not (root / "data-B/bigbrain/models").exists()
        assert query("A")["fallback"] == "model_not_configured"
        run("model", "use", model_id, "--global", client=session)
        run("model", "use", entry["repo"] + "@" + revision, client=session, cwd=first)
        local = run("model", "dir", client=session)["configured"]
        assert [(s["scope"], s["source"], s["path"]) for s in local] == [
            ("global", "global", str(path)), ("project:A", "project", str(path))]
        ref = {"id": model_id, "revision": revision}
        assert json.loads(settings.read_bytes()) == {"version": 1, "models_directory": str(directory),
                                                    "global": ref, "projects": {"A": ref}}
        blink_hit("A", client=session)
        blink_hit("B", client=data_b)
        assert run("status", client=data_b) == daemon
        run("model", "reset", "--global")
        blink_hit("A", client=data_b)  # explicit --project outside the repository
        assert query(None, cwd=second, client=data_b) == query("A", client=data_b)
        assert query("B", client={"BIGBRAIN_EMBEDDINGS": str(glove)})["fallback"] == "model_not_configured"
        run("model", "use", model_id, "--global")
        inherited, = run("model", "inherit", cwd=second)["configured"]
        assert inherited["scope"] == "project:A" and inherited["source"] == "global"
        assert "projects" not in json.loads(settings.read_bytes())
        # An unavailable pin must never float to the catalog head or fall through to global.
        saved = settings.read_bytes()
        bad = json.loads(saved) | {"projects": {"A": ref | {"revision": "0" * 40}}}
        settings.write_text(json.dumps(bad))
        assert query("A")["fallback"] == "model_incompatible"
        blink_hit("B")
        settings.write_bytes(saved)
        empty = root / "another store"
        changed = run("model", "dir", str(empty), client=data_b)
        selected, = changed["configured"]
        assert changed["directory_source"] == "global" and selected["state"] == "missing"
        assert selected["path"] == str(empty / model_id / revision)
        assert run("model", "list") == [] and not run("model", "search")[0]["installed"]
        assert query("A", client=data_b)["fallback"] == "model_missing" and not empty.exists()
        assert run("status", client=data_b) == daemon and path.stat().st_ino == inode and bundle_files(path) == files
        reset = run("model", "dir", "--reset")
        assert reset["directory_source"] == "default" and reset["models_directory"] == str(default_dir)
        # The client can see an installed revision while the daemon's default store is empty.
        client_config = root / "config-B"
        (client_config / "bigbrain").mkdir(parents=True)
        (client_config / "bigbrain/models.json").write_bytes(saved)
        other_client = data_b | {"XDG_CONFIG_HOME": str(client_config)}
        assert run("model", "dir", client=other_client)["configured"][0]["state"] == "installed"
        assert query("A", client=other_client)["fallback"] == "model_missing"
        assert str(default_dir / model_id / revision) in (root / "db/daemon.log").read_text()
        run("model", "dir", str(directory))
        blink_hit("A")
        # Change a weight in place. The file remains a loadable int8 table.
        with (path / "model.safetensors").open("r+b", buffering=0) as f:
            f.seek(-1, os.SEEK_END)
            original = f.read(1)
            f.seek(-1, os.SEEK_END)
            f.write(bytes([original[0] ^ 1]))
            assert query("A")["fallback"] == "model_incompatible"
            assert run("model", "dir")["configured"][0]["state"] == "incompatible"
            f.seek(-1, os.SEEK_END)
            f.write(original)
        blink_hit("B")
        assert run("status") == daemon and path.stat().st_ino == inode
        print(f"Blink daemon {daemon['instance_id']} (PID {daemon['pid']}): two data homes, two linked worktrees, "
              "explicit outside project, one bundle, live use/inherit/reset, missing, incompatible and recovery")

        run("model", "dir", str(empty))
        run("shutdown")
        expected = glove_cosine(glove)
        legacy = {"BIGBRAIN_EMBEDDINGS": str(glove)}
        for client in (legacy, session | {"BIGBRAIN_EMBEDDINGS": "/client-only"}):
            result = query("A", "queen", client)
            match = next(m for m in result["matches"] if m["source"] == "royal")
            actual = match["reason"]["cosine"]
            assert abs(actual - expected) <= 1e-6 and "fallback" not in result, result
        print(f"GloVe daemon {run('status')['instance_id']}: king/queen cosine {actual:.9f}, "
              f"reference {expected:.9f}, client-only overrides ignored")
        assert str(glove) not in settings.read_text() and not empty.exists()
        run("shutdown")
        assert query("A", client=session)["fallback"] == "vector_index_disabled"
        assert query("A")["fallback"] == "vector_index_disabled"
        print(f"Disabled daemon {run('status')['instance_id']}: vector_index_disabled on both clients")
    finally:
        run("shutdown")


if __name__ == "__main__":
    binary, blink, glove = (Path(arg).resolve() for arg in sys.argv[1:])
    with tempfile.TemporaryDirectory(prefix="bigbrain-model-settings-") as temp:
        check(binary, blink, glove, Path(temp))
