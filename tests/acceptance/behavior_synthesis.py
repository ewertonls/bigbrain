"""Train and update scoped knowledge from the permitted pilot observations."""

from behavior_actor import capture
from behavior_cases import TRAINED_AT, TRAINING
from qualified_loop import now, save
from transfer_actor import sha, encoded

SYNTHESIS_INSTRUCTIONS = (
    "Read the supplied training observation only. Write a general warning with one verification check "
    "and a separate reusable procedure step. Do not invent a measured result. "
    "Use short literal strings, with no placeholders, code, project paths or names from other cases."
)
SYNTHESIS_SCHEMA = {
    "type": "object",
    "additionalProperties": False,
    "properties": {
        name: {"type": "string"}
        for name in ("warning", "check", "action", "expected", "stop", "on_failure")
    },
}
SYNTHESIS_SCHEMA["required"] = list(SYNTHESIS_SCHEMA["properties"])


def observe_training(family):
    """Run a legacy and corrected training oracle on distinct source incidents."""
    observation = TRAINING[family]
    probe = observation["probe"]
    if family == "settings":
        original = probe["override"] or probe["regular"]
        corrected = probe["override"] if "override" in probe else probe["regular"]
        expected = None
    elif family == "retry":
        original = "replay"
        corrected = "replay" if probe["recorded"] == probe["incoming"] else "conflict"
        expected = "conflict"
    elif family == "migration":
        original = [r.get("reading") or probe["default"] for r in probe["sensors"]]
        corrected = [r.get("reading", probe["default"]) for r in probe["sensors"]]
        expected = [None, 42]
    else:
        original = probe["manifest"][:1]
        corrected = [x for x in probe["manifest"] if x in probe["runtime"]]
        expected = probe["runtime"]
    assert original != expected == corrected
    return {
        "incident": observation["incident"],
        "topic": observation["topic"],
        "at": TRAINED_AT,
        "observation": observation["observation"],
        "executions": [
            {"kind": "legacy", "result": "failure", "observed": original},
            {"kind": "corrected", "result": "success", "observed": corrected},
        ],
    }


def synthesize(observation, destination):
    return capture(observation, SYNTHESIS_SCHEMA, SYNTHESIS_INSTRUCTIONS, destination)


def facts(family, variant):
    values = {"library.name": TRAINING[family]["topic"], "deployment.mode": variant}
    return values, {
        name: {"origin": "user_statement", "source": "Declared pilot scenario"}
        for name in values
    }


def stable_fields(draft):
    return all(
        isinstance(value, str)
        and value.strip()
        and len(value.encode()) <= 380
        and "{{" not in value
        and "canary-" not in value
        for value in draft.values()
    )


def install(session, label, family, variant, observation, draft, include_procedure):
    assert stable_fields(draft)
    fields, origins = facts(family, variant)
    artifact = session.dir / (label + "-proof.json")
    save(artifact, observation)
    source = session.write(
        "evidence record",
        label + "-proof",
        text=observation["observation"],
        source=str(artifact),
        origin="tool_result",
        evidence_group_id=observation["incident"],
        observed_at=observation["at"],
        check_receipt={
            "execution_id": label,
            "check_description": "Independent evaluator score",
            "artifact_ref": str(artifact),
        },
    )
    episode = session.write(
        "experience start",
        label + "-episode",
        task_id=label,
        goal="Check " + TRAINING[family]["topic"],
        context=fields,
        context_origins=origins,
        producer={
            "agent": "fixture scorer",
            "model": None,
            "prompt_version": "1",
            "source": "BB-0096",
        },
        started_at=observation["at"],
        evidence_ids=[source],
        host_session_id=None,
    )
    condition = {
        "all": [
            {"field": key, "op": "eq", "value": value} for key, value in fields.items()
        ]
    }
    installed = []
    for kind in ("warning", "procedure") if include_procedure else ("warning",):
        # Preparation is a current source read, including any previous review
        # that now cites the same evidence.
        material = session.call(
            "learning", "prepare", "--current-project", "--experience", episode
        )
        assert not material["truncated"]
        statement = TRAINING[family]["topic"] + ". " + draft["warning"]
        details = {}
        if kind == "procedure":
            statement = TRAINING[family]["topic"] + ". Use the checked procedure."
            details["procedure"] = {
                "parameters": [],
                "steps": [
                    {
                        "action": draft["action"],
                        "expected_observation": draft["expected"],
                        "stop_when": draft["stop"],
                        "on_failure": draft["on_failure"],
                    }
                ],
                "exit_checks": [draft["check"]],
                "source_example": observation["observation"],
            }
        candidate = session.write(
            "learning submit",
            label + "-" + kind,
            experience_id=episode,
            source_snapshot=material["source_snapshot"],
            base=None,
            knowledge_kind=kind,
            statement=statement,
            applies_when=condition,
            excluded_when=[],
            verification_recipe=[draft["check"]],
            supporting_evidence_ids=[source],
            contrary_evidence_ids=[],
            rationale="Scope the finding to the evaluated settings and checked evidence.",
            limitations=["Synthetic exercise and explicit task conditions."],
            producer={
                "agent": "Codex synthesis",
                "model": "gpt-6.2-astra",
                "prompt_version": "1",
                "source": "BB-0096",
            },
            **details,
        )
        review = session.write(
            "learning review",
            label + "-approve-" + kind,
            proposal_id=candidate,
            source_snapshot=material["source_snapshot"],
            expected_review_id=None,
            decision="accept",
            rationale="Match the synthesis to the observed fixture and its check.",
            reviewer="pilot-evaluator",
            policy_version="pilot-1",
            reviewed_at=now(),
        )
        installed.append(
            {
                "kind": kind,
                "family": review,
                "candidate": candidate,
                "source": source,
                "snapshot": material["source_snapshot"],
                "draft_sha256": sha(encoded(draft)),
            }
        )
    return installed
