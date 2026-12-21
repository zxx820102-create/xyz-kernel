#!/usr/bin/env python3
"""Unit and end-to-end tests for scripts/five_adversaries_check.py."""

import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from five_adversaries_check import find_external_asset_refs, run_five_adversaries

REPO_ROOT = Path(__file__).resolve().parent.parent


class TestFiveAdversariesCheck(unittest.TestCase):
    def test_find_external_asset_refs_detects_cdn_and_allows_inline(self) -> None:
        clean = '<html><head><style>body{}</style></head><body><script>console.log(1)</script></body></html>'
        self.assertEqual(find_external_asset_refs(clean), [])
        dirty = '<script src="https://cdn.example.com/app.js"></script><link href="http://fonts.example.com/a.css">'
        self.assertEqual(
            find_external_asset_refs(dirty),
            ["https://cdn.example.com/app.js", "http://fonts.example.com/a.css"],
        )

    def test_five_adversaries_end_to_end_on_built_binary(self) -> None:
        with tempfile.TemporaryDirectory(prefix="xyz-five-adv-bin-") as td:
            exe_name = "xyz-memory.exe" if os.name == "nt" else "xyz-memory"
            bin_path = Path(td) / exe_name
            build = subprocess.run(
                ["go", "build", "-o", str(bin_path), "./cmd/xyz-memory"],
                cwd=str(REPO_ROOT),
                capture_output=True,
                text=True,
                encoding="utf-8",
                errors="replace",
                timeout=120,
            )
            self.assertEqual(build.returncode, 0, f"go build failed: {build.stderr}")
            res = run_five_adversaries(bin_path)
            self.assertEqual(len(res), 5)
            for k, v in res.items():
                self.assertTrue(v.startswith("PASS"), f"{k} did not pass: {v}")


if __name__ == "__main__":
    unittest.main()
