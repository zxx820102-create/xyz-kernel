#!/usr/bin/env python3
"""End-to-end tests for scripts/vault_sync_folder.py using a real xyz-memory binary."""

import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
from vault_sync_folder import is_valid_volume_name, main as sync_main, sha256_file, sync_vault_folders

REPO_ROOT = Path(__file__).resolve().parent.parent


def run_xyz(bin_path: Path, args: list[str]) -> subprocess.CompletedProcess:
    return subprocess.run(
        [str(bin_path), *args],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        timeout=30,
    )


class TestVaultSyncFolder(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        env_bin = os.environ.get("XYZ_MEMORY_BIN", "").strip()
        if env_bin and Path(env_bin).is_file():
            cls._tmp = None
            cls.bin_path = Path(env_bin)
            return
        cls._tmp = tempfile.TemporaryDirectory(prefix="xyz-sync-bin-")
        exe = "xyz-memory.exe" if os.name == "nt" else "xyz-memory"
        cls.bin_path = Path(cls._tmp.name) / exe
        res = subprocess.run(
            ["go", "build", "-o", str(cls.bin_path), "./cmd/xyz-memory"],
            cwd=str(REPO_ROOT),
            capture_output=True,
            text=True,
            encoding="utf-8",
            errors="replace",
            timeout=120,
        )
        if res.returncode != 0:
            raise RuntimeError(f"go build failed: {res.stderr}")

    @classmethod
    def tearDownClass(cls) -> None:
        if cls._tmp is not None:
            cls._tmp.cleanup()

    def _init_key(self, key_path: Path) -> None:
        res = run_xyz(self.bin_path, ["init-key", "--key", str(key_path)])
        self.assertEqual(res.returncode, 0, res.stderr)

    def _remember(self, key_path: Path, vault_dir: Path, text: str) -> str:
        res = run_xyz(self.bin_path, ["remember", "--key", str(key_path), "--dir", str(vault_dir), text])
        self.assertEqual(res.returncode, 0, res.stderr)
        m = re.search(r"id=([0-9a-f]{64})", res.stdout)
        self.assertIsNotNone(m, f"missing id in remember output: {res.stdout}")
        return m.group(1)

    def test_volume_name_filter_skips_cloud_conflicts(self) -> None:
        self.assertTrue(is_valid_volume_name("vol-20261221T140000Z-a1b2c3d4.xyze"))
        self.assertFalse(is_valid_volume_name("forget-receipts.xyze"))
        self.assertFalse(is_valid_volume_name("random.xyze"))
        self.assertFalse(is_valid_volume_name("owner.key"))
        self.assertFalse(is_valid_volume_name("vol-1 (1).xyze"))
        self.assertFalse(is_valid_volume_name("vol-1 conflicted copy.xyze"))

    def test_two_device_sync_verifies_permissions_and_blocks_tamper_and_keys(self) -> None:
        with tempfile.TemporaryDirectory(prefix="xyz-sync-e2e-") as td:
            root = Path(td)
            key_path = root / "owner.key"
            dev_a = root / "device-a-vault"
            dev_b = root / "device-b-vault"
            cloud = root / "shared-cloud-folder"
            dev_a.mkdir()
            dev_b.mkdir()
            cloud.mkdir()
            self._init_key(key_path)

            self._remember(key_path, dev_a, "设备A记下的珍贵记忆")

            # Dry-run plans 1 push without copying.
            dry = sync_vault_folders(self.bin_path, key_path, dev_a, cloud, apply=False)
            self.assertEqual(len(dry["pushed"]), 1)
            self.assertEqual(list(cloud.glob("*.xyze")), [])

            # Apply push A -> cloud; owner.key MUST NOT appear in cloud.
            pushed = sync_vault_folders(self.bin_path, key_path, dev_a, cloud, apply=True)
            self.assertEqual(len(pushed["pushed"]), 1)
            self.assertFalse((cloud / "owner.key").exists())

            # R46: simulate cloud/USB 0644 permissions on remote volume; Device B MUST still verify & pull!
            cloud_vol = next(cloud.glob("vol-*.xyze"))
            if os.name != "nt":
                os.chmod(cloud_vol, 0o644)
            pulled = sync_vault_folders(self.bin_path, key_path, dev_b, cloud, apply=True)
            self.assertEqual(pulled["pulled"], [cloud_vol.name])
            self.assertEqual(pulled["rejected"], [])

            # M3: corrupt local volume MUST be rejected and NOT pushed.
            corrupt_local = dev_a / "vol-corrupt-local.xyze"
            corrupt_local.write_bytes(b"corrupt-local-bytes")
            res_m3 = sync_vault_folders(self.bin_path, key_path, dev_a, cloud, apply=True)
            self.assertTrue(any("local-verify-failed" in x for x in res_m3["rejected"]))
            self.assertFalse((cloud / corrupt_local.name).exists())
            # M9: main() MUST return non-zero (1) when rejected!
            rc_m9 = sync_main(["--binary", str(self.bin_path), "--key", str(key_path), "--local-dir", str(dev_a), "--sync-dir", str(cloud)])
            self.assertEqual(rc_m9, 1)
            corrupt_local.unlink()

            # R22: corrupt remote volume aborts ALL writes (even clean local note is not pushed).
            self._remember(key_path, dev_a, "第二条新记忆不应在坏卷报错时写出")
            bad_remote = cloud / "vol-corrupt-remote.xyze"
            bad_remote.write_bytes(b"corrupted-not-a-valid-encrypted-volume")
            res_bad = sync_vault_folders(self.bin_path, key_path, dev_a, cloud, apply=True)
            self.assertTrue(any("remote-verify-failed" in x for x in res_bad["rejected"]))
            self.assertEqual(res_bad["pushed"], [])
            self.assertFalse((dev_a / bad_remote.name).exists())
            bad_remote.unlink()

            # M7 (recursive): any *.key (e.g. backup.key in a subdirectory) MUST refuse to run!
            sub = cloud / "nested"
            sub.mkdir()
            (sub / "backup.key").write_bytes(b"fake-backup-key")
            with self.assertRaises(RuntimeError):
                sync_vault_folders(self.bin_path, key_path, dev_a, cloud, apply=True)

    def test_forget_not_repulled_and_conflict_does_not_stall_clean_volumes(self) -> None:
        with tempfile.TemporaryDirectory(prefix="xyz-sync-forget-") as td:
            root = Path(td)
            key_path = root / "owner.key"
            dev_a = root / "dev-a"
            dev_b = root / "dev-b"
            cloud = root / "cloud"
            src_docs = root / "docs"
            for d in (dev_a, dev_b, cloud, src_docs):
                d.mkdir()
            self._init_key(key_path)

            # 1) Single-record volume forgotten on A must NOT be re-pulled from cloud (R45).
            id_single = self._remember(key_path, dev_a, "单条卷忘掉后不许被同步拉回")
            sync_vault_folders(self.bin_path, key_path, dev_a, cloud, apply=True)
            sync_vault_folders(self.bin_path, key_path, dev_b, cloud, apply=True)
            f1 = run_xyz(self.bin_path, ["forget", id_single, "--yes", "--key", str(key_path), "--dir", str(dev_a)])
            self.assertEqual(f1.returncode, 0, f1.stderr)
            # M10: also test sync_dir having forget-receipts.xyze skipped cleanly!
            (cloud / "forget-receipts.xyze").write_bytes((dev_a / "forget-receipts.xyze").read_bytes())

            res_after_f1 = sync_vault_folders(self.bin_path, key_path, dev_a, cloud, apply=True)
            self.assertEqual(res_after_f1["pulled"], [])
            self.assertEqual(len(res_after_f1["local_deleted_remote_kept"]), 1)
            self.assertIn("sync:forget-receipts.xyze", res_after_f1["skipped_receipts"])
            self.assertIn("local:forget-receipts.xyze", res_after_f1["skipped_receipts"])

            # 2) Multi-record volume rewritten by forget creates hash-mismatch conflict:
            # BOTH sides of the conflicting volume stay untouched (M2), AND new clean volume from B still arrives on A!
            (src_docs / "a.txt").write_text("多条卷第一条留着", encoding="utf-8")
            (src_docs / "b.txt").write_text("多条卷第二条要忘掉", encoding="utf-8")
            imp = run_xyz(self.bin_path, ["import-folder", "--key", str(key_path), "--dir", str(dev_a), "--from", str(src_docs)])
            self.assertEqual(imp.returncode, 0, imp.stderr)
            multi_vol = next(dev_a.glob("vol-*.xyze"))
            sync_vault_folders(self.bin_path, key_path, dev_a, cloud, apply=True)
            sync_vault_folders(self.bin_path, key_path, dev_b, cloud, apply=True)

            # Find record ID for "多条卷第二条要忘掉" via non-TTY MCP search on dev_a and forget it.
            mcp_in = (
                json.dumps({"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {}}) + "\n"
                + json.dumps({"jsonrpc": "2.0", "id": 2, "method": "tools/call", "params": {"name": "xyz_memory_search", "arguments": {"query": "多条卷第二条要忘掉"}}}) + "\n"
            )
            sr = subprocess.run(
                [str(self.bin_path), "mcp", "--key", str(key_path), "--dir", str(dev_a)],
                input=mcp_in,
                capture_output=True,
                text=True,
                encoding="utf-8",
                errors="replace",
                timeout=30,
            )
            m = re.search(r"- \[[^\]]*\b([0-9a-f]{12})\b[^\]]*\] 多条卷第二条要忘掉", sr.stdout)
            self.assertIsNotNone(m, f"expected 12-hex id in mcp search output: {sr.stdout}")
            f2 = run_xyz(self.bin_path, ["forget", m.group(1), "--yes", "--key", str(key_path), "--dir", str(dev_a)])
            self.assertEqual(f2.returncode, 0, f2.stderr)

            local_sha_before = sha256_file(dev_a / multi_vol.name)
            cloud_sha_before = sha256_file(cloud / multi_vol.name)

            # Device B adds a brand-new note and pushes to cloud.
            self._remember(key_path, dev_b, "设备B新写的一条记忆不应被冲突卷卡死")
            sync_vault_folders(self.bin_path, key_path, dev_b, cloud, apply=True)

            # Device A syncs: conflict volume untouched on both sides (M2), AND B's new volume pulled cleanly!
            res_conf = sync_vault_folders(self.bin_path, key_path, dev_a, cloud, apply=True)
            self.assertTrue(any(multi_vol.name in c for c in res_conf["conflicts"]))
            # N10: the conflict line still carries the local-forget hint for the user.
            self.assertTrue(any("likely rewritten by local forget" in c for c in res_conf["conflicts"]))
            self.assertEqual(len(res_conf["pulled"]), 1)
            self.assertEqual(sha256_file(dev_a / multi_vol.name), local_sha_before)
            self.assertEqual(sha256_file(cloud / multi_vol.name), cloud_sha_before)

            # 3) Copy-phase failure (directory colliding with target name in cloud) cleans up .sync.tmp & reports copy_errors without traceback!
            self._remember(key_path, dev_a, "测试拷贝阶段目标撞目录不留tmp")
            new_local = max(dev_a.glob("vol-*.xyze"), key=lambda p: p.stat().st_mtime_ns)
            (cloud / new_local.name).mkdir()
            res_ce = sync_vault_folders(self.bin_path, key_path, dev_a, cloud, apply=True)
            self.assertTrue(any(new_local.name in e for e in res_ce["copy_errors"]))
            self.assertEqual(list(cloud.glob("*.sync.tmp")), [])

    def test_push_mid_write_failure_leaves_no_partial_volume(self) -> None:
        # M6 guard: pushes MUST write to a ".{name}.sync.tmp" sibling and then os.replace()
        # it into place (atomic_copy_volume). If a push instead wrote directly to the final
        # cloud name and died halfway, the cloud would keep a truncated vol-*.xyze:
        # other devices would fail all-or-nothing remote verify (no volume pulls at all),
        # and the pushing device would report a permanent hash-mismatch conflict.
        # Simulate a mid-copy OSError by swapping shutil.copyfile for "write half, raise".
        with tempfile.TemporaryDirectory(prefix="xyz-sync-atomic-") as td:
            root = Path(td)
            key_path = root / "owner.key"
            dev_a = root / "dev-a"
            dev_b = root / "dev-b"
            cloud = root / "cloud"
            for d in (dev_a, dev_b, cloud):
                d.mkdir()
            self._init_key(key_path)

            # Real product volumes (real vol-*.xyze names/shapes), two of them.
            self._remember(key_path, dev_a, "原子写失败时这一卷照常推上去")
            self._remember(key_path, dev_a, "写到一半失败的第二卷不许在云端留下半截")
            vols = sorted(dev_a.glob("vol-*.xyze"))
            self.assertEqual(len(vols), 2)
            good, victim = vols

            real_copyfile = shutil.copyfile

            def half_write_then_fail(src, dst, *args, **kwargs):
                # Match whether the product points copyfile at its tmp sibling
                # (correct code: cloud/.{victim.name}.sync.tmp) or straight at the
                # final cloud name (regression / mutation: cloud/{victim.name}).
                if Path(dst).parent == cloud and victim.name in Path(dst).name:
                    data = Path(src).read_bytes()
                    Path(dst).write_bytes(data[: max(1, len(data) // 2)])
                    raise OSError(28, "No space left on device (simulated mid-write failure)")
                return real_copyfile(src, dst, *args, **kwargs)

            with mock.patch.object(shutil, "copyfile", side_effect=half_write_then_fail):
                rep = sync_vault_folders(self.bin_path, key_path, dev_a, cloud, apply=True)

            # The failed push MUST NOT leave the final cloud name nor any .sync.tmp debris.
            self.assertFalse((cloud / victim.name).exists(), "half-written volume leaked into cloud")
            self.assertEqual(sorted(cloud.glob("*.sync.tmp")), [])
            self.assertEqual(sorted(p.name for p in cloud.iterdir()), [good.name])

            # Failure is reported as a push copy error (no traceback), and the other
            # volume is still pushed intact.
            self.assertTrue(
                any(e.startswith("push-failed:") and victim.name in e for e in rep["copy_errors"]),
                f"expected push-failed copy_errors for {victim.name}, got: {rep['copy_errors']}",
            )
            self.assertEqual(rep["pushed"], [good.name])
            self.assertEqual(sha256_file(cloud / good.name), sha256_file(good))
            self.assertEqual(rep["rejected"], [])
            self.assertEqual(rep["conflicts"], [])

            # Consequences guarded: device B can still pull the healthy volume (a partial
            # cloud volume would trip all-or-nothing remote verify and block everything).
            res_b = sync_vault_folders(self.bin_path, key_path, dev_b, cloud, apply=True)
            self.assertEqual(res_b["pulled"], [good.name])
            self.assertEqual(res_b["rejected"], [])

            # And device A's next sync retries cleanly (no phantom hash-mismatch conflict,
            # which is what a leftover partial cloud volume would cause forever).
            res_retry = sync_vault_folders(self.bin_path, key_path, dev_a, cloud, apply=True)
            self.assertEqual(res_retry["conflicts"], [])
            self.assertEqual(res_retry["pushed"], [victim.name])
            self.assertTrue((cloud / victim.name).is_file())
            self.assertEqual(sha256_file(cloud / victim.name), sha256_file(victim))


if __name__ == "__main__":
    unittest.main()
