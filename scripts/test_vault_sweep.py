"""Tests for scripts/vault_sweep.py.

Fixtures are built with the product's own commands (init-key, import-dir, forget),
not hand-named files, so a change in how xyz-memory names volumes turns these red.
Each rule has a case that breaks only that rule. Uses a throwaway HOME and
synthetic text only. Set XYZ_MEMORY_BIN to reuse a built binary.
"""
from pathlib import Path
import json
import os
import subprocess as sp
import sys
import tempfile
import unittest

SCRIPT = Path(__file__).with_name("vault_sweep.py")
REPO_ROOT = SCRIPT.parent.parent
A, B, C, D, E, F = ("a" * 64, "b" * 64, "c" * 64, "d" * 64, "e" * 64, "f" * 64)


def build_exe(dest: Path) -> Path:
    pre = os.environ.get("XYZ_MEMORY_BIN")
    if pre:
        return Path(pre)
    sp.run(["go", "build", "-o", str(dest), "./cmd/xyz-memory"], cwd=REPO_ROOT, check=True)
    return dest


class SweepCase(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls._tmp = tempfile.TemporaryDirectory()
        cls.root = Path(cls._tmp.name)
        cls.exe = build_exe(cls.root / "xyz-memory")
        cls.home = cls.root / "home"
        cls.home.mkdir()
        cls.n = 0

    @classmethod
    def tearDownClass(cls):
        cls._tmp.cleanup()

    def env(self):
        e = dict(os.environ)
        e.update({"HOME": str(self.home), "USERPROFILE": str(self.home), "PGHOST": "/nonexistent"})
        return e

    def run_cli(self, *args, stdin=None):
        return sp.run([str(self.exe), *args], input=stdin, capture_output=True, env=self.env(), check=True)

    def new_vault(self, volumes=2, forget_last=False):
        """Fresh key + vault made with import-dir (and forget) like a real user."""
        type(self).n += 1
        base = self.root / f"case{self.n}"
        base.mkdir()
        key, vault = base / "owner.key", base / "vault"
        self.run_cli("init-key", "--key", str(key))
        ids = [(A, B), (C, D), (E, F)][:volumes]
        for rid, sha in ids:
            seed = json.dumps({"schema": "xyz.memory.v1", "records": [{
                "id": rid, "source": "text", "source_sha256": sha, "role": "note",
                "text": "SYNTHETIC-SWEEP-" + rid[:4], "visibility": "private"}]}).encode()
            self.run_cli("import-dir", "--key", str(key), "--dir", str(vault), stdin=seed)
        if forget_last:
            self.run_cli("forget", ids[-1][0], "--yes", "--key", str(key), "--dir", str(vault))
        return key, vault

    def sweep(self, key, vault, exe=None, extra=()):
        return sp.run(
            [sys.executable, "-I", "-S", str(SCRIPT), "--bin", str(exe or self.exe), "--key", str(key),
             "--dir", str(vault), "--json", *extra],
            capture_output=True, text=True, env=self.env())

    def report(self, key, vault, rc):
        p = self.sweep(key, vault)
        self.assertEqual(p.returncode, rc, p.stdout + p.stderr)
        return json.loads(p.stdout)

    @staticmethod
    def kinds(rep):
        return sorted(h["kind"] for h in rep["sync_hazards"])


class VaultSweepTests(SweepCase):
    def test_real_vault_with_receipts_passes(self):
        # Red on the first version: it only knew vol-0001.xyze and called
        # every volume and the receipt file "duplicate".
        key, vault = self.new_vault(volumes=3, forget_last=True)
        names = sorted(p.name for p in vault.iterdir())
        self.assertIn("forget-receipts.xyze", names)
        self.assertTrue(all(n.startswith("vol-") for n in names if n != "forget-receipts.xyze"), names)
        rep = self.report(key, vault, 0)
        self.assertTrue(rep["ok"])
        self.assertEqual((rep["healthy_volumes"], rep["volumes_checked"]), (2, 2))
        self.assertEqual(rep["total_records"], 2)
        self.assertEqual(rep["sync_hazards"], [])
        self.assertEqual(rep["receipt_files"], ["forget-receipts.xyze"])

    def test_old_style_volume_name_still_passes(self):
        # alpha.2/3 vaults: one hand-named volume written by `import --out`.
        type(self).n += 1
        base = self.root / f"old{self.n}"
        vault = base / "vault"
        vault.mkdir(parents=True)
        key = base / "owner.key"
        self.run_cli("init-key", "--key", str(key))
        seed = json.dumps({"schema": "xyz.memory.v1", "records": [{
            "id": A, "source": "text", "source_sha256": B, "role": "note",
            "text": "SYNTHETIC-SWEEP-OLD", "visibility": "private"}]}).encode()
        self.run_cli("import", "--key", str(key), "--out", str(vault / "vol-0001.xyze"), stdin=seed)
        rep = self.report(key, vault, 0)
        self.assertEqual((rep["healthy_volumes"], rep["volumes_checked"]), (1, 1))

    def test_receipts_and_pending_files_are_never_called_duplicates(self):
        key, vault = self.new_vault(volumes=1)
        (vault / "forget-receipts.xyze").write_bytes(b"x")
        (vault / "publish.xyze").write_bytes(b"x")
        p = self.sweep(key, vault)
        self.assertEqual(p.returncode, 0, p.stdout)
        rep = json.loads(p.stdout)
        self.assertEqual(rep["receipt_files"], ["forget-receipts.xyze", "publish.xyze"])
        self.assertNotIn("duplicate", p.stdout)
        self.assertEqual(rep["volumes_checked"], 1)

    def test_icloud_placeholder_only(self):
        key, vault = self.new_vault(volumes=1)
        (vault / ".vol-0002.xyze.icloud").write_bytes(b"stub")
        self.assertEqual(self.kinds(self.report(key, vault, 1)), ["icloud_evicted_placeholder"])

    def test_partial_transfer_suffixes_only(self):
        key, vault = self.new_vault(volumes=1)
        for suffix in (".tmp", ".part", ".partial"):
            with self.subTest(suffix=suffix):
                f = vault / ("vol-x" + suffix)
                f.write_bytes(b"half")
                self.assertEqual(self.kinds(self.report(key, vault, 1)), ["partial_transfer"])
                f.unlink()

    def test_sync_copies_flagged_with_compare_first_note(self):
        key, vault = self.new_vault(volumes=1)
        (src,) = [p for p in vault.iterdir() if p.name.startswith("vol-")]
        for copy in (src.stem + ".sync-conflict-20261221.xyze", src.stem + " 2.xyze",
                     src.stem + " (1).xyze", src.stem + " (conflicted copy).xyze"):
            with self.subTest(copy=copy):
                f = vault / copy
                f.write_bytes(src.read_bytes())
                rep = self.report(key, vault, 1)
                self.assertEqual(self.kinds(rep), ["sync_conflict_copy"])
                self.assertIn("compare", rep["sync_hazards"][0]["note"])
                self.assertEqual(rep["healthy_volumes"], 1)
                f.unlink()

    def test_zero_byte_volume_only(self):
        key, vault = self.new_vault(volumes=1)
        (vault / "vol-20261221T000000Z-00000000.xyze").write_bytes(b"")
        rep = self.report(key, vault, 1)
        self.assertEqual(self.kinds(rep), ["zero_byte_volume"])
        self.assertEqual(rep["damaged_volumes"], [])

    def test_corrupt_volume_pinpointed_next_to_healthy_one(self):
        key, vault = self.new_vault(volumes=1)
        (vault / "vol-20261221T000001Z-00000001.xyze").write_bytes(b"not-a-valid-xyze-capsule")
        rep = self.report(key, vault, 1)
        self.assertEqual(rep["healthy_volumes"], 1)
        self.assertEqual([d["file"] for d in rep["damaged_volumes"]], ["vol-20261221T000001Z-00000001.xyze"])
        self.assertEqual(rep["sync_hazards"], [])

    def test_key_wrong_size_skips_verify(self):
        key, vault = self.new_vault(volumes=1)
        key.write_bytes(b"short")
        os.chmod(key, 0o600)
        rep = self.report(key, vault, 1)
        self.assertEqual(rep["key_issues"], ["key_wrong_size:5"])
        self.assertEqual(rep["volumes_checked"], 1)
        self.assertTrue(rep["verify_skipped"])
        self.assertEqual((rep["healthy_volumes"], rep["damaged_volumes"]), (0, []))

    def test_key_missing_and_not_regular(self):
        key, vault = self.new_vault(volumes=1)
        self.assertEqual(self.report(key.with_name("nokey"), vault, 1)["key_issues"], ["key_missing: nokey"])
        d = key.with_name("keydir")
        d.mkdir()
        self.assertEqual(self.report(d, vault, 1)["key_issues"], ["key_not_regular_file"])

    @unittest.skipIf(os.name == "nt", "Unix permission bits")
    def test_key_perm_too_open_only(self):
        key, vault = self.new_vault(volumes=1)
        os.chmod(key, 0o644)
        rep = self.report(key, vault, 1)
        self.assertEqual([i.split(":")[0] for i in rep["key_issues"]], ["key_perm_too_open"])
        # The product refuses a loose key, so verify would fail for every volume:
        # report "not verified", not "damaged".
        self.assertTrue(rep["verify_skipped"])
        self.assertEqual((rep["healthy_volumes"], rep["damaged_volumes"]), (0, []))
        self.assertEqual(rep["sync_hazards"], [])

    def test_sweep_changes_nothing(self):
        key, vault = self.new_vault(volumes=2, forget_last=True)
        (vault / "vol-x 2.xyze").write_bytes(b"dup")
        (vault / "junk.tmp").write_bytes(b"half")
        snap = lambda: {p.name: (p.read_bytes(), p.stat().st_mtime_ns) for p in vault.iterdir()}
        before = snap()
        self.report(key, vault, 1)
        self.assertEqual(snap(), before)

    def test_missing_binary_is_one_line_not_traceback(self):
        key, vault = self.new_vault(volumes=1)
        p = self.sweep(key, vault, exe=self.root / "no-such-binary")
        self.assertEqual(p.returncode, 2)
        self.assertNotIn("Traceback", p.stderr)
        self.assertIn("not found", p.stderr)

    def test_text_output_line(self):
        key, vault = self.new_vault(volumes=2)
        p = sp.run([sys.executable, "-I", "-S", str(SCRIPT), "--bin", str(self.exe), "--key", str(key),
                    "--dir", str(vault)], capture_output=True, text=True, env=self.env())
        self.assertEqual(p.returncode, 0)
        self.assertIn("XYZ VAULT SWEEP PASS: healthy=2/2", p.stdout)


if __name__ == "__main__":
    unittest.main(verbosity=2)
