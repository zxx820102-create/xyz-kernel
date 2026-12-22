"""Pack the memory-survival cartridge, verify it with Go and Python, run the product's own chain check, and run every command the README shows."""
import json
import os
from pathlib import Path
import re
import shlex
import shutil
import subprocess as sp
import sys
import tempfile
import unittest

REPO_ROOT = Path(__file__).resolve().parent.parent
CART_DIR = REPO_ROOT / "examples" / "cartridges" / "memory-survival"
CART_TSV = CART_DIR / "memory-survival-v1.tsv"
README = CART_DIR / "README.md"
PY_VERIFIER = REPO_ROOT / "verifiers" / "python" / "verify_xyz_v2.py"
# The sources are the authors' own summaries, not quotes from a page@revid.
HONEST_GRADES = {"我们推断", "假说", "候选"}
BIG_WORDS = ("文明共进", "螺旋共享", "人生记忆库", "主权")
GOAL = "离线可恢复的记忆闭环"


def run(cmd, **kw):
    return sp.run([str(c) for c in cmd], capture_output=True, text=True, encoding="utf-8", **kw)


def readme_commands(text):
    """Every command inside fenced sh blocks, with backslash continuations joined."""
    cmds = []
    for block in re.findall(r"```sh\n(.*?)```", text, re.S):
        cmds += [c.strip() for c in re.sub(r"\\\n", " ", block).splitlines() if c.strip()]
    return cmds


class LivingCartridgeTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls._tmp = tempfile.TemporaryDirectory(prefix="xyz-living-cart-")
        cls.root = Path(cls._tmp.name)
        exe = ".exe" if os.name == "nt" else ""
        cls.hyper = cls.root / ("xyz-hyper" + exe)
        cls.stage = cls.root / "stage"
        shutil.copytree(CART_DIR, cls.stage)
        run(["git", "-C", cls.stage, "init", "-q"]).check_returncode()
        run(["git", "-C", cls.stage, "add", "-f", "-A"]).check_returncode()
        b = run(["go", "build", "-o", cls.hyper, "./cmd/xyz-hyper"], cwd=REPO_ROOT)
        assert b.returncode == 0, b.stderr

    @classmethod
    def tearDownClass(cls):
        cls._tmp.cleanup()

    def rows(self):
        lines = [x for x in CART_TSV.read_text("utf-8").splitlines() if x.strip()]
        return [x.split("\t") for x in lines]

    def test_pack_and_dual_verify(self):
        out = self.root / "memory-survival-v1.xyz"
        pack = run([self.hyper, "pack", self.stage, out])
        self.assertEqual(pack.returncode, 0, pack.stderr)
        self.assertGreater(out.stat().st_size, 0)
        v_go = run([self.hyper, "verify", out])
        self.assertEqual(v_go.returncode, 0, v_go.stderr)
        v_py = run([sys.executable, "-B", PY_VERIFIER, out])
        self.assertEqual(v_py.returncode, 0, v_py.stderr)

    def test_product_chain_check_and_path(self):
        chk = run([self.hyper, "chain", "check", CART_TSV])
        self.assertEqual(chk.returncode, 0, chk.stdout + chk.stderr)
        self.assertEqual(json.loads(chk.stdout)["check"], "ok")
        for target in (GOAL, "可交给后来者的经验卡带"):
            p = run([self.hyper, "chain", "path", CART_TSV, target, "--mode", "B"])
            self.assertEqual(p.returncode, 0, p.stderr)
            self.assertEqual(json.loads(p.stdout)["Status"], "可达", target)

    def test_schema_and_blank_verdict(self):
        rows = self.rows()
        self.assertGreaterEqual(len(rows), 11)
        for r in rows:
            self.assertEqual(len(r), 16)
        for r in rows[1:]:
            self.assertEqual(r[12], "", "non-author verdict must stay blank until an independent review")
            self.assertEqual(r[11], "", "mechanical-check column must not be filled in for the reviewer")

    def test_sources_say_only_what_is_true(self):
        for r in self.rows()[1:]:
            self.assertIn(r[10], HONEST_GRADES, "no page@revid was read, so grade may not claim a verbatim quote")
            self.assertNotIn("实测", r[10])
            self.assertEqual(r[9], "", "no external revid exists, so the column stays empty")
        text = CART_TSV.read_text("utf-8") + README.read_text("utf-8")
        for w in BIG_WORDS:
            self.assertNotIn(w, text)
        self.assertNotIn("field-tested", README.read_text("utf-8"))

    def test_readme_commands_run(self):
        cmds = readme_commands(README.read_text("utf-8"))
        self.assertGreaterEqual(len(cmds), 4, "README should show the pack, verify and chain commands")
        outputs = {}
        for cmd in cmds:
            argv = shlex.split(cmd)
            if argv[:3] == ["go", "build", "-o"]:
                continue  # the test builds the binary itself
            argv = [str(self.hyper) if a == "./bin/xyz-hyper" else a for a in argv]
            argv = [str(self.stage) if a == "examples/cartridges/memory-survival" else a for a in argv]
            argv = [str(CART_TSV) if a == "examples/cartridges/memory-survival/memory-survival-v1.tsv" else a for a in argv]
            argv = [str(self.root / Path(a).name) if a.startswith("/tmp/") else a for a in argv]
            if argv[0] == "python3":
                argv[0] = sys.executable
            r = run(argv, cwd=REPO_ROOT)
            self.assertEqual(r.returncode, 0, cmd + "\n" + r.stdout + r.stderr)
            outputs[cmd] = r.stdout
            if "chain path" in cmd:
                self.assertEqual(json.loads(r.stdout)["Status"], "可达", "the README command must reach its target: " + cmd)
        self.assertTrue(any("chain path" in c for c in outputs), "README should show a chain command")


if __name__ == "__main__":
    unittest.main(verbosity=2)
