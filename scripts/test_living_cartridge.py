"""Verify packing, dual-language verification, and offline causal tracing of the living cartridge."""
from pathlib import Path
import shutil
import subprocess as sp
import sys
import tempfile
import unittest

REPO_ROOT = Path(__file__).resolve().parent.parent
CART_DIR = REPO_ROOT / "examples" / "cartridges" / "memory-survival"
CART_TSV = CART_DIR / "memory-survival-v1.tsv"
PY_VERIFIER = REPO_ROOT / "verifiers" / "python" / "verify_xyz_v2.py"


class LivingCartridgeTests(unittest.TestCase):
    def test_pack_dual_verify_and_trace_causal_path(self):
        with tempfile.TemporaryDirectory(prefix="xyz-living-cart-") as tmp:
            root = Path(tmp)
            hyper = root / "xyz-hyper"
            out_xyz = root / "memory-survival-v1.xyz"
            stage = root / "stage"
            shutil.copytree(CART_DIR, stage)
            sp.run(["git", "-C", str(stage), "init", "-q"], check=True)
            sp.run(["git", "-C", str(stage), "add", "-f", "-A"], check=True)
            sp.run(["go", "build", "-o", str(hyper), "./cmd/xyz-hyper"], cwd=REPO_ROOT, check=True)

            # 1. Pack into a real .xyz v2.0 capsule.
            pack = sp.run([str(hyper), "pack", str(stage), str(out_xyz)], capture_output=True, text=True)
            self.assertEqual(pack.returncode, 0, pack.stderr)
            self.assertTrue(out_xyz.is_file() and out_xyz.stat().st_size > 0)

            # 2. Verify with both Go and independent Python v2 verifier.
            v_go = sp.run([str(hyper), "verify", str(out_xyz)], capture_output=True, text=True)
            self.assertEqual(v_go.returncode, 0, v_go.stderr)
            v_py = sp.run([sys.executable, "-B", str(PY_VERIFIER), str(out_xyz)], capture_output=True, text=True)
            self.assertEqual(v_py.returncode, 0, v_py.stderr)

            # 3. Verify 16-column TSV structure and real causal chain connectivity offline.
            rows = [line.split("\t") for line in CART_TSV.read_text("utf-8").splitlines() if line.strip()]
            self.assertGreaterEqual(len(rows), 11)
            self.assertEqual(len(rows[0]), 16)
            edges = {}
            for r in rows[1:]:
                self.assertEqual(len(r), 16)
                self.assertEqual(r[12], "", "non-author verdict must remain blank before independent review")
                edges.setdefault(r[2], []).append(r[3])
            # BFS from 跨平台AI对话导出 -> 离线主权记忆闭环
            seen, queue = {"跨平台AI对话导出"}, ["跨平台AI对话导出"]
            while queue:
                cur = queue.pop(0)
                for nxt in edges.get(cur, []):
                    if nxt not in seen:
                        seen.add(nxt)
                        queue.append(nxt)
            self.assertIn("离线主权记忆闭环", seen)
            self.assertIn("跨行业经验螺旋共享", seen)


if __name__ == "__main__":
    unittest.main(verbosity=2)
