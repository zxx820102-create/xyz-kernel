"""Unit test for scripts/release_turtle_check.py (Trial #81 4-promise release gate)."""
from pathlib import Path
import json
import subprocess as sp
import sys
import tempfile
import unittest

SCRIPT = Path(__file__).with_name("release_turtle_check.py")
REPO_ROOT = SCRIPT.parent.parent


class ReleaseTurtleCheckTests(unittest.TestCase):
    def test_refuses_missing_binary(self):
        proc = sp.run([sys.executable, "-I", "-S", str(SCRIPT), "/nonexistent/xyz-memory"], capture_output=True, text=True)
        self.assertNotEqual(proc.returncode, 0)
        self.assertIn("all_passed", proc.stderr)

    def test_passes_all_four_promises_on_real_built_binary(self):
        with tempfile.TemporaryDirectory() as tmp:
            exe = Path(tmp) / "xyz-memory"
            sp.run(["go", "build", "-o", str(exe), "./cmd/xyz-memory"], cwd=REPO_ROOT, check=True)
            proc = sp.run([sys.executable, "-I", "-S", str(SCRIPT), str(exe)], capture_output=True, text=True)
            self.assertEqual(proc.returncode, 0, proc.stderr)
            rep = json.loads(proc.stdout)
            self.assertTrue(rep["all_passed"])
            self.assertTrue(rep["promise_1_open_and_key"])
            self.assertTrue(rep["promise_2_import_and_search"])
            self.assertTrue(rep["promise_3_wrong_key_rejected"])
            self.assertTrue(rep["promise_4_forget_clean"])


if __name__ == "__main__":
    unittest.main(verbosity=2)
