"""Check live model settings. Set BIGBRAIN_BLINK_ENGLISH_BUNDLE to also test catalog switches."""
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

    def status(*args, client=None, cwd=root):
        return run("model", "status", *args, client=client, cwd=cwd)

    stopped = status(client={"BIGBRAIN_EMBEDDINGS": "/client-only"})
    assert stopped["scope"] == "global" and stopped["active"] is None
    assert stopped["daemon"]["state"] == "stopped" and not (root / "db").exists()

    bad_db = root / "not-a-database"
    bad_db.write_text("fixture")
    unreachable = run("--db", str(bad_db), "model", "status", "--global")
    assert unreachable["daemon"]["state"] == "unavailable" and unreachable["active"] is None
    assert unreachable["problem"] and bad_db.read_text() == "fixture" and not (root / "db").exists()

    def query(project, text="queue", client=None, cwd=root):
        scope = ["--project", project] if project else ["--current-project"]
        return run("query", *scope, "--include-global", "--mode", "hybrid", "--text", text, client=client, cwd=cwd)

    def blink_hit(project, **kwargs):
        result = query(project, **kwargs)
        hits = {m["source"] for m in result["matches"] if m["reason"].get("cosine", 0) > .999}
        assert "fallback" not in result and hits == {project, "shared"}, result

    entry, = run("model", "search", "blink-multilingual")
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
        report = status(client=session | {"BIGBRAIN_VECTOR_MIN_COSINE": "-1"}, cwd=second)
        active = report["active"]
        assert report["scope"] == "project:A" and report["daemon"] == daemon
        assert active["ready"] and active["state"] == "ready" and "fallback" not in active
        assert report["configured"]["state"] == "installed"
        assert active["model"] == report["configured"]["model"] == {
            "id": model_id, "repo": entry["repo"], "revision": revision, "format": "blink",
            "path": str(path), "source": "project", "identity_source": "catalog", "path_source": "global"}
        assert active["models_directory"] == str(directory) and active["directory_source"] == "global"
        assert active["min_cosine"] == entry["default_min_cosine"] and active["cutoff_source"] == "catalog"
        assert active["vector_enabled"] and active["vector_source"] == "default"
        run("model", "cutoff", "--set", "0.83", "--project", "A")
        updated = status("--project", "A")
        assert updated["daemon"] == daemon and updated["active"]["min_cosine"] == 0.83
        assert updated["active"]["cutoff_source"] == "project"
        run("model", "cutoff", "--reset", "--project", "A")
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
        assert status("--project", "A")["active"]["model"]["source"] == "global"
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
        assert run("model", "list") == [] and not run("model", "search", model_id)[0]["installed"]
        assert query("A", client=data_b)["fallback"] == "model_missing" and not empty.exists()
        missing = status("--project", "A", client=data_b)
        assert missing["configured"]["state"] == missing["active"]["state"] == "missing"
        assert not missing["active"]["ready"] and "install" in missing["active"]["problem"]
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
            broken = status("--global")
            assert broken["configured"]["state"] == broken["active"]["state"] == "incompatible"
            assert broken["active"]["fallback"] == "model_incompatible" and "aside" in broken["active"]["problem"]
            f.seek(-1, os.SEEK_END)
            f.write(original)
        blink_hit("B")
        assert run("status") == daemon and path.stat().st_ino == inode
        print(f"Blink daemon {daemon['instance_id']} (PID {daemon['pid']}): two data homes, two linked worktrees, "
              "explicit outside project, one bundle, live use/inherit/reset, missing, incompatible and recovery")

        english = os.environ.get("BIGBRAIN_BLINK_ENGLISH_BUNDLE")
        if english:
            candidate, = run("model", "search", "blink-english")
            shutil.copytree(english, directory / candidate["id"] / candidate["revision"])
            assert run("model", "install", candidate["id"])["installed"]
            cache = root / "db/memory.lbug.vectors"

            def check_selection(selected):
                blink_hit("A")  # project and global vectors are both visible
                active = status("--project", "A")["active"]
                assert active["ready"] and active["model"]["revision"] == selected["revision"]
                assert active["cutoff_source"] == "catalog" and active["min_cosine"] == selected["default_min_cosine"]
                # Pinned king/queen cosines: English 0.093862, multilingual 0.507821.
                result = query("A", "queen")
                royal = [m for m in result["matches"] if m["source"] == "royal"]
                assert "fallback" not in result
                if selected["id"] == "blink-english":
                    assert not royal, royal
                else:
                    assert len(royal) == 1 and abs(royal[0]["reason"]["cosine"] - 0.507821) < 1e-6

            check_selection(entry)
            run("model", "use", candidate["id"], "--project", "A")
            check_selection(candidate)
            warm = cache.read_bytes(), cache.stat().st_mtime_ns
            run("shutdown")
            check_selection(candidate)
            run("model", "inherit", "--project", "A")
            check_selection(entry)
            run("model", "use", candidate["id"], "--project", "A")
            check_selection(candidate)
            assert warm == (cache.read_bytes(), cache.stat().st_mtime_ns)
            run("model", "inherit", "--project", "A")
            print("Both catalog cutoffs and rankings verified across restart and switches, with unchanged warm cache")

        run("model", "dir", str(empty))
        run("shutdown")
        expected = glove_cosine(glove)
        legacy = {"BIGBRAIN_EMBEDDINGS": str(glove)}
        for client in (legacy, session | {"BIGBRAIN_EMBEDDINGS": "/client-only"}):
            result = query("A", "queen", client)
            match = next(m for m in result["matches"] if m["source"] == "royal")
            actual = match["reason"]["cosine"]
            assert abs(actual - expected) <= 1e-6 and "fallback" not in result, result
        report = status("--project", "A", client=session)
        assert report["configured"]["state"] == "missing" and report["active"]["ready"]
        assert report["active"]["model"] == {"path": str(glove), "format": "word2vec", "source": "environment", "path_source": "environment"}
        assert report["active"]["min_cosine"] == 0.45 and report["active"]["cutoff_source"] == "default"
        print(f"GloVe daemon {run('status')['instance_id']}: king/queen cosine {actual:.9f}, "
              f"reference {expected:.9f}, client-only overrides ignored")
        assert str(glove) not in settings.read_text() and not empty.exists()
        run("shutdown")
        assert query("A", client=session)["fallback"] == "vector_index_disabled"
        assert query("A")["fallback"] == "vector_index_disabled"
        active = status("--global")["active"]
        assert not active["ready"] and not active["vector_enabled"] and active["vector_source"] == "environment"
        assert active["fallback"] == "vector_index_disabled"
        print(f"Disabled daemon {run('status')['instance_id']}: vector_index_disabled on both clients")
        run("shutdown")
        query("A", client={"BIGBRAIN_EMBEDDINGS": str(blink), "BIGBRAIN_VECTOR_MIN_COSINE": "0.72"})
        active = status("--global")["active"]
        assert active["ready"] and active["min_cosine"] == 0.72 and active["cutoff_source"] == "environment"
        assert active["model"]["path"] == str(blink) and active["model"]["source"] == "environment"
        assert active["model"]["repo"] == entry["repo"] and active["model"]["revision"] == revision
        print(f"Daemon-effective status: recognized local Blink, environment minimum {active['min_cosine']}, "
              "configured intent independent of client overrides")
    finally:
        run("shutdown")


if __name__ == "__main__":
    binary, blink, glove = (Path(arg).resolve() for arg in sys.argv[1:])
    with tempfile.TemporaryDirectory(prefix="bigbrain-model-settings-") as temp:
        check(binary, blink, glove, Path(temp))
