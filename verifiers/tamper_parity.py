#!/usr/bin/env python3
"""Negative cross-language parity for Universal .xyz v2.0 (0 external deps).

Takes one VALID .xyz file, flips exactly 1 bit at many positions (header magic,
header outer-SHA-256, payload start/middle/end, gzip trailer, very last byte),
plus truncations below the 40-byte header, and requires that the Go CLI, the
Python verifier and the Rust verifier ALL reject every mutant with exit code 1
(a verifier rejection - not a crash, not a usage error 2, not 127 missing binary).
The unmutated baseline must be accepted (exit 0) by all three, otherwise the
whole test is meaningless and fails.

Part 2 (TT-09): the shared *inner-layer* vectors in testdata/vectors/ (*.cap + *.expect).
Each vector is resealed (outer SHA recomputed), so the outer layer cannot catch it; only the
inner layers can (blob hash, gzip cap, Merkle root, Ed25519 signature). A .expect file has
  code=OK | ERR_XYZ_...   Go and Python must exit 0 (OK) or exit 1 with that code on stderr
  rust=outer-only|reject  outer-only: the Rust verifier checks only magic + outer SHA, so it
                          must exit 0 AND say OUTER-ONLY (never claim a parity it did not
                          check); reject: it must exit 1 like the others.

usage: tamper_parity.py [<valid.xyz> <go-bin> <python-verifier.py> <rust-bin>]
With no arguments it uses testdata/vectors/good.cap and the CI build outputs
(bin/xyz-hyper, verifiers/python/verify_xyz_v2.py, bin/xyz-verify-rust; .exe on Windows).
"""
import os
import subprocess
import sys
import tempfile

HEADER = 40
ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
VECTORS = os.path.join(ROOT, "testdata", "vectors")


def flip(raw: bytes, byte_idx: int, bit: int) -> bytes:
    b = bytearray(raw)
    b[byte_idx] ^= 1 << bit
    out = bytes(b)
    diff = sum(bin(x ^ y).count("1") for x, y in zip(raw, out))
    assert diff == 1 and len(out) == len(raw), "mutant must differ by exactly 1 bit"
    return out


def mutants(raw: bytes):
    n = len(raw)
    mid = HEADER + (n - HEADER) // 2
    pos = [
        ("header/magic-first-bit", 0, 0),
        ("header/magic-last-bit", 7, 7),
        ("header/outer-sha-first-bit", 8, 0),
        ("header/outer-sha-last-bit", 39, 7),
        ("payload/first-byte", HEADER, 0),
        ("payload/middle-bit0", mid, 0),
        ("payload/middle-bit7", mid, 7),
        ("tail/gzip-crc32-first-byte", n - 8, 0),
        ("tail/gzip-isize-first-byte", n - 4, 3),
        ("tail/last-byte-bit0", n - 1, 0),
        ("tail/last-byte-bit7", n - 1, 7),
    ]
    for name, i, bit in pos:
        yield name, flip(raw, i, bit)
    for cut in (0, 1, 8, 39):
        yield f"truncated/{cut}B", raw[:cut]
    yield "truncated/header-only-40B", raw[:HEADER]
    yield "truncated/last-byte-cut", raw[:-1]


def run(cmd):
    p = subprocess.run(cmd, capture_output=True, text=True, encoding="utf-8", errors="replace", timeout=120)
    return p.returncode, p.stdout, p.stderr


def read_expect(path: str) -> dict:
    out = {}
    with open(path, encoding="utf-8") as f:
        for line in f.read().splitlines():
            if "=" in line:
                k, v = line.split("=", 1)
                out[k.strip()] = v.strip()
    return out


def check_vectors(verifiers: dict, failures: list) -> int:
    names = sorted(n[:-4] for n in os.listdir(VECTORS) if n.endswith(".cap")) if os.path.isdir(VECTORS) else []
    if len(names) < 5:
        failures.append(f"vectors: expected >=5 *.cap in {VECTORS}, found {len(names)}")
    cases = 0
    for name in names:
        exp_path = os.path.join(VECTORS, name + ".expect")
        if not os.path.exists(exp_path):
            failures.append(f"vector {name}: missing .expect")
            continue
        exp = read_expect(exp_path)
        code, rust = exp.get("code", ""), exp.get("rust", "")
        path = os.path.join(VECTORS, name + ".cap")
        for lang, cmd in verifiers.items():
            cases += 1
            rc, out, err = run(cmd + [path])
            tag = f"vector {name} [{lang}]"
            if lang == "rust" and rust == "outer-only":
                if rc != 0:
                    failures.append(f"{tag}: outer-only expected exit 0, got {rc} {err.strip()[:100]}")
                elif "OUTER-ONLY" not in out:
                    failures.append(f"{tag}: exit 0 but output does not say OUTER-ONLY (would imply content was checked): {out.strip()[:140]}")
                elif "parity" in out.lower() or "Go==Python" in out:
                    failures.append(f"{tag}: output still claims cross-language parity: {out.strip()[:140]}")
            elif code == "OK" and (lang != "rust" or rust != "reject"):
                if rc != 0:
                    failures.append(f"{tag}: good vector rejected rc={rc} {err.strip()[:120]}")
            else:
                if rc != 1:
                    failures.append(f"{tag}: expected exit 1 ({code}), got {rc}")
                elif code not in err:
                    failures.append(f"{tag}: exit 1 but stderr lacks {code}: {err.strip()[:140]}")
                elif "PASS" in out or "VERIFIED" in out:
                    failures.append(f"{tag}: printed success marker on tampered vector")
    return cases


def main() -> int:
    if len(sys.argv) == 1:
        ext = ".exe" if os.name == "nt" else ""
        valid = os.path.join(VECTORS, "good.cap")
        go_bin = os.path.join(ROOT, "bin", "xyz-hyper" + ext)
        py_ver = os.path.join(ROOT, "verifiers", "python", "verify_xyz_v2.py")
        rs_bin = os.path.join(ROOT, "bin", "xyz-verify-rust" + ext)
    elif len(sys.argv) == 5:
        valid, go_bin, py_ver, rs_bin = sys.argv[1:]
    else:
        print(__doc__, file=sys.stderr)
        return 2
    verifiers = {
        "go": [go_bin, "verify"],
        "python": [sys.executable, "-B", py_ver],
        "rust": [rs_bin],
    }
    raw = open(valid, "rb").read()
    assert len(raw) > HEADER + 16, "fixture too small"

    failures = []
    for lang, cmd in verifiers.items():
        rc, out, err = run(cmd + [valid])
        if rc != 0:
            failures.append(f"BASELINE {lang}: valid file rejected rc={rc} {err.strip()[:120]}")

    # Fresh private dir; mutants are left in place (no deletion by policy).
    work = tempfile.mkdtemp(prefix="xyz-tamper-")
    cases = 0
    for name, data in mutants(raw):
        path = os.path.join(work, name.replace("/", "__") + ".xyz")
        with open(path, "wb") as f:
            f.write(data)
        for lang, cmd in verifiers.items():
            cases += 1
            rc, out, err = run(cmd + [path])
            if rc != 1:
                failures.append(f"{name} [{lang}]: expected exit 1, got {rc}")
            elif not err.strip():
                failures.append(f"{name} [{lang}]: exit 1 but empty stderr (no rejection reason)")
            elif "PASS" in out or "VERIFIED" in out:
                failures.append(f"{name} [{lang}]: printed success marker on tampered file")

    vec_cases = check_vectors(verifiers, failures)
    cases += vec_cases

    if failures:
        print("TAMPER PARITY FAIL:", file=sys.stderr)
        for f in failures:
            print("  " + f, file=sys.stderr)
        return 1
    print(f"TAMPER PARITY PASS: {cases} mutant x verifier checks (outer-layer mutants: Go, Python, Rust all reject; "
          f"inner-layer vectors: {len(os.listdir(VECTORS)) // 2} resealed vectors vs .expect; "
          f"baseline accepted; mutants in {work})")
    return 0


if __name__ == "__main__":
    sys.exit(main())
