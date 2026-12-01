"""Reproduce the four preregistered training synthesis calls."""

import argparse
from pathlib import Path

from behavior_cases import TRAINING
from behavior_pilot import verify_freeze
from behavior_synthesis import observe_training, stable_fields, synthesize
from qualified_loop import load
from transfer_actor import encoded, sha


def prepare(root):
    verify_freeze()
    output = root / "synthesis"
    output.mkdir(mode=0o700, parents=True, exist_ok=True)
    for family in TRAINING:
        observation = observe_training(family)
        destination = output / family
        if destination.exists():
            audit = load(destination / "audit.json")
            if audit["status"] != "delivered":
                raise RuntimeError(f"Preserved failed training assignment: {family}")
            assert sha((destination / "admitted.json").read_bytes()) == sha(
                encoded(observation)
            )
            answer = load(destination / "response.json")
        else:
            answer, audit = synthesize(observation, destination)
        assert answer and stable_fields(answer), (family, audit.get("error"))
        print(family, audit["status"], flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("root", type=Path)
    prepare(parser.parse_args().root.resolve())
