#!/usr/bin/env python3
"""Coverage ratchet gate (G1, per-package since TT-12).

usage: covcheck.py <go-test-output-file> <baseline-file>

Input is the output of `go test -cover ./...`.
The baseline file has one `<package> <percent>` pair per line (whitespace
separated, `#` starts a comment). <package> is the import path relative to the
module root, e.g. `kernel` or `cmd/xyz-hyper`.

Fails (exit 1) when:
  * the go test output contains a FAIL line (defence in depth beyond exit codes),
  * a package named in the baseline has no "coverage: N%" line,
  * a package that prints a coverage line is neither in the baseline nor in
    EXEMPT below (a new package must not slip past the gate unseen),
  * any package has coverage < baseline - 0.5 (ratchet),
  * kernel coverage < 85.0 (hard floor, kept from the one-package era), or
  * the baseline file is not in the two-column format.

A baseline may only be raised by a human merger in a reviewed commit, never by
this script. Lowering one, or adding an EXEMPT entry, changes the ruler and
belongs to the owner.
"""
import re
import sys

KERNEL_FLOOR = 85.0
SLACK = 0.5

# package -> reason it is not ratcheted. Keep this list short and honest.
EXEMPT = {
    "examples/quickstart": "demo program run by `make verify-all` (go run ./examples/quickstart); "
                           "it has no tests of its own, so its 0.0% is not a signal",
}

LINE = re.compile(r"^(?:ok|FAIL)?\s*(\S+)\s+(?:\S+\s+)?coverage:\s+([0-9.]+)%", re.M)


def parse_baseline(path):
    base = {}
    for n, raw in enumerate(open(path, encoding="utf-8"), 1):
        line = raw.split("#", 1)[0].strip()
        if not line:
            continue
        parts = line.split()
        if len(parts) != 2 or not re.fullmatch(r"[0-9]+(\.[0-9]+)?", parts[1]):
            raise ValueError(f"{path}:{n}: expected '<package> <percent>', got {raw.strip()!r}")
        if parts[0] in base:
            raise ValueError(f"{path}:{n}: duplicate package {parts[0]!r}")
        base[parts[0]] = float(parts[1])
    if not base:
        raise ValueError(f"{path}: no '<package> <percent>' lines")
    return base


def rel(pkg, known):
    """Map an import path to a module-relative name by longest matching suffix."""
    best = None
    for k in known:
        if (pkg == k or pkg.endswith("/" + k)) and (best is None or len(k) > len(best)):
            best = k
    return best


def main(argv):
    if len(argv) != 3:
        print("usage: covcheck.py <go-test-output-file> <baseline-file>", file=sys.stderr)
        return 2
    out = open(argv[1], encoding="utf-8", errors="replace").read()
    try:
        baseline = parse_baseline(argv[2])
    except ValueError as e:
        print(f"COVERAGE FAIL: bad baseline: {e}")
        return 1
    if re.search(r"^(--- FAIL|FAIL\b)", out, re.M):
        print("COVERAGE FAIL: go test output contains FAIL lines")
        return 1

    known = list(baseline) + list(EXEMPT)
    seen = {}
    unlisted = []
    for m in LINE.finditer(out):
        pkg, cov = m.group(1), float(m.group(2))
        k = rel(pkg, known)
        if k is None:
            unlisted.append(pkg)
        else:
            seen[k] = cov

    bad = []
    for pkg in unlisted:
        bad.append(f"{pkg} prints a coverage line but is not in the baseline and not exempt")
    for pkg, base in baseline.items():
        if pkg not in seen:
            bad.append(f"{pkg}: no coverage line in go test output")
            continue
        cov = seen[pkg]
        if cov < base - SLACK:
            bad.append(f"{pkg}={cov}% dropped below baseline {base}% - {SLACK} (ratchet)")
    if "kernel" in seen and seen["kernel"] < KERNEL_FLOOR:
        bad.append(f"kernel={seen['kernel']}% below hard floor {KERNEL_FLOOR}%")
    if bad:
        for b in bad:
            print(f"COVERAGE FAIL: {b}")
        return 1

    parts = ", ".join(f"{p}={seen[p]}% (>= {baseline[p] - SLACK:g})" for p in baseline)
    print(f"COVERAGE RATCHET PASS: {len(baseline)} packages guarded: {parts}")
    for p, why in EXEMPT.items():
        if p in seen:
            print(f"  exempt: {p}={seen[p]}% ({why})")
    raisable = [p for p in baseline if seen[p] >= baseline[p] + 1.0]
    if raisable:
        print("  baseline can be raised by a merger for: " + ", ".join(f"{p} -> {seen[p]}" for p in raisable))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
