"""Synthetic tests for scripts/package_desktop.py. Run with python3 -I -S test_package_desktop.py."""
from pathlib import Path
import stat
import subprocess
import sys
import tempfile
import unittest
import xml.etree.ElementTree as ET
import zipfile

SCRIPT = Path(__file__).with_name("package_desktop.py")


class DesktopPackagingTests(unittest.TestCase):
    def test_packages_all_three_platforms_with_exec_bits_and_valid_plist(self):
        with tempfile.TemporaryDirectory() as tmp:
            dist = Path(tmp)
            for name in (
                "xyz-memory-darwin-arm64",
                "xyz-memory-darwin-amd64",
                "xyz-memory-windows-amd64.exe",
                "xyz-memory-windows-arm64.exe",
                "xyz-memory-linux-amd64",
                "xyz-memory-linux-arm64",
            ):
                (dist / name).write_bytes(b"SYNTHETIC-BIN-" + name.encode("ascii"))

            proc = subprocess.run(
                [sys.executable, "-I", "-S", str(SCRIPT), str(dist)],
                capture_output=True,
                text=True,
                check=True,
            )
            self.assertIn("PACKED XYZ-macOS-arm64.zip", proc.stdout)
            self.assertIn("PACKED XYZ-Windows-amd64.zip", proc.stdout)
            self.assertIn("PACKED XYZ-Linux-amd64.zip", proc.stdout)

            # Verify macOS XYZ.app bundle layout, Info.plist XML, Start-XYZ.command, and 0755 exec bits.
            with zipfile.ZipFile(dist / "XYZ-macOS-arm64.zip") as zf:
                names = set(zf.namelist())
                self.assertEqual(
                    names,
                    {
                        "XYZ.app/Contents/Info.plist",
                        "XYZ.app/Contents/MacOS/XYZ-launch",
                        "XYZ.app/Contents/MacOS/xyz-memory",
                        "Start-XYZ.command",
                        "README-OPEN.txt",
                    },
                )
                ET.fromstring(zf.read("XYZ.app/Contents/Info.plist"))
                self.assertIn(b"XYZ_MEMORY_LAUNCHER=1", zf.read("Start-XYZ.command"))
                self.assertIn(b"XYZ_MEMORY_LAUNCHER=1", zf.read("XYZ.app/Contents/MacOS/XYZ-launch"))
                for exe in (
                    "XYZ.app/Contents/MacOS/XYZ-launch",
                    "XYZ.app/Contents/MacOS/xyz-memory",
                    "Start-XYZ.command",
                ):
                    mode = stat.S_IMODE(zf.getinfo(exe).external_attr >> 16)
                    self.assertEqual(mode, 0o755, exe)

            # Verify Windows bundle has CRLF Start-XYZ.bat and xyz.exe.
            with zipfile.ZipFile(dist / "XYZ-Windows-amd64.zip") as zf:
                self.assertEqual(
                    set(zf.namelist()),
                    {"XYZ/xyz.exe", "XYZ/Start-XYZ.bat", "XYZ/README-OPEN.txt"},
                )
                bat = zf.read("XYZ/Start-XYZ.bat")
                self.assertIn(b"\r\n", bat)
                self.assertIn(b'"%~dp0xyz.exe" start', bat)

            # Verify Linux bundle has 0755 Start-XYZ.sh and xyz binary.
            with zipfile.ZipFile(dist / "XYZ-Linux-amd64.zip") as zf:
                self.assertEqual(
                    set(zf.namelist()),
                    {"XYZ/xyz", "XYZ/Start-XYZ.sh", "XYZ/XYZ.desktop", "XYZ/README-OPEN.txt"},
                )
                for exe in ("XYZ/xyz", "XYZ/Start-XYZ.sh"):
                    mode = stat.S_IMODE(zf.getinfo(exe).external_attr >> 16)
                    self.assertEqual(mode, 0o755, exe)

    def test_refuses_empty_dist_directory(self):
        with tempfile.TemporaryDirectory() as tmp:
            proc = subprocess.run(
                [sys.executable, "-I", "-S", str(SCRIPT), tmp],
                capture_output=True,
                text=True,
            )
            self.assertNotEqual(proc.returncode, 0)


if __name__ == "__main__":
    unittest.main(verbosity=2)
