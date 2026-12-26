"""Synthetic tests for scripts/package_desktop.py. Run with python3 -I -S test_package_desktop.py."""
from pathlib import Path
import re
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
                self.assertIn(b"ConceptNet Numberbatch", zf.read("NOTICE.txt"))
                names = set(zf.namelist())
                self.assertEqual(
                    names,
                    {
                        "XYZ.app/Contents/Info.plist",
                        "XYZ.app/Contents/MacOS/XYZ-launch",
                        "XYZ.app/Contents/MacOS/xyz-memory",
                        "Start-XYZ.command",
                        "README-OPEN.txt",
                        "NOTICE.txt",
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
                    {"XYZ/xyz.exe", "XYZ/Start-XYZ.bat", "XYZ/README-OPEN.txt", "XYZ/NOTICE.txt"},
                )
                bat = zf.read("XYZ/Start-XYZ.bat")
                self.assertIn(b"\r\n", bat)
                self.assertIn(b'"%~dp0xyz.exe" start', bat)
                # Without it the window prints the page link, access token included.
                self.assertIn(b"\r\nset XYZ_MEMORY_LAUNCHER=1\r\n", bat)

            # Verify Linux bundle has 0755 Start-XYZ.sh and xyz binary.
            with zipfile.ZipFile(dist / "XYZ-Linux-amd64.zip") as zf:
                self.assertEqual(
                    set(zf.namelist()),
                    {"XYZ/xyz", "XYZ/Start-XYZ.sh", "XYZ/XYZ.desktop", "XYZ/README-OPEN.txt", "XYZ/NOTICE.txt"},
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


BINS = (
    "xyz-memory-darwin-arm64",
    "xyz-memory-darwin-amd64",
    "xyz-memory-windows-amd64.exe",
    "xyz-memory-windows-arm64.exe",
    "xyz-memory-linux-amd64",
    "xyz-memory-linux-arm64",
)
ROOT = SCRIPT.parent.parent
# A launcher line names its target as "$HERE/<path>" (sh) or "%~dp0<path>" (bat).
REF = re.compile(r'"(?:\$HERE/|%~dp0)([^"]+)"')
LAUNCHERS = {
    "XYZ-macOS-%s.zip": ("Start-XYZ.command", "XYZ.app/Contents/MacOS/XYZ-launch"),
    "XYZ-Windows-%s.zip": ("XYZ/Start-XYZ.bat",),
    "XYZ-Linux-%s.zip": ("XYZ/Start-XYZ.sh",),
}


def pack(dist: Path) -> None:
    for name in BINS:
        (dist / name).write_bytes(b"SYNTHETIC-BIN-" + name.encode("ascii"))
    subprocess.run(
        [sys.executable, "-I", "-S", str(SCRIPT), str(dist)],
        capture_output=True, text=True, check=True,
    )


class LauncherTargetTests(unittest.TestCase):
    """Every launcher must point at a file that is really in the same zip."""

    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self._tmp.cleanup)
        self.dist = Path(self._tmp.name)
        pack(self.dist)

    def test_launcher_targets_exist_in_zip(self):
        for pattern, launchers in LAUNCHERS.items():
            for arch in ("arm64", "amd64"):
                with zipfile.ZipFile(self.dist / (pattern % arch)) as zf:
                    names = set(zf.namelist())
                    for launcher in launchers:
                        text = zf.read(launcher).decode("utf-8")
                        refs = REF.findall(text)
                        self.assertTrue(refs, f"{launcher}: no target found")
                        base = launcher.rpartition("/")[0]
                        for rel in refs:
                            target = (base + "/" + rel) if base else rel
                            self.assertIn(target, names, f"{pattern % arch}: {launcher} points at missing {target}")
                            if not target.endswith(".exe"):
                                mode = stat.S_IMODE(zf.getinfo(target).external_attr >> 16)
                                self.assertEqual(mode, 0o755, f"{target} is not executable")
                        # The target must be run with the start subcommand.
                        self.assertRegex(text, r'"(?:\$HERE/|%~dp0)[^"]+" start')

    def test_plist_executable_is_in_the_bundle(self):
        with zipfile.ZipFile(self.dist / "XYZ-macOS-arm64.zip") as zf:
            root = ET.fromstring(zf.read("XYZ.app/Contents/Info.plist"))
            items = [e.text for e in root.find("dict")]
            exe = items[items.index("CFBundleExecutable") + 1]
            target = "XYZ.app/Contents/MacOS/" + exe
            self.assertIn(target, zf.namelist())
            self.assertEqual(stat.S_IMODE(zf.getinfo(target).external_attr >> 16), 0o755)

    def test_zip_is_reproducible(self):
        first = {p.name: p.read_bytes() for p in self.dist.glob("XYZ-*.zip")}
        self.assertEqual(len(first), 6)
        # zip stores time in 2-second steps, so comparing two quick builds can
        # pass by luck; check every entry's stamp directly.
        for name in first:
            with zipfile.ZipFile(self.dist / name) as zf:
                for info in zf.infolist():
                    self.assertEqual(info.date_time, (2026, 1, 1, 0, 0, 0), f"{name}:{info.filename}")
        with tempfile.TemporaryDirectory() as tmp2:
            pack(Path(tmp2))
            for name, data in first.items():
                self.assertEqual((Path(tmp2) / name).read_bytes(), data, name)

    def test_windows_bat_waits_after_error(self):
        with zipfile.ZipFile(self.dist / "XYZ-Windows-amd64.zip") as zf:
            bat = zf.read("XYZ/Start-XYZ.bat").decode("utf-8")
        self.assertIn("if errorlevel 1", bat)
        self.assertIn("pause", bat)

    def test_linux_launcher_sets_launcher_env(self):
        with zipfile.ZipFile(self.dist / "XYZ-Linux-amd64.zip") as zf:
            self.assertIn("XYZ_MEMORY_LAUNCHER=1", zf.read("XYZ/Start-XYZ.sh").decode("utf-8"))


class FirstOpenTextTests(unittest.TestCase):
    """README-OPEN must say what really happens to a zip downloaded in a browser."""

    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self._tmp.cleanup)
        self.dist = Path(self._tmp.name)
        pack(self.dist)

    def readme(self, zipname, member):
        with zipfile.ZipFile(self.dist / zipname) as zf:
            return zf.read(member).decode("utf-8")

    def test_macos_readme_gives_the_macos_15_path(self):
        text = self.readme("XYZ-macOS-arm64.zip", "README-OPEN.txt")
        for need in ("macOS 15", "Privacy & Security", "Open Anyway", "隐私与安全性", "仍要打开"):
            self.assertIn(need, text)
        # Right-click -> Open only works before macOS 15; it must be tied to those versions.
        self.assertIn("macOS 13", text)
        for line in text.splitlines():
            if "right-click" in line.lower() or "右键" in line:
                self.assertRegex(line, r"1[2-5]", "right-click line without a macOS version: " + line)

    def test_macos_readme_says_command_file_is_blocked_too(self):
        text = self.readme("XYZ-macOS-arm64.zip", "README-OPEN.txt")
        self.assertNotIn("Recommended on unsigned", text)
        self.assertIn("Start-XYZ.command", text)
        self.assertRegex(text, r"(?i)also (asks|blocked)|同样会被")

    def test_windows_readme_mentions_smartscreen(self):
        text = self.readme("XYZ-Windows-amd64.zip", "XYZ/README-OPEN.txt")
        self.assertIn("SmartScreen", text)
        self.assertIn("More info", text)

    def test_ci_runs_this_test_file(self):
        ci = (ROOT / ".github" / "workflows" / "ci.yml").read_text(encoding="utf-8")
        self.assertIn("scripts/test_package_desktop.py", ci)


if __name__ == "__main__":
    unittest.main(verbosity=2)
