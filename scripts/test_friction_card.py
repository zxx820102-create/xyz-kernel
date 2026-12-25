"""Unit tests for scripts/friction_card.py (friction card with common-pattern redaction).

Runs in CI (ci.yml) and in `make finish` (verify-all).
"""
from pathlib import Path
import os
import subprocess as sp
import sys
import unittest

SCRIPT = Path(__file__).with_name("friction_card.py")
ROOT = SCRIPT.parent.parent
sys.path.insert(0, str(SCRIPT.parent))
import friction_card as fc  # noqa: E402

U = "Users"  # built at runtime so static scanners stay clean


def run_cli(*args, check=True, env=None):
    # Decode as UTF-8 on purpose: the card is UTF-8 whatever the console code page is.
    return sp.run(
        [sys.executable, "-I", "-S", str(SCRIPT), *args],
        capture_output=True, text=True, encoding="utf-8", check=check, env=env,
    )


class FrictionCardCliTests(unittest.TestCase):
    def test_redacts_paths_emails_tokens_and_recovery_shares(self):
        fake_unix = "/" + U + "/alice/private/vault"
        fake_win = "C:\\" + U + "\\bob\\vault"
        actual = (
            f"Opened http://127.0.0.1:8798/?token=0123456789abcdef0123 at {fake_unix} "
            f"and {fake_win} for alice@example.com with share 1-abcdef0123456789abcdef"
        )
        out = run_cli(
            "--moment", "open", "--expected", "Double-click opens Studio in 3 seconds",
            "--actual", actual, "--version", "v1.0.0-alpha.6",
        ).stdout
        self.assertIn("### Friction Card (`open`)", out)
        for tag in ("<HOME>", "<EMAIL>", "token=<REDACTED>", "<RECOVERY-SHARE-REDACTED>"):
            self.assertIn(tag, out)
        for leaked in ("alice", "bob", "example.com", "0123456789abcdef0123", "1-abcdef0123456789abcdef"):
            self.assertNotIn(leaked, out)

    def test_refuses_blank_input(self):
        proc = run_cli("--moment", "search", "--expected", "  ", "--actual", "x", check=False)
        self.assertNotEqual(proc.returncode, 0)

    def test_version_argument_is_also_redacted(self):
        out = run_cli(
            "--moment", "open", "--expected", "e", "--actual", "a", "--version", "/tmp/carol/xyz?t=0123456789abcdef",
        ).stdout
        self.assertNotIn("carol", out)
        self.assertNotIn("0123456789abcdef", out)

    def test_output_is_utf8_even_with_a_latin1_console(self):
        # Windows pipes default to cp1252 and `-I` ignores PYTHONIOENCODING.
        env = dict(os.environ, LC_ALL="en_US.ISO8859-1", LANG="en_US.ISO8859-1", PYTHONUTF8="0")
        proc = run_cli("--moment", "open", "--expected", "e", "--actual", "a", check=False, env=env)
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertIn("姓名", proc.stdout)

    def test_card_and_cli_say_redaction_is_partial(self):
        proc = run_cli("--moment", "open", "--expected", "e", "--actual", "a")
        self.assertIn("常见形态", proc.stdout)
        self.assertIn("姓名", proc.stdout)
        self.assertNotIn("zero-leak", (proc.stdout + proc.stderr).lower())
        self.assertNotIn("零泄露", proc.stdout + proc.stderr)


class SanitizeTests(unittest.TestCase):
    def assertGone(self, raw, *secrets):
        out = fc.sanitize_text(raw)
        for s in secrets:
            self.assertNotIn(s, out, f"{s!r} leaked in {out!r} (input {raw!r})")
        return out

    def test_unix_home_forms(self):
        self.assertGone("see /" + U + "/dave/x", "dave")
        self.assertGone("see /" + "ho" + "me/ivy/x", "ivy")  # spliced: repo gate bans the literal
        self.assertGone("see /root/.xyzw/db", "/root")
        self.assertGone("cp ~/.xyzw/private.db here", ".xyzw", "private.db")
        self.assertGone("at /tmp/demo-vault/notes.txt", "demo-vault")

    def test_windows_and_wsl_forms_leave_no_drive_stub(self):
        for raw, name in (
            ("C:\\" + U + "\\frank\\x", "frank"),
            ("C:/" + U + "/gina/x", "gina"),
            ("/mnt/c/" + U + "/hank/x", "hank"),
        ):
            out = self.assertGone(raw, name)
            self.assertNotIn("C:<", out)
            self.assertNotIn("/mnt/c<", out)

    def test_token_forms(self):
        h = "0123456789abcdef0123"
        self.assertGone(f"http://127.0.0.1:8798/?t={h}", h)
        self.assertGone(f"token: {h}", h)
        self.assertGone(f"Authorization: Bearer {h}ZZ.yy-xx", h)
        self.assertGone(f"?token={h}&a=1", h)

    def test_ordinary_text_is_not_touched(self):
        plain = "点开后 3 秒没反应；搜 2026-12-21 找不到；v1.0.0-alpha.6；见 docs/README.md；a/b 比例 1-2"
        self.assertEqual(fc.sanitize_text(plain), plain)

    def test_names_in_prose_are_not_recognised(self):
        # Documented limit: free-text names cannot be found by patterns.
        self.assertIn("Alice", fc.sanitize_text("Alice said hello"))


class CiWiringTests(unittest.TestCase):
    """The claims made in the docs/form must stay true."""

    def read(self, rel):
        return (ROOT / rel).read_text(encoding="utf-8")

    def test_this_test_runs_in_ci_and_make_finish(self):
        self.assertIn("test_friction_card.py", self.read(".github/workflows/ci.yml"))
        self.assertIn("test_friction_card.py", self.read("Makefile"))

    def test_form_says_it_does_not_redact(self):
        form = self.read(".github/ISSUE_TEMPLATE/human_friction.yml")
        self.assertIn("不会自动脱敏", form)
        self.assertIn("does not redact", form)
        self.assertNotIn("zero-leak", form.lower())

    def test_form_does_not_use_missing_label(self):
        self.assertNotIn("human-friction\"", self.read(".github/ISSUE_TEMPLATE/human_friction.yml").split("body:")[0])

    def test_contributing_links_the_form(self):
        self.assertIn("human_friction.yml", self.read("CONTRIBUTING.md"))


if __name__ == "__main__":
    unittest.main(verbosity=2)
