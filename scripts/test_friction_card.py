"""Unit tests for scripts/friction_card.py (zero-leak user friction circuit)."""
from pathlib import Path
import subprocess as sp
import sys
import unittest

SCRIPT = Path(__file__).with_name("friction_card.py")


class FrictionCardTests(unittest.TestCase):
    def test_redacts_paths_emails_tokens_and_recovery_shares(self):
        fake_unix = "/" + "Users" + "/alice/private/vault"
        fake_win = "C:\\" + "Users" + "\\bob\\vault"
        actual = (
            f"Opened http://127.0.0.1:8798/?token=0123456789abcdef0123 at {fake_unix} "
            f"and {fake_win} for alice@example.com with share 1-abcdef0123456789abcdef"
        )
        proc = sp.run(
            [
                sys.executable, "-I", "-S", str(SCRIPT),
                "--moment", "open",
                "--expected", "Double-click opens Studio in 3 seconds",
                "--actual", actual,
                "--version", "v1.0.0-alpha.6",
            ],
            capture_output=True,
            text=True,
            check=True,
        )
        out = proc.stdout
        self.assertIn("### Friction Card (`open`)", out)
        self.assertIn("<HOME>", out)
        self.assertIn("<EMAIL>", out)
        self.assertIn("token=<REDACTED>", out)
        self.assertIn("<RECOVERY-SHARE-REDACTED>", out)
        for leaked in ("alice", "bob", "example.com", "0123456789abcdef0123", "1-abcdef0123456789abcdef"):
            self.assertNotIn(leaked, out)

    def test_refuses_blank_input(self):
        proc = sp.run(
            [sys.executable, "-I", "-S", str(SCRIPT), "--moment", "search", "--expected", "  ", "--actual", "x"],
            capture_output=True,
            text=True,
        )
        self.assertNotEqual(proc.returncode, 0)


if __name__ == "__main__":
    unittest.main(verbosity=2)
