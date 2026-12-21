#!/usr/bin/env python3
"""End-to-end tests for scripts/vault_sync_folder.py using a real xyz-memory binary."""

import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from vault_sync_folder import is_valid_volume_name, sync_vault_folders

REPO_ROOT = Path(__file__).resolve().parent.parent


class TestVaultSyncFolder(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        cls._tmp = tempfile.TemporaryDirectory(prefix="xyz-sync-bin-")
        exe = "xyz-memory.exe" if os.name == "nt" else "xyz-memory"
        cls.bin_path = Path(cls._tmp.name) / exe
        res = subprocess.run(
            ["go", "build", "-o", str(cls.bin_path), "./cmd/xyz-memory"],
            cwd=str(REPO_ROOT),
            capture_output=True,
            text=True,
            timeout=120,
        )
        if res.returncode != 0:
            raise RuntimeError(f"go build failed: {res.stderr}")

    @classmethod
    def tearDownClass(cls) -> None:
        cls._tmp.cleanup()

    def test_volume_name_filter_skips_cloud_conflicts(self) -> None:
        self.assertTrue(is_valid_volume_name("vol-20261221T140000Z-a1b2c3d4.xyze"))
        self.assertFalse(is_valid_volume_name("forget-receipts.xyze"))
        self.assertFalse(is_valid_volume_name("random.xyze"))
        self.assertFalse(is_valid_volume_name("owner.key"))
        self.assertFalse(is_valid_volume_name("vol-1 (1).xyze"))
        self.assertFalse(is_valid_volume_name("vol-1 conflicted copy.xyze"))

    def test_two_device_sync_verifies_and_blocks_tamper_and_key_leak(self) -> None:
        with tempfile.TemporaryDirectory(prefix="xyz-sync-e2e-") as td:
            root = Path(td)
            key_path = root / "owner.key"
            dev_a = root / "device-a-vault"
            dev_b = root / "device-b-vault"
            cloud = root / "shared-cloud-folder"
            dev_a.mkdir()
            dev_b.mkdir()
            cloud.mkdir()

            # Initialize key and write one encrypted note on Device A.
            init = subprocess.run(
                [str(self.bin_path), "init-key", "--key", str(key_path)],
                capture_output=True, text=True, timeout=15,
            )
            self.assertEqual(init.returncode, 0, init.stderr)

            rem = subprocess.run(
                [str(self.bin_path), "remember", "--key", str(key_path), "--dir", str(dev_a), "设备A记下的珍贵记忆"],
                capture_output=True, text=True, timeout=15,
            )
            self.assertEqual(rem.returncode, 0, rem.stderr)

            # Dry-run from Device A plans 1 push without copying.
            dry = sync_vault_folders(self.bin_path, key_path, dev_a, cloud, apply=False)
            self.assertEqual(len(dry["pushed"]), 1)
            self.assertEqual(list(cloud.glob("*.xyze")), [])

            # Apply push from Device A -> cloud; owner.key MUST NOT appear in cloud.
            pushed = sync_vault_folders(self.bin_path, key_path, dev_a, cloud, apply=True)
            self.assertEqual(len(pushed["pushed"]), 1)
            self.assertFalse((cloud / "owner.key").exists())

            # Device B pulls verified volume from cloud.
            pulled = sync_vault_folders(self.bin_path, key_path, dev_b, cloud, apply=True)
            self.assertEqual(len(pulled["pulled"]), 1)
            self.assertEqual(len(list(dev_b.glob("*.xyze"))), 1)

            # Inject a tampered volume into cloud alongside a new local note on Device A.
            # R22: when ANY volume is rejected, NEITHER side may be mutated.
            rem2 = subprocess.run(
                [str(self.bin_path), "remember", "--key", str(key_path), "--dir", str(dev_a), "第二条新记忆不应在报错时半路写出"],
                capture_output=True, text=True, timeout=15,
            )
            self.assertEqual(rem2.returncode, 0, rem2.stderr)
            (dev_a / "forget-receipts.xyze").write_bytes(b"receipt-placeholder")
            cloud_before = sorted(p.name for p in cloud.iterdir())

            bad_vol = cloud / "vol-20261221T150000Z-deadbeef.xyze"
            bad_vol.write_bytes(b"corrupted-not-a-valid-encrypted-volume")
            res_bad = sync_vault_folders(self.bin_path, key_path, dev_a, cloud, apply=True)
            self.assertTrue(any("remote-verify-failed" in x for x in res_bad["rejected"]))
            self.assertEqual(res_bad["pushed"], [])
            self.assertEqual(res_bad["skipped_receipts"], ["local:forget-receipts.xyze"])
            self.assertFalse((dev_a / bad_vol.name).exists())
            self.assertEqual(sorted(p.name for p in cloud.iterdir()), sorted(cloud_before + [bad_vol.name]))

            # If a key accidentally lands in cloud folder, sync MUST refuse immediately.
            (cloud / "owner.key").write_bytes(b"fake-key")
            with self.assertRaises(RuntimeError):
                sync_vault_folders(self.bin_path, key_path, dev_a, cloud, apply=True)


if __name__ == "__main__":
    unittest.main()
