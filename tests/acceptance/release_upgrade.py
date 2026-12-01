"""Verify a real v8 install, replacement and offline restore with native packages."""

import argparse
import hashlib
import json
import os
import shutil
import subprocess
from pathlib import Path


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def verify(root, old, current, plugin):
    root.mkdir(mode=0o700)
    db, state, config = (root / name for name in ("database", "state", "plugin-config"))
    projects = {name: root / name for name in ("ReleaseA", "ReleaseB")}
    for project in projects.values():
        project.mkdir()
        subprocess.run(["git", "init", "-q", project], check=True)
    config.mkdir(mode=0o700)
    pointer = config / "executable.path"
    driver = plugin / "scripts/bigbrain"
    environment = dict(
        os.environ,
        PLUGIN_DATA=str(config),
        BIGBRAIN_CODEX_STATE=str(state),
        CODEX_THREAD_ID="v8-writer",
        BIGBRAIN_EMBEDDINGS=str(root / "unavailable-embeddings"),
        BIGBRAIN_VECTOR_INDEX="",
    )

    def run(*args, in_project="ReleaseA", body=None, error=None):
        proc = subprocess.run(
            [driver, "--json", "--db", db, *args],
            cwd=projects[in_project],
            env=environment,
            input=json.dumps(body) if body is not None else None,
            capture_output=True,
            text=True,
            timeout=30,
            check=False,
        )
        assert proc.stdout, (args, proc.returncode, proc.stderr)
        envelope = json.loads(proc.stdout)
        if error:
            assert proc.returncode and envelope["error"]["code"] == error, (
                args,
                envelope,
            )
            return envelope["error"]
        assert proc.returncode == 0, (args, envelope, proc.stderr)
        return envelope["result"]

    def select(binary):
        pointer.write_text(str(binary) + "\n")

    def record(key, text, scope):
        return (
            "record",
            *scope,
            "--key",
            key,
            "--text",
            text,
            "--source",
            "Release fixture",
        )

    def query(scope, identifier, in_project="ReleaseA"):
        matches = run("query", *scope, "--id", identifier, in_project=in_project)[
            "matches"
        ]
        return [item["id"] for item in matches]

    local = record(
        "keep", "Keep the release gateway receipt.", ("--project", "ReleaseA")
    )
    erased = record(
        "erase", "Retired release gateway receipt.", ("--project", "ReleaseA")
    )
    forbidden = record("new", "Downgrade write forbidden.", ("--project", "ReleaseA"))
    b_only = record("b", "B private release gateway.", ("--project", "ReleaseB"))
    public = record("shared", "Shared release gateway.", ("--global",))
    handoff = {
        "producer": "release-fixture",
        "memory": {
            "type": "decision",
            "text": "Check the release gateway.",
            "source": "fixture/release-gateway",
        },
        "evidence": {
            "type": "observation",
            "text": "Release gateway smoke test succeeded.",
            "source": "fixture/smoke",
        },
    }

    select(old)
    for name in projects:
        run("project", "init", name, in_project=name)
    keep_id = run(*local)["id"]
    erased_id = run(*erased)["id"]
    peer_id, shared_id = run(*b_only)["id"], run(*public)["id"]
    remove = ("delete", "--project", "ReleaseA", "--key", "remove", "--id", erased_id)
    run(*remove)
    saved = run("handoff", "stage", body=handoff)
    saved = run("handoff", "save", "--id", saved["id"], "--revision", "1")
    assert saved["status"] == "saved"
    handoff_ids = saved["manifest"]["ids"]
    assert len(handoff_ids) == 2 and saved["manifest"]["link_id"]
    original_history = run("history", "--project", "ReleaseA", "--id", keep_id)

    def verify_existing(session):
        assert run(*local) == {"id": keep_id, "replayed": True}
        run(*erased, error="RESOURCE_DELETED")
        assert run(*remove) == {"id": erased_id, "replayed": True}
        assert (
            run("history", "--project", "ReleaseA", "--id", keep_id)["memory"]
            == original_history["memory"]
        )
        assert query(("--current-project",), peer_id) == []
        assert query(("--current-project",), keep_id, in_project="ReleaseB") == []
        assert query(("--current-project",), shared_id, in_project="ReleaseB") == []
        assert query(
            ("--current-project", "--include-global"), shared_id, in_project="ReleaseB"
        ) == [shared_id]
        assert query(("--current-project",), erased_id) == []
        packet = run("context", "--session", session, "--preview")
        assert all(identifier in packet["text"] for identifier in handoff_ids)
        assert "fixture/release-gateway" in packet["text"]
        assert len(packet["text"].encode()) == packet["receipt"]["bytes"] <= 8192
        fallback = run(
            "query",
            "--current-project",
            "--mode",
            "hybrid",
            "--text",
            "release gateway",
        )
        assert fallback["fallback"] == "model_unavailable"
        assert keep_id in [item["id"] for item in fallback["matches"]]
        return packet["receipt"]["bytes"]

    old_bytes = verify_existing("old-reader")
    assert "capabilities" not in run("status")
    select(current)
    assert "capabilities" not in run("status")
    assert verify_existing("legacy-daemon-reader") == old_bytes
    select(old)
    run("shutdown")
    image = db / "memory.lbug"
    backup = root / "backup-v8"
    shutil.copytree(db, backup)
    state_backup = root / "backup-plugin-state"
    shutil.copytree(state, state_backup)
    original_digest = digest(image)
    assert original_digest == digest(backup / image.name)

    try:
        select(current)
        assert run("status")["state"] == "stopped"
        migrated_bytes = verify_existing("new-reader")
        capabilities = run("status")["capabilities"]
        assert capabilities["read"] and capabilities["write"]
        select(old)
        assert verify_existing("old-client-on-new-daemon") == migrated_bytes
        select(current)
        run("shutdown")
        assert verify_existing("reopened-reader") == migrated_bytes == old_bytes
        run("shutdown")

        migrated = root / "upgraded-copy"
        shutil.copytree(db, migrated)
        select(old)
        run(*forbidden, error="DATABASE_INCOMPATIBLE")
        select(current)
        assert verify_existing("after-refusal") == old_bytes
        run("shutdown")

        select(old)
        restored = db / (image.name + ".restore")
        shutil.copy2(backup / image.name, restored)
        os.replace(restored, image)
        assert original_digest == digest(image)
        state.rename(root / "upgraded-plugin-state")
        shutil.copytree(state_backup, state)
        assert verify_existing("rollback-reader") == old_bytes
        assert "capabilities" not in run("status")
        return {
            "v8_image_sha256": original_digest,
            "copy_restored_byte_identically": True,
            "legacy_receipts": {"success": keep_id, "tombstoned": erased_id},
            "handoff_ids": handoff_ids,
            "handoff_link_id": saved["manifest"]["link_id"],
            "recovered_handoff_bytes": migrated_bytes,
            "fallback": "model_unavailable",
            "scoped_retrieval": "verified",
            "new_capabilities": capabilities,
            "cross_version_clients": "legacy reads and replays verified both ways",
            "downgrade_refusal": "DATABASE_INCOMPATIBLE",
            "reopen_and_rollback_replay": "verified",
        }
    finally:
        run("shutdown")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("root", "old", "current", "plugin"):
        parser.add_argument(name, type=Path)
    args = parser.parse_args()
    print(
        json.dumps(verify(*(path.resolve() for path in vars(args).values())), indent=2)
    )
