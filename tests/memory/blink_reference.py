"""Generate token IDs and normalized vectors using the official, local-only reference.

Usage: python tests/memory/blink_reference.py [--english | --code] [verified-bundle-directory [output.json]]
With no argument, regenerate the small deterministic fixture used by make test.
"""
import argparse
import base64
import hashlib
from importlib import import_module
from importlib.metadata import version
import json
import os
from pathlib import Path
import subprocess
import tempfile

import numpy as np
from model2vec import StaticModel
from safetensors.numpy import save_file
from tokenizers import AddedToken, Tokenizer, models, normalizers, pre_tokenizers

ROOT = Path(__file__).resolve().parents[2]
OUT = ROOT / "internal/blink/testdata"
VERSIONS = {"model2vec": "0.11.0", "model2vec-rs": "0.5.1", "tokenizers": "0.23.3", "numpy": "2.4.4"}
for package, pin in VERSIONS.items():
    if version(package) != pin:
        raise RuntimeError(f"Install {package}=={pin} to regenerate these goldens")

# Include extra tokens after the 512th and unknowns before a finite token limit.
CASES = [
    ("english", "Concurrent updates keep the queue busy.", None),
    ("portuguese", "Ação, São Paulo: decisões e café.", None),
    ("decomposed", "Ac\u0327a\u0303o, Sa\u0303o Paulo: deciso\u0303es e cafe\u0301.", None),
    ("code", "src/cache_v2/FlushLeaseJournal.go::Put_ID(x86-64)", None),
    ("special", "this[UNK]queue[CLS][MASK][unk]next", None),
    ("added_words", "東京東京都!目录：東京都ward MiXeDaMiXeD mixed", None),
    ("normalization", "A\u0001B\u200dC\ue000 Ｋ İ Σ 中한\ufffd? $ + ✨", None),
    ("category_boundaries", "a\U0001cf00b c\u0378d e\U00011fffz f\u1734g q\U000111c9v", None),
    ("chinese_range_boundary", "a\U0002b892b c\U0002b91fd e\U0002b920f", None),
    ("long_word", "ação" * 54 + "x", None),
    ("long_sequence", "queue " * 550 + "recovery " * 90, None),
    ("unknown_before_limit", "\U0010ffff ! ! ! ! queue recovery", 5),
    ("character_limit", "                 queue", 2),
    ("multibyte_character_limit", "\u00a0" * 4 + "a" + "\u00a0" * 5 + "!", 2),
    ("greek_scalar_sigma", "ΟΣ", None),
    ("dotted_i", "İ I I\u0307", None),
    ("mixed_lowercase", "cache Ɤ queue", None),
    *((f"lowercase_u{cp:04x}", chr(cp), None) for cp in
      (0xA7CB, 0xA7D2, 0xA7D4, 0xA7DC, 0xA7DD, 0xA7E2, 0xAB6C, 0xAB6D)),
    ("empty", "", None),
    ("unknown", "\U0010ffff [UNK]", None),
]

FINITE_CASES = [
    ("word_100", "a" * 100, None),
    ("word_101", "a" * 101, None),
    ("multibyte_tokens", "東京 café οσ", None),
    # One token per punctuation mark. Distinct final IDs expose off-by-one cuts.
    ("tokens_8191", "!" * 8190 + "?", None),
    ("tokens_8192", "!" * 8191 + "?", None),
    ("tokens_8193", "!" * 8191 + "?.", None),
    ("unknown_slot_8192", "!" * 8191 + "[UNK]?", None),
]

ENGLISH_CASES = FINITE_CASES + [
    # The English median is six bytes. At limit 2 the 12th scalar is kept.
    ("scalar_pre_cap", "\u00a0" * 11 + "?.", 2),
]

CODE_CASES = FINITE_CASES + [
    # The code vocabulary has a seven-byte median.
    ("scalar_pre_cap", "\u00a0" * 13 + "?.", 2),
    ("long_identifier", "FlushLeaseJournal" * 5 + "Snapshot.commit()", None),
    ("source_paths", r"internal/cache_v2/reader_test.go C:\src\café\main.rs:42", None),
    ("operators", "items[i+1] != nil && ns::entry<T>::get()?.id == n >> 2", None),
    ("unicode_identifier", "func Δοκιμή(東京_ø: usize) -> bool", None),
    ("literal_specials", "[PAD][CLS]queue[UNK][SEP]", None),
    ("failed_word_slot_8192", "!" * 8191 + "FlushLeaseJournal" * 6 + "?", None),
]


def synthetic_bundle(path):
    specials = ["[PAD]", "[UNK]", "[CLS]", "[SEP]", "[MASK]"]
    words = "concurrent updates keep the queue busy acao sao paulo decisoes e cafe src cache v2 flush lease journal go put id x86 64 this next abc k i σ 中 recovery".split()
    pieces = list("abcdefghijklmnopqrstuvwxyz0123456789.,:/_()-?[]!$+")
    vocab = list(dict.fromkeys(specials + words + pieces + ["##" + c for c in pieces]))
    # Give the eight lowercase results distinct rows. Uppercase spellings
    # remain unknown if the runtime misses a mapping.
    vocab += ["ɤ", "ꟓ", "ꟕ", "ƛ", "ɷ", "ɼ", "ꭋ", "ꭌ", "οσ", "ος", "i\u0307"]
    # Like the release vocabulary, this has different median lengths in
    # UTF-8 bytes and Unicode scalars, so the finite-limit case detects either unit.
    vocab += list("東京都大阪市北上海道深圳")
    tokenizer = Tokenizer(models.WordPiece({w: i for i, w in enumerate(vocab)}, unk_token="[UNK]"))
    tokenizer.normalizer = normalizers.BertNormalizer(clean_text=True, handle_chinese_chars=True, strip_accents=True, lowercase=True)
    tokenizer.pre_tokenizer = pre_tokenizers.Sequence([pre_tokenizers.BertPreTokenizer(), pre_tokenizers.FixedLength(32)])
    tokenizer.add_special_tokens(specials)
    tokenizer.add_tokens([AddedToken(text, normalized=False) for text in ("東京", "東京都", "MiXeD")])
    tokenizer.save(str(path / "tokenizer.json"), pretty=True)
    (path / "config.json").write_text(json.dumps({"normalize": True, "embedding_dtype": "int8", "max_length": None}))
    i, j = np.indices((tokenizer.get_vocab_size(), 256))
    table = ((i * 17 + j * 7) % 251 - 125).astype(np.int8)
    save_file({"embeddings": table}, str(path / "model.safetensors"))


def generate(path, output, probes_to_run=CASES):
    trace = os.environ.get("BIGBRAIN_BLINK_TRACE")
    if not trace:
        raise RuntimeError("Set BIGBRAIN_BLINK_TRACE to the pinned blink_trace executable (docs/MEMORY-EVALUATION.md)")
    model = StaticModel.from_pretrained(path)
    cases = []
    inputs = [(text, model.max_length if limit is None else limit) for _, text, limit in probes_to_run]
    # The observer records the IDs consumed by the very encode call that
    # returns each traced vector, after the character cap, token cap and UNK filter.
    probes = {"tokenizer": model.tokenizer.to_str(), "normalize": model.normalize, "cases": inputs}
    result = subprocess.run([trace, str(path)], input=json.dumps(probes), text=True, stdout=subprocess.PIPE, check=True)
    for (name, text, limit), (_, max_length), (ids, traced) in zip(probes_to_run, inputs, json.loads(result.stdout), strict=True):
        vector = np.asarray(traced, dtype=np.float32)
        wheel_vector = model.encode(text, max_length=max_length)
        rows = model.embedding[ids].sum(axis=0, dtype=np.int64)
        norm = np.linalg.norm(rows)
        pooled = rows / norm if norm else np.zeros_like(vector)
        if bool(norm) != bool(vector.any()) or bool(norm) != bool(wheel_vector.any()):
            raise ValueError(f"{name}: pooled IDs disagree with vector availability")
        for expected in (wheel_vector, pooled):
            np.testing.assert_allclose(vector, expected, atol=1e-6, rtol=0, equal_nan=False, err_msg=name)
        cases.append({"name": name, "text": text, "max_length": limit, "ids": ids,
                      "f32le": base64.b64encode(vector.astype("<f4").tobytes()).decode()})
    # Keep each expected token sequence together in the checked-in diff.
    blocks = []
    for case in cases:
        fields = [f'      "{key}": {json.dumps(value, ensure_ascii=False)}' for key, value in case.items()]
        blocks.append("    {\n" + ",\n".join(fields) + "\n    }")
    hashes = {
        name: hashlib.sha256(Path(import_module(name).__file__).read_bytes()).hexdigest()
        for name in ("model2vec.model", "model2vec_rs.model2vec_rs", "tokenizers.tokenizers")
    }
    output.write_text('{\n  "versions": ' + json.dumps(VERSIONS) + ',\n  "module_sha256": '
                      + json.dumps(hashes) + ',\n  "cases": [\n'
                      + ",\n".join(blocks) + "\n  ]\n}\n")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    variants = parser.add_mutually_exclusive_group()
    variants.add_argument("--english", dest="release", action="store_const", const="blink-english")
    variants.add_argument("--code", dest="release", action="store_const", const="blink-code")
    parser.add_argument("bundle", type=Path, nargs="?")
    parser.add_argument("output", type=Path, nargs="?")
    args = parser.parse_args()
    if args.bundle:
        bundle = args.bundle.resolve()
        release = args.release or "blink"
        for line in (ROOT / "scripts" / f"{release}.sha256").read_text().splitlines():
            checksum, name = line.split()
            if hashlib.sha256((bundle / name).read_bytes()).hexdigest() != checksum:
                raise ValueError(f"{name}: incorrect release checksum")
        extra = {"blink-english": ENGLISH_CASES, "blink-code": CODE_CASES}.get(release, [])
        generate(bundle, args.output or OUT / f"{release}.json", CASES + extra)
    elif args.release:
        parser.error("pass the verified bundle directory for " + args.release)
    else:
        with tempfile.TemporaryDirectory() as d:
            bundle = Path(d)
            synthetic_bundle(bundle)
            generate(bundle, OUT / "synthetic.json")
            (OUT / "tokenizer.json").write_bytes((bundle / "tokenizer.json").read_bytes())
