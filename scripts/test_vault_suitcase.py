"""Unit tests for scripts/vault_suitcase.py (portable encrypted suitcase)."""
from pathlib import Path
import json
import subprocess as sp
import sys
import tempfile
import unittest
import zipfile

SCRIPT = Path(__file__).with_name("vault_suitcase.py")
REPO_ROOT = SCRIPT.parent.parent


class VaultSuitcaseTests(unittest.TestCase):
    def test_pack_unpack_and_refuse_tampered_or_embedded_key(self):
        with tempfile.TemporaryDirectory(prefix="xyz-suitcase-test-") as tmp:
            root = Path(tmp)
            exe = root / "xyz-memory"
            sp.run(["go", "build", "-o", str(exe), "./cmd/xyz-memory"], cwd=REPO_ROOT, check=True)
            key = root / "owner.key"
            src_vault = root / "machine_a_vault"
            dst_vault = root / "machine_b_vault"
            suitcase = root / "XYZ-Suitcase.zip"
            src_vault.mkdir()
            sp.run([str(exe), "init-key", "--key", str(key)], check=True)

            seed = json.dumps({
                "schema": "xyz.memory.v1",
                "records": [{
                    "id": "c" * 64,
                    "source": "text",
                    "source_sha256": "d" * 64,
                    "role": "note",
                    "text": "SYNTHETIC-SUITCASE-PORTABLE-OK",
                    "visibility": "private",
                }],
            }).encode("utf-8")
            sp.run(
                [str(exe), "import", "--key", str(key), "--out", str(src_vault / "vol-0001.xyze")],
                input=seed,
                check=True,
                capture_output=True,
            )

            # 1. Pack suitcase on Machine A; confirm no key inside ZIP.
            p_res = sp.run(
                [sys.executable, "-I", "-S", str(SCRIPT), "pack", "--bin", str(exe), "--key", str(key), "--dir", str(src_vault), "--out", str(suitcase)],
                capture_output=True,
                text=True,
                check=True,
            )
            prep = json.loads(p_res.stdout)
            self.assertFalse(prep["key_included"])
            self.assertEqual(prep["total_volumes"], 1)
            self.assertEqual(prep["total_records"], 1)
            with zipfile.ZipFile(suitcase) as zf:
                self.assertFalse(any("key" in n.lower() for n in zf.namelist()))

            # 2. Unpack & verify cleanly on Machine B.
            u_res = sp.run(
                [sys.executable, "-I", "-S", str(SCRIPT), "unpack", "--bin", str(exe), "--key", str(key), "--in", str(suitcase), "--dir", str(dst_vault)],
                capture_output=True,
                text=True,
                check=True,
            )
            urep = json.loads(u_res.stdout)
            self.assertEqual(urep["restored_volumes"], 1)
            self.assertEqual(urep["verified_records"], 1)
            self.assertTrue(urep["key_kept_separate"])

            # 3. Refuse suitcase that embeds a raw key file.
            bad_zip = root / "bad-with-key.zip"
            with zipfile.ZipFile(suitcase, "r") as zin, zipfile.ZipFile(bad_zip, "w") as zout:
                for info in zin.infolist():
                    zout.writestr(info, zin.read(info.filename))
                zout.writestr("owner.key", b"x" * 32)
            bad = sp.run(
                [sys.executable, "-I", "-S", str(SCRIPT), "unpack", "--bin", str(exe), "--key", str(key), "--in", str(bad_zip), "--dir", str(root / "dst2")],
                capture_output=True,
                text=True,
            )
            self.assertNotEqual(bad.returncode, 0)


if __name__ == "__main__":
    unittest.main(verbosity=2)
