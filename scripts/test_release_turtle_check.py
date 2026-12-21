"""Tests for scripts/release_turtle_check.py (four-step check of a built xyz-memory binary)."""
from pathlib import Path
import contextlib
import importlib.util
import io
import json
import subprocess as sp
import sys
import tempfile
import unittest
from unittest import mock

SCRIPT = Path(__file__).with_name("release_turtle_check.py")
REPO_ROOT = SCRIPT.parent.parent

_spec = importlib.util.spec_from_file_location("release_turtle_check", SCRIPT)
check = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(check)


class ReleaseTurtleCheckTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls._tmp = tempfile.TemporaryDirectory()
        cls.exe = Path(cls._tmp.name) / "xyz-memory"
        sp.run(["go", "build", "-o", str(cls.exe), "./cmd/xyz-memory"], cwd=REPO_ROOT, check=True, timeout=600)

    @classmethod
    def tearDownClass(cls):
        cls._tmp.cleanup()

    def test_refuses_missing_binary(self):
        proc = sp.run([sys.executable, "-I", "-S", str(SCRIPT), "/nonexistent/xyz-memory"], capture_output=True, text=True)
        self.assertNotEqual(proc.returncode, 0)
        self.assertIn("all_passed", proc.stderr)

    @unittest.skipIf(check.pty is None, "needs a pseudo-terminal (macOS/Linux)")
    def test_passes_all_four_steps_on_real_built_binary(self):
        proc = sp.run([sys.executable, "-I", "-S", str(SCRIPT), str(self.exe)], capture_output=True, text=True)
        self.assertEqual(proc.returncode, 0, proc.stderr)
        rep = json.loads(proc.stdout)
        self.assertIs(rep["all_passed"], True)
        for k in ("promise_1_open_and_key", "promise_2_import_and_search",
                  "promise_3_wrong_key_rejected", "promise_4_forget_clean"):
            self.assertIs(rep[k], True, k)

    def test_without_pty_search_steps_are_skipped_and_not_passed(self):
        # Simulates Windows: no pty module, so search can never be checked.
        with mock.patch.object(check, "pty", None):
            rep = check.check_four_promises(self.exe)
            self.assertIs(rep["all_passed"], False)
            self.assertEqual(rep["promise_2_import_and_search"], "skipped")
            self.assertEqual(rep["promise_4_forget_clean"], "skipped")
            self.assertTrue(rep["skipped_reason"])
            out, err = io.StringIO(), io.StringIO()
            with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
                rc = check.main(["x", str(self.exe)])
            self.assertNotEqual(rc, 0)
            self.assertNotIn('"all_passed": true', out.getvalue())

    def test_no_internal_codenames_or_unbuilt_claims(self):
        for p in (SCRIPT, Path(__file__)):
            text = p.read_text(encoding="utf-8")
            for bad in ("Trial " + "#81", "Old " + "Turtle", "Chat" + "GPT", "multi-" + "platform"):
                self.assertNotIn(bad, text, f"{p.name} mentions {bad!r}")


if __name__ == "__main__":
    unittest.main(verbosity=2)
