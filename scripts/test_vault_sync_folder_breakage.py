#!/usr/bin/env python3
"""Ways a reviewer broke scripts/vault_sync_folder.py, each kept as a test on a real xyz-memory binary."""

import contextlib
import io
import json
import os
import shutil
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
import test_vault_sync_folder as base
import vault_sync_folder as vsf


class TestVaultSyncBreakage(unittest.TestCase):
    setUpClass = classmethod(base.TestVaultSyncFolder.setUpClass.__func__)
    tearDownClass = classmethod(base.TestVaultSyncFolder.tearDownClass.__func__)
    _remember = base.TestVaultSyncFolder._remember

    def setUp(self) -> None:
        tmp = tempfile.TemporaryDirectory(prefix="xyz 同步 试坏-")  # spaces and Chinese in every path
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.key = self.root / "owner.key"
        self.assertEqual(base.run_xyz(self.bin_path, ["init-key", "--key", str(self.key)]).returncode, 0)
        self.a, self.b, self.cloud = (self.root / n for n in ("设备 A", "设备 B", "云 盘"))
        for d in (self.a, self.b, self.cloud):
            d.mkdir()

    def sync(self, local: Path, apply: bool = True) -> dict[str, list[str]]:
        return vsf.sync_vault_folders(self.bin_path, self.key, local, self.cloud, apply=apply)

    def cli(self, local: Path, sync_dir: Path, *extra: str) -> tuple[int, str]:
        out = io.StringIO()
        argv = ["--binary", str(self.bin_path), "--key", str(self.key), "--local-dir", str(local), "--sync-dir", str(sync_dir), *extra]
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(out):
            rc = vsf.main(argv)
        return rc, out.getvalue()

    def forget(self, vault: Path, rid: str) -> None:
        res = base.run_xyz(self.bin_path, ["forget", rid, "--yes", "--no-receipt", "--key", str(self.key), "--dir", str(vault)])
        self.assertEqual(res.returncode, 0, res.stderr)

    def opens(self, vault: Path) -> bool:
        return base.run_xyz(self.bin_path, ["stats-dir", "--key", str(self.key), "--dir", str(vault)]).returncode == 0

    def import_chat(self, vault: Path, when: str) -> None:
        src = self.root / f"导出 {vault.name}"
        src.mkdir()
        msg = {"uuid": "m1", "sender": "human", "text": "两台设备导入的同一条消息", "created_at": when}
        (src / "conversations.json").write_text(json.dumps([{"uuid": "c1", "name": "聊天", "chat_messages": [msg]}]), encoding="utf-8")
        res = base.run_xyz(self.bin_path, ["import-folder", "--key", str(self.key), "--dir", str(vault), "--from", str(src)])
        self.assertEqual(res.returncode, 0, res.stderr)

    def test_pull_that_would_lock_the_whole_vault_stays_out(self) -> None:
        self.import_chat(self.a, "2026-01-01T00:00:00Z")
        self.import_chat(self.b, "2026-01-02T00:00:00Z")
        self._remember(self.key, self.a, "这一条没有冲突，应当照常过去")
        self.assertEqual(len(self.sync(self.a)["pushed"]), 2)
        for apply in (False, True):
            rep = self.sync(self.b, apply)
            self.assertEqual(len([c for c in rep["conflicts"] if c.startswith("would-lock-vault:")]), 1, rep)
            self.assertEqual(len(rep["pulled"]), 1, rep)
        self.assertTrue(self.opens(self.b), "the vault no longer opens after a sync")
        self.sync(self.a)
        self.assertTrue(self.opens(self.a), "the vault no longer opens after a sync")
        rc, out = self.cli(self.b, self.cloud, "--apply")
        self.assertEqual(rc, 1)
        self.assertIn("整个库会打不开", out)

    def test_missing_sync_folder_is_not_created(self) -> None:
        self._remember(self.key, self.a, "U 盘没插的时候不许假装备份好了")
        gone = self.root / "没插的 U 盘" / "xyz"
        for extra in ([], ["--apply"]):
            rc, out = self.cli(self.a, gone, *extra)
            self.assertEqual(rc, 2)
            self.assertIn("同步目录不存在", out)
            self.assertFalse(gone.parent.exists())

    def test_key_copy_under_another_name_is_refused_in_plain_words(self) -> None:
        self._remember(self.key, self.a, "钥匙不许上云")
        (self.cloud / "子目录").mkdir()
        leak = self.cloud / "子目录" / "备份.txt"
        shutil.copyfile(self.key, leak)
        rc, out = self.cli(self.a, self.cloud, "--apply")
        self.assertEqual(rc, 2)
        self.assertIn("备份.txt", out)
        self.assertNotIn("Traceback", out)
        self.assertEqual(list(self.cloud.glob("*.xyze")), [])

    def test_damaged_sync_record_never_brings_forgotten_back(self) -> None:
        rid = self._remember(self.key, self.a, "忘掉的不许因为记录坏了就回来")
        self.sync(self.a)
        self.forget(self.a, rid)
        (self.a / vsf.STATE_FILENAME).write_text("{bad", encoding="utf-8")
        rc, out = self.cli(self.a, self.cloud, "--apply")
        self.assertEqual(rc, 2)
        self.assertIn("同步记录读不出来", out)
        self.assertEqual(list(self.a.glob("vol-*.xyze")), [])

    def test_cloud_duplicates_links_and_placeholders_are_left_alone(self) -> None:
        rid = self._remember(self.key, self.a, "iCloud 的 2 号副本不许把忘掉的带回来")
        self.sync(self.a)
        vol = next(self.cloud.glob("vol-*.xyze"))
        shutil.copyfile(vol, self.cloud / f"{vol.stem} 2.xyze")
        self.forget(self.a, rid)
        if os.name != "nt":
            os.symlink(self.cloud / vol.name, self.cloud / "vol-link.xyze")
        self._remember(self.key, self.a, "云端还没下载完的这一卷不要再写一份")
        waiting = next(self.a.glob("vol-*.xyze")).name
        (self.cloud / f".{waiting}.icloud").write_bytes(b"")
        rep = self.sync(self.a)
        self.assertEqual((rep["pulled"], rep["pushed"], rep["conflicts"], rep["rejected"]), ([], [], [], []))
        self.assertIn(f"sync:{vol.stem} 2.xyze", rep["skipped_conflicts"])
        self.assertFalse((self.cloud / waiting).exists())

    def test_half_downloaded_copy_is_named_as_such(self) -> None:
        self._remember(self.key, self.a, "云端只剩半截的时候，本机这份是好的")
        self.sync(self.a)
        vol = next(self.cloud.glob("vol-*.xyze"))
        vol.write_bytes(vol.read_bytes()[:100])
        self.assertEqual(self.sync(self.a)["conflicts"], [f"remote-damaged:{vol.name}"])
        vol.unlink()  # what the message tells the user to do
        self.assertEqual(self.sync(self.a)["repushed"], [vol.name])
        self.assertEqual(self.sync(self.b)["pulled"], [vol.name])

    def test_preview_leaves_no_trace(self) -> None:
        self._remember(self.key, self.a, "预演不许动任何东西")
        self.sync(self.a)
        fresh = self.root / "新设备"
        self.assertEqual(len(self.sync(fresh, apply=False)["pulled"]), 1)
        self.assertFalse(fresh.exists())
        self.assertEqual(len(self.sync(self.b, apply=False)["pulled"]), 1)
        self.assertEqual(list(self.b.iterdir()), [])
        self.sync(self.b)
        self.assertFalse((self.b / vsf.STAGE_DIRNAME).exists())

    def test_screen_says_forget_does_not_travel(self) -> None:
        rid = self._remember(self.key, self.a, "三台设备里只忘了一台")
        self.sync(self.a)
        self.sync(self.b)
        self.forget(self.a, rid)
        rc, out = self.cli(self.a, self.cloud, "--apply")
        self.assertEqual(rc, 0)
        self.assertIn("LOCAL_DELETED_REMOTE_KEPT", out)
        self.assertIn(vsf.FORGET_NOTE, out)
        next(self.cloud.glob("vol-*.xyze")).unlink()
        rc, out = self.cli(self.b, self.cloud, "--apply")  # B never forgot: it puts the volume back, and says so
        self.assertIn("PUT_BACK", out)
        self.assertIn(vsf.FORGET_NOTE, out)
        self.assertEqual(self.sync(self.a)["pulled"], [])

    def test_killed_half_way_still_remembers_what_was_copied(self) -> None:
        ids = [self._remember(self.key, self.a, f"第 {i} 条，中途被打断") for i in range(2)]
        real, calls = vsf.atomic_copy_volume, []

        def once(src: Path, dst: Path, sha: str) -> None:
            if calls:
                raise KeyboardInterrupt
            calls.append(dst.name)
            real(src, dst, sha)

        with mock.patch.object(vsf, "atomic_copy_volume", side_effect=once), self.assertRaises(KeyboardInterrupt):
            self.sync(self.a)
        self.assertEqual(list(vsf.load_sync_state(self.a)), calls)
        for rid in ids:
            self.forget(self.a, rid)
        self.assertEqual(self.sync(self.a)["pulled"], [])

    def test_volume_is_flushed_and_checked_before_it_gets_its_name(self) -> None:
        self._remember(self.key, self.a, "拔 U 盘也不许留下半截")
        name = next(self.a.glob("vol-*.xyze")).name
        seen = []
        with mock.patch.object(vsf.os, "fsync", side_effect=lambda fd: seen.append((self.cloud / name).exists())):
            self.sync(self.a)
        self.assertEqual(seen, [False])
        (self.cloud / name).unlink()
        with mock.patch.object(shutil, "copyfile", side_effect=lambda s, d: Path(d).write_bytes(b"changed meanwhile")):
            rep = self.sync(self.a)
        self.assertEqual(len(rep["copy_errors"]), 1)
        self.assertEqual(list(self.cloud.iterdir()), [])


if __name__ == "__main__":
    unittest.main()
