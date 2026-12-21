"""Unit tests for scripts/vault_compact.py (safe verify-gated compaction)."""
from pathlib import Path
import json
import subprocess as sp
import sys
import tempfile
import unittest

SCRIPT = Path(__file__).with_name("vault_compact.py")
REPO_ROOT = SCRIPT.parent.parent


def make_seed(rec_id: str, text: str) -> bytes:
    return json.dumps({
        "schema": "xyz.memory.v1",
        "records": [{
            "id": rec_id,
            "source": "text",
            "source_sha256": "f" * 64,
            "role": "note",
            "text": text,
            "visibility": "private",
        }],
    }).encode("utf-8")


class VaultCompactTests(unittest.TestCase):
    def test_dry_run_then_apply_compacts_five_volumes_and_archives_originals(self):
        with tempfile.TemporaryDirectory(prefix="xyz-compact-test-") as tmp:
            root = Path(tmp)
            exe = root / "xyz-memory"
            sp.run(["go", "build", "-o", str(exe), "./cmd/xyz-memory"], cwd=REPO_ROOT, check=True)
            key = root / "owner.key"
            vault = root / "vault"
            archive = root / "archive"
            vault.mkdir()
            sp.run([str(exe), "init-key", "--key", str(key)], check=True)

            # Create 4 unique volumes + 1 duplicate volume (5 total).
            samples = [
                ("0" * 63 + "1", "SYNTHETIC-NOTE-1"),
                ("0" * 63 + "2", "SYNTHETIC-NOTE-2"),
                ("0" * 63 + "3", "SYNTHETIC-NOTE-3"),
                ("0" * 63 + "4", "SYNTHETIC-NOTE-4"),
                ("0" * 63 + "1", "SYNTHETIC-NOTE-1"),  # exact duplicate
            ]
            for idx, (rid, txt) in enumerate(samples, start=1):
                sp.run(
                    [str(exe), "import", "--key", str(key), "--out", str(vault / f"vol-{idx:04d}.xyze")],
                    input=make_seed(rid, txt),
                    check=True,
                    capture_output=True,
                )

            # 1. Dry-run computes deduplicated result without modifying vault.
            dry = sp.run(
                [sys.executable, "-I", "-S", str(SCRIPT), "--bin", str(exe), "--key", str(key), "--dir", str(vault)],
                capture_output=True,
                text=True,
                check=True,
            )
            drep = json.loads(dry.stdout)
            self.assertFalse(drep["applied"])
            self.assertEqual(drep["volumes_before"], 5)
            self.assertEqual(drep["records_before"], 5)
            self.assertEqual(drep["records_after"], 4)
            self.assertEqual(drep["deduped"], 1)
            self.assertEqual(len(list(vault.glob("vol-*.xyze"))), 5)

            # 2. Apply compacts 5 -> 1 and moves all 5 originals safely into archive/.
            app = sp.run(
                [
                    sys.executable, "-I", "-S", str(SCRIPT),
                    "--bin", str(exe), "--key", str(key), "--dir", str(vault),
                    "--archive-dir", str(archive), "--apply",
                ],
                capture_output=True,
                text=True,
                check=True,
            )
            arep = json.loads(app.stdout)
            self.assertTrue(arep["applied"])
            self.assertEqual(arep["volumes_after"], 1)
            self.assertEqual(arep["records_after"], 4)
            self.assertEqual([p.name for p in vault.glob("vol-*.xyze")], ["vol-0001.xyze"])
            self.assertEqual(len(list(archive.glob("vol-*.xyze"))), 5)


if __name__ == "__main__":
    unittest.main(verbosity=2)
