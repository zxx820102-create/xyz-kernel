"""Local-only comparison. Neither CI nor the Go implementation imports this."""
import hashlib
import json
from pathlib import Path
import re
import subprocess
import sys


def run(*args, raw):
    return subprocess.run(args, input=raw, stdout=subprocess.PIPE, check=True).stdout


def main(cli, script, source):
    raw = Path(source).read_bytes()
    sha = hashlib.sha256(raw).hexdigest()
    py = run(sys.executable, "-IB", script, "/dev/stdin", raw=raw).decode().strip()
    m = re.fullmatch(
        r"从根可达 (\d+)/(\d+) 步（(\d+\.\d%)，保守口径）；带“许愿”的收录步 "
        r"(\d+) 条、从根走得到 (\d+) 条；弱连通分量 (\d+) 个；链源 sha256 ([a-f0-9]{12})", py)
    if not m:
        raise SystemExit(f"unexpected reach-now.py output: {py!r}")
    num, den, pct, wish, hit, weak, prefix = m.groups()
    expected = [int(num), int(den), pct, int(weak), [int(hit), int(wish)], prefix]
    report = json.loads(run(cli, "chain", "reach", "/dev/stdin", raw=raw))
    legacy = report["Legacy"]
    w = legacy["WishReach"]
    actual = [legacy["Num"], legacy["Den"], legacy["Pct"], legacy["WeakComponents"],
              [w["Num"], w["Den"]], report["SrcSHA"][:12]]
    if report["SrcSHA"] != sha or actual != expected:
        raise SystemExit(f"mismatch {sha}: Go {actual}, Python {expected}")
    golden = json.loads(Path("kernel/chain/testdata/frozen.golden").read_bytes())
    if sha not in golden or golden[sha] != actual:
        raise SystemExit(f"missing or mismatched frozen golden: {sha} {actual}")
    print(f"6/6 {actual}, SHA256 {sha}, frozen golden OK")


if __name__ == "__main__":
    main(*sys.argv[1:])
