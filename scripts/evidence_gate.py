"""Repeat named regressions, with a local, source-bound test receipt.
Run from the repository root after staging any new source files.
"""
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
from datetime import datetime, timezone

RECEIPT = Path("bin/regression-receipt.json")
MANIFEST = Path("scripts/regressions.json")


def command(*argv):
    return subprocess.check_output(argv).decode().strip()


def snapshot():
    # Hash checked-out bytes (not just HEAD), executable mode and paths. Do not
    # follow symlinks or copy the working tree or test logs into the receipt.
    paths = subprocess.check_output(["git", "ls-files", "-z"]).split(b"\0")
    other = subprocess.check_output(["git", "ls-files", "--others", "--exclude-standard", "-z"])
    if other:
        raise ValueError("Untracked files: use a clean worktree or stage only intended sources")
    h = hashlib.sha256()
    for raw in sorted(set(paths) - {b""}):
        p = Path(os.fsdecode(raw))
        if p.is_symlink() or not p.is_file():
            raise ValueError("Require a regular, complete checkout")
        h.update(raw + b"\0" + bytes([bool(p.stat().st_mode & 0o111)]))
        h.update(hashlib.sha256(p.read_bytes()).digest())
    return {"head": command("git", "rev-parse", "HEAD"), "source_sha256": h.hexdigest()}


def collect(spec):
    required = {}
    for case in spec:
        package, name, area = case["package"], case["test"], case["area"]
        key = (package, name)
        if (not re.fullmatch(r"Test[A-Za-z0-9_]+", name) or key in required
                or package not in ("kernel", "kernel/capsule", "cmd/xyz-hyper", "cmd/xyz-memory") or not area):
            raise ValueError("Invalid or duplicate regression")
        required[key] = area
    if not required:
        raise ValueError("No regressions specified")
    return required


def verdict(required, events, code):
    seen, passed, failed = set(), set(), set()
    module = "github.com/zxx820102-create/xyz-kernel/"
    for event in events:
        package = event.get("Package", "")
        if not package.startswith(module):
            continue
        test = event.get("Test", "")
        key = package[len(module):], test.split("/")[0]
        if key not in required:
            continue
        action = event.get("Action")
        if action in ("skip", "fail"):
            failed.add(key)
        if key[1] == test:
            if action == "run":
                seen.add(key)
            if action == "pass" and key in seen:
                passed.add(key)
    missing = (set(required) - passed) | failed
    return {"ok": code == 0 and not missing,
            "results": [dict(package=p, test=n, area=a, passed=(p, n) not in missing)
                        for (p, n), a in required.items()]}


def self_test():
    spec = {("kernel", "TestOne"): "counterexample"}
    def event(action, test="TestOne", package="kernel"):
        return dict(Package="github.com/zxx820102-create/xyz-kernel/" + package,
                    Test=test, Action=action)
    good = [event("run"), event("pass")]
    if not verdict(spec, good, 0)["ok"]:
        raise ValueError("valid control rejected")
    for data, code in [([], 0), (good[1:], 0), (good, 1),
                       (good + [event("skip", "TestOne/sub")], 0),
                       (good + [event("fail")], 0),
                       ([event(a, package="cmd/xyz-hyper") for a in ("run", "pass")], 0)]:
        if verdict(spec, data, code)["ok"]:
            raise ValueError("invalid control accepted")


def preserve_cases(current):
    base = os.environ.get("XYZ_REGRESSION_BASE") or command("git", "rev-parse", "HEAD")
    if not re.fullmatch(r"[a-f0-9]{40,64}", base):
        raise ValueError("Require a full base revision")
    # A clean first adoption is permitted when the old tree had no registry.
    if command("git", "ls-tree", "--name-only", base, "--", str(MANIFEST)):
        prior = collect(json.loads(command("git", "show", base + ":" + str(MANIFEST))))
        if set(prior) - set(current):
            raise ValueError("A required regression disappeared relative to " + base)
    return base


def run():
    RECEIPT.parent.mkdir(exist_ok=True)
    if RECEIPT.exists():
        RECEIPT.unlink()
    self_test()
    wanted = collect(json.loads(MANIFEST.read_text(encoding="utf-8")))
    base = preserve_cases(wanted)
    initial = snapshot()
    pattern = "^(" + "|".join(sorted({n for _, n in wanted})) + ")$"
    argv = ["go", "test", "-count=1", "-race", "-json", "-run", pattern,
            "./cmd/xyz-hyper", "./kernel", "./kernel/capsule", "./cmd/xyz-memory"]
    proc = subprocess.run(argv, stdout=subprocess.PIPE,
                          env=dict(os.environ, XYZ_FAMILY_REQUIRED="1", GOWORK="off",
                                   GOFLAGS="", GOPROXY="off", GOTOOLCHAIN="local"))
    result = verdict(wanted, (json.loads(row) for row in proc.stdout.splitlines()), proc.returncode)
    memory_checks = {}
    for name in ("test_import", "roundtrip"):
        memory_checks[name] = subprocess.run(
            [sys.executable, "-IBS", "scripts/memory/" + name + ".py"]).returncode == 0
    result.update(base=base, memory=memory_checks)
    unchanged = initial == snapshot()
    result.update(initial, schema="xyz.regression.v1", stable=unchanged,
                  when=datetime.now(timezone.utc).isoformat(), go=command("go", "version"),
                  node=command("node", "--version"), python=sys.version.split()[0],
                  exit_code=proc.returncode)
    result["ok"] = result["ok"] and unchanged and all(memory_checks.values())
    with tempfile.NamedTemporaryFile("w", dir=RECEIPT.parent, delete=False) as f:
        json.dump(result, f, ensure_ascii=True, indent=2)
        f.write("\n")
    os.replace(f.name, RECEIPT)
    for row in result["results"]:
        if not row["passed"]:
            print("FAIL or missing:", row["package"], row["test"])
    print("PASS" if result["ok"] else "FAIL", len(wanted), "required tests, stable source:",
          unchanged, "receipt:", RECEIPT)
    return 0 if result["ok"] else 1


if __name__ == "__main__":
    sys.exit(run())
