"""Tests for scripts/release_turtle_check.py (four-step check of a built xyz-memory binary)."""
from pathlib import Path
import contextlib
import importlib.util
import io
import json
import os
import stat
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


# A stand-in binary: runs the real xyz-memory, except that in one mode it breaks
# exactly one promise. Each break below must make the check report red, and each
# is aimed so that deleting the matching check in release_turtle_check.py turns
# its own break green-to-red (checked by hand for the keep-search and the
# count-after-forget checks, which earlier breaks did not isolate).
STUB = '''#!/usr/bin/env python3
import os, pathlib, sys
real, mode = os.environ["REAL_XYZ"], os.environ.get("STUB_BREAK", "")
a = sys.argv[1:]
cmd = a[0] if a else ""
def opt(n):
    return a[a.index(n) + 1] if n in a else ""
mark = pathlib.Path(__file__).with_name("forgot")
if cmd == "search":
    if mode == "search_leaks_without_terminal" and not os.isatty(1):
        print("TURTLE-KEEP-"); sys.exit(0)
    if mode == "search_finds_nothing" and os.isatty(1) and not mark.exists():
        sys.exit(0)
    if mode == "forgotten_still_found" and mark.exists() and "旧伤放下" in a:
        print("TURTLE-FORGET-"); sys.exit(0)
    if mode == "kept_lost_after_forget" and mark.exists() and "山谷晨光" in a:
        sys.exit(0)
elif cmd == "verify":
    if mode == "wrong_key_accepted" and "wrong.key" in opt("--key"):
        print("2"); sys.exit(0)
    if mode == "count_wrong_after_forget" and mark.exists() and "wrong.key" not in opt("--key"):
        print("2"); sys.exit(0)
    if mode == "verify_count_wrong" and not mark.exists() and "wrong.key" not in opt("--key"):
        print("3"); sys.exit(0)
elif cmd == "forget":
    if mode == "forget_does_nothing":
        sys.exit(0)
    mark.touch()
os.execv(real, [real] + a)
'''

BREAKS = (
    "search_leaks_without_terminal",  # non-terminal search must refuse
    "search_finds_nothing",           # search must find the kept text
    "wrong_key_accepted",             # wrong key must not open the volume
    "verify_count_wrong",             # right key must verify 2 records
    "count_wrong_after_forget",       # right key must verify 1 record after forget
    "forget_does_nothing",            # forget must leave 1 record
    "forgotten_still_found",          # forgotten text must not be found
    "kept_lost_after_forget",         # the other record must still be found
)


@unittest.skipIf(check.pty is None, "needs a pseudo-terminal (macOS/Linux)")
class EachPromiseCanTurnRedTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls._tmp = tempfile.TemporaryDirectory()
        cls.real = Path(cls._tmp.name) / "xyz-memory-real"
        sp.run(["go", "build", "-o", str(cls.real), "./cmd/xyz-memory"], cwd=REPO_ROOT, check=True, timeout=600)

    @classmethod
    def tearDownClass(cls):
        cls._tmp.cleanup()

    def run_with(self, mode):
        with tempfile.TemporaryDirectory() as d:
            stub = Path(d) / "xyz-memory"
            stub.write_text(STUB, encoding="utf-8")
            stub.chmod(stub.stat().st_mode | stat.S_IXUSR)
            env = {"REAL_XYZ": str(self.real), "STUB_BREAK": mode}
            with mock.patch.dict(os.environ, env):
                try:
                    return check.check_four_promises(stub)
                except RuntimeError as exc:
                    return {"all_passed": False, "error": str(exc)}

    def test_stub_with_no_break_passes(self):
        self.assertIs(self.run_with("")["all_passed"], True)

    def test_each_broken_promise_reports_red(self):
        for mode in BREAKS:
            with self.subTest(mode=mode):
                rep = self.run_with(mode)
                self.assertIs(rep["all_passed"], False, rep)


if __name__ == "__main__":
    unittest.main(verbosity=2)
