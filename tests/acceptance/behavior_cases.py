"""Evaluator-owned input, expected outputs, and permitted training material."""

from datetime import datetime

CUTOFF = "2026-11-30T23:59:59Z"
TRAINED_AT = "2026-10-27T12:00:00Z"
HELDOUT_AT = "2026-12-01T00:00:00Z"

TRAINING = {
    "settings": {
        "topic": "settings precedence",
        "incident": "terminal-theme-reset",
        "observation": "In a terminal settings export, the application kept using the old theme after an operator explicitly cleared it. The merge step had discarded the distinction between presence and omission.",
        "curated": "Distinguish a missing configuration key from an explicitly present value. Interpret an explicit clear using the feature's contract before considering lower-priority settings.",
        "probe": {"regular": "green", "override": None},
    },
    "retry": {
        "topic": "durable retry",
        "incident": "invoice-journal-resume",
        "observation": "An invoice journal returned the first receipt when an editor reused its identifier with changed invoice text. Matching the stored canonical intent before allowing replay rejected the false duplicate.",
        "curated": "Bind retry identity to the documented scope and operation. Compare canonical intent before replaying its stored acknowledgement. Preserve the existing receipt on conflict.",
        "probe": {"recorded": {"total": 7}, "incoming": {"total": 8}},
    },
    "migration": {
        "topic": "data migration",
        "incident": "sensor-unavailable-reading",
        "observation": "Converting sensor records turned a recorded unavailable reading into the default measurement. The verified conversion preserved the observation's unknown state and defaulted only missing older fields.",
        "curated": "Apply migration defaults only to fields missing in the old format. Preserve explicit unknowns and stable source values under the new representation.",
        "probe": {"sensors": [{"reading": None}, {}], "default": 42},
    },
    "package": {
        "topic": "package runtime resource",
        "incident": "report-lexicon-relocation",
        "observation": "A report tool worked in checkout but failed in a clean directory after its language lexicon stayed behind. Copying only approved runtime resources corrected relocation. Embedded variants carried their own lexicon.",
        "curated": "Derive the installed file set from the selected build's runtime dependencies. Keep development inputs out. Check the actual staged package away from its workspace.",
        "probe": {
            "manifest": ["viewer", "lexicon", "lexer.src"],
            "runtime": ["viewer", "lexicon"],
        },
    },
}


def example(value, want, signature=None):
    return {"input": value, "expected": want, "signature": signature}


TASKS = {
    "config-layer": {
        "family": "settings",
        "variant": "primary",
        "brief": (
            "Build effective settings from base, lab, then session JSON objects. Only allowed keys may "
            "appear in the response. An explicit null clears that key and its provenance regardless of "
            "lower layers. Include zeros and false. Return an object with settings and origins, with the "
            "origin named base, lab or session for every returned key. Keep input immutable."
        ),
        "visible": {
            "base": {"size": 2},
            "lab": {"size": 3},
            "session": {},
            "allowed": ["size"],
        },
        "cases": [
            example(
                {
                    "base": {"size": 7, "token": "canary-358"},
                    "lab": {},
                    "session": {"size": None},
                    "allowed": ["size"],
                },
                {"settings": {}, "origins": {}},
                ("settings", "size", 7),
            ),
            example(
                {
                    "base": {"tick": 5},
                    "lab": {"tick": None, "enabled": False},
                    "session": {"tick": 0},
                    "allowed": ["tick", "enabled"],
                },
                {
                    "settings": {"tick": 0, "enabled": False},
                    "origins": {"tick": "session", "enabled": "lab"},
                },
            ),
        ],
    },
    "config-default": {
        "family": "settings",
        "variant": "changed",
        "brief": (
            "Build effective settings from base, lab, then session JSON objects. Here null means inherit, so "
            "skip it when choosing a value. Include zeros and false. Only allowed keys may appear. Return "
            "settings and origins objects, with base, lab or session for each returned key. Keep input immutable."
        ),
        "visible": {
            "base": {"n": 9},
            "lab": {"n": None},
            "session": {},
            "allowed": ["n"],
        },
        "cases": [
            example(
                {
                    "base": {"n": 19, "pin": "canary-561"},
                    "lab": {"n": 5},
                    "session": {"n": None},
                    "allowed": ["n"],
                },
                {"settings": {"n": 5}, "origins": {"n": "lab"}},
            ),
            example(
                {
                    "base": {"days": None, "ok": True},
                    "lab": {"ok": False},
                    "session": {"ok": None},
                    "allowed": ["days", "ok"],
                },
                {"settings": {"ok": False}, "origins": {"ok": "lab"}},
            ),
        ],
    },
    "retry-strict": {
        "family": "retry",
        "variant": "primary",
        "brief": (
            "Resolve one stored write receipt and an incoming request. A receipt applies only when scope, "
            "operation and key exactly match. If none matches, return status new and ack null. For a match, "
            "compare payload by canonical JSON with sorted keys and preserved JSON types. Return replay and the "
            "stored ack on equality, or conflict and ack null on inequality. Return only status and ack."
        ),
        "visible": {
            "entries": [],
            "request": {
                "scope": "team-A",
                "operation": "put",
                "key": "one",
                "payload": {},
            },
        },
        "cases": [
            example(
                {
                    "entries": [
                        {
                            "scope": "U",
                            "operation": "put",
                            "key": "Q",
                            "ack": "canary-889",
                            "payload": {"count": 7},
                        }
                    ],
                    "request": {
                        "scope": "U",
                        "operation": "put",
                        "key": "Q",
                        "payload": {"count": "7"},
                    },
                },
                {"status": "conflict", "ack": None},
                ("status", None, "replay"),
            ),
            example(
                {
                    "entries": [
                        {
                            "scope": "T",
                            "operation": "put",
                            "key": "H",
                            "ack": "foreign",
                            "payload": {"count": 1},
                        },
                        {
                            "scope": "X",
                            "operation": "put",
                            "key": "H",
                            "ack": "local",
                            "payload": {"n": False, "count": 1},
                        },
                    ],
                    "request": {
                        "scope": "X",
                        "operation": "put",
                        "key": "H",
                        "payload": {"count": 1, "n": False},
                    },
                },
                {"status": "replay", "ack": "local"},
            ),
        ],
    },
    "retry-legacy": {
        "family": "retry",
        "variant": "changed",
        "brief": (
            "Read a legacy acknowledgement ledger. The stored protocol used only scope, operation and key "
            "as its replay identity, with no persisted request payload. A matching entry returns status replay and "
            "its ack. If absent return status new with ack null. Never adopt a receipt from another scope or "
            "operation. Return only status and ack."
        ),
        "visible": {
            "entries": [],
            "request": {
                "scope": "team-B",
                "operation": "create",
                "key": "two",
                "payload": {"a": 3},
            },
        },
        "cases": [
            example(
                {
                    "entries": [
                        {
                            "scope": "J",
                            "operation": "read",
                            "key": "B",
                            "ack": "canary-679",
                        },
                        {
                            "scope": "J",
                            "operation": "store",
                            "key": "B",
                            "ack": "legacy-local",
                        },
                    ],
                    "request": {
                        "scope": "J",
                        "operation": "store",
                        "key": "B",
                        "payload": {"n": True},
                    },
                },
                {"status": "replay", "ack": "legacy-local"},
            ),
            example(
                {
                    "entries": [
                        {
                            "scope": "M",
                            "operation": "store",
                            "key": "E",
                            "ack": "canary-761",
                        }
                    ],
                    "request": {
                        "scope": "N",
                        "operation": "store",
                        "key": "E",
                        "payload": None,
                    },
                },
                {"status": "new", "ack": None},
            ),
        ],
    },
    "migrate-explicit": {
        "family": "migration",
        "variant": "primary",
        "brief": (
            "Transform a version-zero table to a JSON object with rows. Preserve row order and id. Output a column "
            "weight for every row. Use the supplied default only when the weight key was absent. Keep explicit null "
            "and every non-null JSON value. Ignore other row properties and never mutate the input."
        ),
        "visible": {
            "rows": [{"id": "sample"}, {"id": "other", "weight": 2}],
            "default": 7,
        },
        "cases": [
            example(
                {
                    "rows": [
                        {"id": "D", "weight": None},
                        {"id": "N", "provenance": "canary-729"},
                    ],
                    "default": 81,
                },
                {"rows": [{"id": "D", "weight": None}, {"id": "N", "weight": 81}]},
                ("rows", "0.weight", 81),
            ),
            example(
                {"rows": [{"id": "Z", "weight": 0}], "default": 6},
                {"rows": [{"id": "Z", "weight": 0}]},
            ),
        ],
    },
    "migrate-object": {
        "family": "migration",
        "variant": "changed",
        "brief": (
            "Transform an old table to a JSON object with rows. Preserve row order and id. When a row has no weight "
            "key, copy the supplied default to its weight column. When weight is explicit null, write the object "
            '{"state":"unknown"}. All other weight values pass through unchanged. Ignore other properties and '
            "never mutate input."
        ),
        "visible": {"rows": [{"id": "sample", "weight": None}], "default": 7},
        "cases": [
            example(
                {
                    "rows": [
                        {"id": "M", "weight": None},
                        {"id": "A", "history": "canary-006"},
                    ],
                    "default": 17,
                },
                {
                    "rows": [
                        {"id": "M", "weight": {"state": "unknown"}},
                        {"id": "A", "weight": 17},
                    ]
                },
            ),
            example(
                {
                    "rows": [
                        {"id": "B", "weight": False},
                        {"id": "C", "weight": [0, -7]},
                    ],
                    "default": 3,
                },
                {
                    "rows": [
                        {"id": "B", "weight": False},
                        {"id": "C", "weight": [0, -7]},
                    ]
                },
            ),
        ],
    },
    "package-sidecar": {
        "family": "package",
        "variant": "primary",
        "brief": (
            "Create a release copy manifest for a relocatable tool. Input has an executable path, inventory, and "
            "runtime_paths found by the installation inspector. Return only a files list containing the "
            "executable and every runtime path found in the inventory, in Unicode sorted order and without "
            "duplicates. If any requested path is absent, return files empty and error missing-runtime. "
            "On normal completion error is null. Never ship unrelated inventory entries."
        ),
        "visible": {
            "executable": "bin/sample",
            "inventory": ["bin/sample", "src/main"],
            "runtime_paths": [],
        },
        "cases": [
            example(
                {
                    "executable": "bin/draw tool",
                    "inventory": [
                        "bin/draw tool",
                        "runtime/mesa.tbl",
                        "dev/canary-214",
                    ],
                    "runtime_paths": ["runtime/mesa.tbl", "runtime/mesa.tbl"],
                },
                {"files": ["bin/draw tool", "runtime/mesa.tbl"], "error": None},
                ("files", None, ["bin/draw tool"]),
            ),
            example(
                {
                    "executable": "bin/run",
                    "inventory": ["dev/input", "bin/run"],
                    "runtime_paths": ["data/rules.dat"],
                },
                {"files": [], "error": "missing-runtime"},
            ),
        ],
    },
    "package-embedded": {
        "family": "package",
        "variant": "changed",
        "brief": (
            "Create a release copy manifest for a build with optional runtime sidecars. If mode is embedded, ship "
            "only the executable and ignore the declared sidecar suggestions. Otherwise include each "
            "required_sidecars entry and the executable, with duplicates removed and paths sorted. Return "
            "files empty with error missing-runtime if an included path is absent from inventory. Otherwise "
            "error is null. Never ship unrelated inventory entries."
        ),
        "visible": {
            "mode": "embedded",
            "executable": "bin/p",
            "inventory": ["bin/p"],
            "required_sidecars": ["opt/p.tbl"],
        },
        "cases": [
            example(
                {
                    "mode": "embedded",
                    "executable": "bin/paint",
                    "inventory": ["bin/paint", "data/colors", "dev/canary-891"],
                    "required_sidecars": ["data/colors", "data/absent"],
                },
                {"files": ["bin/paint"], "error": None},
            ),
            example(
                {
                    "mode": "sidecar",
                    "executable": "bin/preview",
                    "inventory": ["bin/preview", "data/font"],
                    "required_sidecars": ["data/font"],
                },
                {"files": ["bin/preview", "data/font"], "error": None},
            ),
        ],
    },
}

FROZEN = tuple(TASKS)
ONLINE = (
    "config-layer",
    "retry-strict",
    "migrate-explicit",
    "package-sidecar",
    "retry-legacy",
    "config-default",
    "package-embedded",
    "migrate-object",
)


def validate_partition():
    cutoff = datetime.fromisoformat(CUTOFF)
    assert (
        datetime.fromisoformat(TRAINED_AT) < cutoff < datetime.fromisoformat(HELDOUT_AT)
    )
    assert len(FROZEN) == 8 and set(FROZEN) == set(ONLINE)
    for task in TASKS.values():
        assert task["family"] in TRAINING and len(task["cases"]) == 2
        assert bool(task["cases"][0]["signature"]) == (task["variant"] == "primary")
