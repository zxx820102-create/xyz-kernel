"""Unit tests for scripts/vault_sweep.py (Trials #50 & #36)."""
from pathlib import Path
import json
import os
import subprocess as sp
import sys
import tempfile
import unittest

SCRIPT = Path(__file__).with_name("vault_sweep.py")
REPO_ROOT = SCRIPT.parent.parent


class VaultSweepTests(unittest.TestCase):
    def test_healthy_then_detects_key_perm_sync_conflicts_and_corrupt_volume(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            exe = root / "xyz-memory"
            sp.run(["go", "build", "-o", str(exe), "./cmd/xyz-memory"], cwd=REPO_ROOT, check=True)
            key = root / "owner.key"
            vault = root / "vault"
            vault.mkdir()
            sp.run([str(exe), "init-key", "--key", str(key)], check=True)
            seed = json.dumps({
                "schema": "xyz.memory.v1",
                "records": [{
                    "id": "a" * 64,
                    "source": "text",
                    "source_sha256": "b" * 64,
                    "role": "note",
                    "text": "SYNTHETIC-SWEEP-OK",
                    "visibility": "private",
                }],
            }).encode("utf-8")
            sp.run(
                [str(exe), "import", "--key", str(key), "--out", str(vault / "vol-0001.xyze")],
                input=seed,
                check=True,
                capture_output=True,
            )

            # 1. Clean vault passes.
            ok_proc = sp.run(
                [sys.executable, "-I", "-S", str(SCRIPT), "--bin", str(exe), "--key", str(key), "--dir", str(vault), "--json"],
                capture_output=True,
                text=True,
            )
            self.assertEqual(ok_proc.returncode, 0, ok_proc.stderr)
            rep = json.loads(ok_proc.stdout)
            self.assertTrue(rep["ok"])
            self.assertEqual(rep["healthy_volumes"], 1)
            self.assertEqual(rep["total_records"], 1)
            self.assertEqual(rep["sync_hazards"], [])

            # 2. Inject cloud-sync hazards and a corrupt sibling volume (key still 0600).
            (vault / ".vol-0002.xyze.icloud").write_bytes(b"stub")
            (vault / "vol-0001.sync-conflict-20261221.xyze").write_bytes(b"dup")
            (vault / "vol-0001 2.xyze").write_bytes(b"dup2")
            (vault / "vol-0003.xyze").write_bytes(b"")
            (vault / "vol-0004.xyze").write_bytes(b"not-a-valid-xyze-capsule")

            bad_proc = sp.run(
                [sys.executable, "-I", "-S", str(SCRIPT), "--bin", str(exe), "--key", str(key), "--dir", str(vault), "--json"],
                capture_output=True,
                text=True,
            )
            self.assertEqual(bad_proc.returncode, 1)
            bad = json.loads(bad_proc.stdout)
            self.assertFalse(bad["ok"])
            self.assertEqual(bad["healthy_volumes"], 1)
            self.assertEqual(len(bad["damaged_volumes"]), 1)
            self.assertEqual(bad["damaged_volumes"][0]["file"], "vol-0004.xyze")
            kinds = {h["kind"] for h in bad["sync_hazards"]}
            self.assertEqual(
                kinds,
                {"icloud_evicted_placeholder", "sync_conflict_copy", "non_canonical_or_duplicate_volume", "zero_byte_volume"},
            )

            # 3. Loose key permissions (0644 on Unix) are also flagged.
            if os.name != "nt":
                os.chmod(key, 0o644)
                perm_proc = sp.run(
                    [sys.executable, "-I", "-S", str(SCRIPT), "--bin", str(exe), "--key", str(key), "--dir", str(vault), "--json"],
                    capture_output=True,
                    text=True,
                )
                self.assertEqual(perm_proc.returncode, 1)
                perm_rep = json.loads(perm_proc.stdout)
                self.assertTrue(any(i.startswith("key_perm_too_open:") for i in perm_rep["key_issues"]))


if __name__ == "__main__":
    unittest.main(verbosity=2)
