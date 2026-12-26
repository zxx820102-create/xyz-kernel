"""Tests for scripts/package_mcpb.py. Run with python3 -I -S -B scripts/test_package_mcpb.py.

XYZ_MCPB_BUNDLE=path/to/XYZ-Memory.mcpb starts that finished file instead of
one built here; the release gate uses it on the file about to be published.
"""
import json
import os
from pathlib import Path
import stat
import subprocess
import sys
import tempfile
import unittest
import zipfile

SCRIPT = Path(__file__).resolve().with_name("package_mcpb.py")
ROOT = SCRIPT.parent.parent
BINS = [
    f"xyz-memory-{system}-{arch}{'.exe' if system == 'windows' else ''}"
    for system in ("darwin", "linux", "windows")
    for arch in ("arm64", "amd64")
]
MAIN, WIN_ARM = "XYZ-Memory.mcpb", "XYZ-Memory-Windows-arm64.mcpb"


def fake_binary(name):
    """A stand-in that says which program it is and what it was asked to do."""
    return f'#!/bin/sh\necho "{name} $*"\n'.encode("ascii")


def pack(dist, version="v1.2.3", check=True):
    return subprocess.run(
        [sys.executable, "-I", "-S", "-B", str(SCRIPT), str(dist), version],
        capture_output=True, text=True, encoding="utf-8", check=check,
    )


def unpack(bundle, dest):
    """Extract the way the official unpacker does: keep each file's Unix mode."""
    with zipfile.ZipFile(bundle) as zf:
        for info in zf.infolist():
            path = Path(zf.extract(info, dest))
            path.chmod(stat.S_IMODE(info.external_attr >> 16))
    return dest


def resolve(ext, platform, home):
    """The command an app runs: per-platform override first, then variables."""
    config = json.loads((ext / "manifest.json").read_text(encoding="utf-8"))["server"]["mcp_config"]
    config = {**config, **config.get("platform_overrides", {}).get(platform, {})}

    def fill(text):
        return text.replace("${__dirname}", str(ext)).replace("${HOME}", str(home))

    env = {k: fill(v) for k, v in config["env"].items()}
    return [fill(config["command"]), *map(fill, config["args"])], env


class PackTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.tmp = Path(tmp.name)
        self.dist = self.make_dist("dist")

    def make_dist(self, name):
        dist = self.tmp / name
        dist.mkdir()
        for binary in BINS:
            (dist / binary).write_bytes(fake_binary(binary))
        return dist

    def test_same_input_same_bytes(self):
        pack(self.dist)
        again = self.make_dist("again")
        for path in again.iterdir():
            os.utime(path, (1, 1))
        pack(again)
        for name in (MAIN, WIN_ARM):
            self.assertEqual((self.dist / name).read_bytes(), (again / name).read_bytes(), name)
            with zipfile.ZipFile(self.dist / name) as zf:
                for info in zf.infolist():
                    self.assertEqual(info.date_time, (2026, 1, 1, 0, 0, 0), info.filename)

    @unittest.skipIf(os.name == "nt", "the launcher is only used on macOS and Linux")
    def test_launcher_picks_system_and_chip(self):
        pack(self.dist)
        ext = unpack(self.dist / MAIN, self.tmp / "Claude Extensions")
        fakes = self.tmp / "fakes"
        fakes.mkdir()
        uname = fakes / "uname"
        env = {"PATH": f"{fakes}{os.pathsep}{os.environ['PATH']}"}

        def launch(platform, system, chip):
            uname.write_text(f'#!/bin/sh\n[ "$1" = -s ] && echo {system} || echo {chip}\n', encoding="ascii")
            uname.chmod(0o755)
            command, _ = resolve(ext, platform, self.tmp)
            return subprocess.run(command, env=env, capture_output=True, text=True, encoding="utf-8")

        for platform, system, chip, want in (
            ("darwin", "Darwin", "arm64", "xyz-memory-darwin-arm64"),
            ("darwin", "Darwin", "x86_64", "xyz-memory-darwin-amd64"),
            ("linux", "Linux", "aarch64", "xyz-memory-linux-arm64"),
            ("linux", "Linux", "x86_64", "xyz-memory-linux-amd64"),
        ):
            self.assertEqual(launch(platform, system, chip).stdout, f"{want} mcp\n")
        other = launch("linux", "Linux", "riscv64")
        self.assertEqual((other.returncode, other.stdout), (1, ""))
        self.assertIn("riscv64", other.stderr)

    def test_windows_gets_its_own_program(self):
        pack(self.dist)
        for bundle, want in ((MAIN, "xyz-memory-windows-amd64.exe"), (WIN_ARM, "xyz-memory-windows-arm64.exe")):
            ext = unpack(self.dist / bundle, self.tmp / bundle.removesuffix(".mcpb"))
            command, _ = resolve(ext, "win32", self.tmp)
            self.assertEqual(Path(command[0]).read_bytes(), fake_binary(want))
            self.assertEqual(command[1:], ["mcp"])

    def test_entry_point_is_in_the_bundle_and_version_is_plain(self):
        pack(self.dist, "v1.0.0-alpha.7")
        for bundle in (MAIN, WIN_ARM):
            with zipfile.ZipFile(self.dist / bundle) as zf:
                data = json.loads(zf.read("manifest.json"))
                self.assertIn(data["server"]["entry_point"], zf.namelist())
                self.assertIn(b"ConceptNet Numberbatch", zf.read("NOTICE.txt"))
                self.assertEqual(data["version"], "1.0.0-alpha.7")

    def test_refuses_missing_program_or_bad_version(self):
        self.assertNotEqual(pack(self.dist, "main", check=False).returncode, 0)
        (self.dist / "xyz-memory-darwin-arm64").unlink()
        proc = pack(self.dist, check=False)
        self.assertNotEqual(proc.returncode, 0)
        self.assertIn("xyz-memory-darwin-arm64", proc.stderr)
        self.assertEqual(list(self.dist.glob("*.mcpb")), [])

    def test_text_names_downloads_that_exist(self):
        """The install window sends people to the desktop zips; those names must be real."""
        pack(self.dist)
        with zipfile.ZipFile(self.dist / MAIN) as zf:
            text = json.loads(zf.read("manifest.json"))["long_description"]
        desktop = SCRIPT.with_name("package_desktop.py")
        subprocess.run(
            [sys.executable, "-I", "-S", "-B", str(desktop), str(self.dist)], capture_output=True, check=True
        )
        for system in ("macOS", "Windows", "Linux"):
            self.assertEqual(text.count(f"XYZ-{system}"), 2, "once in Chinese, once in English")
            with zipfile.ZipFile(self.dist / f"XYZ-{system}-amd64.zip") as zf:
                names = [n.rpartition("/")[2].partition(".")[0] for n in zf.namelist()]
            for needed in ("Start-XYZ", "README-OPEN"):
                self.assertIn(needed, names)
                self.assertEqual(text.count(needed), 2)

    def test_release_packs_before_checksums_and_starts_the_result(self):
        workflow = (ROOT / ".github" / "workflows" / "release.yml").read_text(encoding="utf-8")
        packed = workflow.index("scripts/package_mcpb.py dist")
        summed = workflow.index("sha256sum *")
        started = workflow.index("XYZ_MCPB_BUNDLE=dist/XYZ-Memory.mcpb")
        published = workflow.index("action-gh-release")
        self.assertTrue(packed < summed < started < published)


class LaunchTests(unittest.TestCase):
    """Start the real program with the manifest's own command, in a clean home."""

    @classmethod
    def setUpClass(cls):
        tmp = tempfile.TemporaryDirectory()
        cls.addClassCleanup(tmp.cleanup)
        base = Path(tmp.name)
        bundle = os.environ.get("XYZ_MCPB_BUNDLE")
        if not bundle:
            for binary in BINS:
                (base / binary).write_bytes(fake_binary(binary))
            target = {"win32": "windows"}.get(sys.platform, sys.platform)
            arch = subprocess.run(
                ["go", "env", "GOARCH"], capture_output=True, text=True, check=True, cwd=ROOT
            ).stdout.strip()
            host = base / f"xyz-memory-{target}-{arch}{'.exe' if os.name == 'nt' else ''}"
            host.unlink()  # go build will not overwrite a file it did not make
            subprocess.run(["go", "build", "-o", str(host), "./cmd/xyz-memory"], cwd=ROOT, check=True)
            pack(base)
            bundle = base / (WIN_ARM if (target, arch) == ("windows", "arm64") else MAIN)
        cls.home = base / "home"
        cls.home.mkdir()
        cls.ext = unpack(bundle, base / "Claude Extensions")
        cls.command, cls.config_env = resolve(cls.ext, sys.platform, cls.home)
        cls.env = {k: os.environ[k] for k in ("PATH", "SYSTEMROOT", "TEMP", "TMP") if k in os.environ}
        cls.env.update(HOME=str(cls.home), USERPROFILE=str(cls.home), APPDATA=str(cls.home / "AppData" / "Roaming"))
        cls.env.update(cls.config_env)

    def ask(self, *requests):
        lines = "".join(
            json.dumps({"jsonrpc": "2.0", "id": i, "method": method, "params": params}) + "\n"
            for i, (method, params) in enumerate(requests)
        )
        proc = subprocess.run(
            self.command, input=lines, env=self.env, cwd=self.home,
            capture_output=True, text=True, encoding="utf-8", timeout=60,
        )
        self.assertEqual(proc.returncode, 0, proc.stderr)
        return [json.loads(line)["result"] for line in proc.stdout.splitlines()]

    def test_answers_and_searches_what_was_saved(self):
        search = ("tools/call", {"name": "xyz_memory_search", "arguments": {"query": "dentist"}})
        hello, listed, empty = self.ask(("initialize", {}), ("tools/list", {}), search)
        self.assertEqual(hello["serverInfo"]["name"], "xyz-memory")
        manifest = json.loads((self.ext / "manifest.json").read_text(encoding="utf-8"))
        self.assertEqual({t["name"] for t in listed["tools"]}, {t["name"] for t in manifest["tools"]})
        self.assertIn("This memory has no entries right now", empty["content"][0]["text"])

        # Saved outside the extension, found by it: both open the same default vault.
        subprocess.run(
            [*self.command[:-1], "remember", "dentist on Thursday"],
            env=self.env, cwd=self.home, capture_output=True, check=True, timeout=60,
        )
        found, = self.ask(search)
        self.assertIn("dentist on Thursday", found["content"][0]["text"])

        audit = Path(self.config_env["XYZ_MCP_AUDIT_LOG"])
        self.assertTrue((audit.parent / "owner.key").is_file(), "audit log must sit next to the default vault")
        self.assertEqual(len(audit.read_text(encoding="utf-8").splitlines()), 2)


if __name__ == "__main__":
    unittest.main(verbosity=2)
