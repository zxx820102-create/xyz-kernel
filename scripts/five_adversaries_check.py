#!/usr/bin/env python3
"""Five-Adversaries automated stress verifier for xyz-memory.

Tests a real compiled xyz-memory binary against the 5 real-world failure
scenarios that matter most to ordinary people:
  1. Total offline blackout (zero external CDN/script/font dependencies)
  2. Lost computer (2-of-3 GF(256) recovery with share #2 missing + corrupt reject)
  3. Switching AI providers (portable MCP config + clean handoff excerpt)
  4. Zero-code first-time relative (200 Studio UI, 401 unauth guard, no panic on bad CLI)
  5. Silent 1-bit tamper on disk (.xyze volume bit-flip must fail-closed on verify)

Pure Python standard library; cross-platform (macOS / Linux / Windows).
"""

from __future__ import annotations

import base64
import json
import os
import re
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path


def pick_free_port() -> int:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as s:
        s.bind(("127.0.0.1", 0))
        return int(s.getsockname()[1])


def find_external_asset_refs(html: str) -> list[str]:
    """Return any external http(s) script/stylesheet/img src/href in HTML."""
    pattern = re.compile(
        r"""<(?:script|link|img)\b[^>]*(?:src|href)=["'](https?://[^"']+)["']""",
        re.IGNORECASE,
    )
    return pattern.findall(html)


def run_five_adversaries(binary: Path) -> dict[str, str]:
    binary = binary.resolve()
    if not binary.is_file():
        raise FileNotFoundError(f"xyz-memory binary not found: {binary}")

    results: dict[str, str] = {}
    with tempfile.TemporaryDirectory(prefix="xyz-five-adv-") as td:
        env = os.environ.copy()
        env["HOME"] = td
        env["USERPROFILE"] = td
        env["XDG_CONFIG_HOME"] = os.path.join(td, "xdg-config")
        env["XDG_DATA_HOME"] = os.path.join(td, "xdg-data")
        env["AppData"] = os.path.join(td, "AppData")
        for proxy_var in ("HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"):
            env.pop(proxy_var, None)
        env["NO_PROXY"] = "*"

        port = pick_free_port()
        proc = subprocess.Popen(
            [str(binary), "start", "--no-open", "--port", str(port)],
            env=env,
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
            text=True,
            encoding="utf-8",
            errors="replace",
        )
        try:
            tok = None
            deadline = time.time() + 12.0
            while time.time() < deadline:
                line = proc.stdout.readline() if proc.stdout else ""
                if not line:
                    if proc.poll() is not None:
                        break
                    time.sleep(0.05)
                    continue
                m = re.search(r"token=([0-9a-f]+)", line)
                if m:
                    tok = m.group(1)
                    break
            if not tok:
                raise RuntimeError("failed to start Studio and obtain loopback token")

            base = f"http://127.0.0.1:{port}"

            def req(method: str, path: str, body: dict | None = None, auth: bool = True) -> tuple[int, str]:
                data = json.dumps(body).encode("utf-8") if body is not None else None
                headers: dict[str, str] = {}
                if auth:
                    headers["X-XYZ-Memory-Token"] = tok
                if data is not None:
                    headers["Content-Type"] = "application/json"
                    headers["Origin"] = base
                r = urllib.request.Request(base + path, data=data, headers=headers, method=method)
                try:
                    with urllib.request.urlopen(r, timeout=8) as resp:
                        return resp.status, resp.read().decode("utf-8", errors="replace")
                except urllib.error.HTTPError as e:
                    return e.code, e.read().decode("utf-8", errors="replace")

            # Adversary 1: Total offline blackout
            code, html = req("GET", "/")
            if code != 200 or not html:
                raise AssertionError(f"Adversary 1 failed: GET / returned {code}")
            ext = find_external_asset_refs(html)
            if ext:
                raise AssertionError(f"Adversary 1 failed: external asset refs found: {ext}")

            note = "离线也能安心记住：我走过的弯路可以照亮别人。"
            b64 = base64.b64encode(note.encode("utf-8")).decode("ascii")
            code, raw_imp = req("POST", "/api/import", {"source": "text", "filename": "offline.md", "content_b64": b64})
            imp = json.loads(raw_imp)
            if code != 200 or imp.get("added", 0) != 1:
                raise AssertionError(f"Adversary 1 failed: offline import returned {code} {raw_imp}")

            q = urllib.parse.quote("照亮别人")
            code, raw_sr = req("GET", f"/api/search?q={q}")
            sr = json.loads(raw_sr)
            matches = sr.get("matches", [])
            if code != 200 or len(matches) < 1:
                raise AssertionError(f"Adversary 1 failed: offline search returned {code} {raw_sr}")
            rec_id = matches[0]["id"]
            results["1_offline"] = "PASS (0 external assets, local import+search OK)"

            # Adversary 2: Lost computer (2-of-3 recovery with share #2 lost)
            code, raw_split = req("POST", "/api/key/split")
            sp = json.loads(raw_split)
            shares = sp.get("shares", [])
            if code != 200 or len(shares) != 3:
                raise AssertionError(f"Adversary 2 failed: key/split returned {code} {raw_split}")
            code, raw_rec = req("POST", "/api/key/verify-recovery", {"share_a": shares[0], "share_b": shares[2]})
            if code != 200 or not json.loads(raw_rec).get("matched"):
                raise AssertionError(f"Adversary 2 failed: 2-of-3 recovery (1+3) failed: {code} {raw_rec}")
            bad_share = shares[2][:-1] + ("0" if shares[2][-1] != "0" else "1")
            code_bad, raw_bad = req("POST", "/api/key/verify-recovery", {"share_a": shares[0], "share_b": bad_share})
            if code_bad == 200 and json.loads(raw_bad).get("matched"):
                raise AssertionError("Adversary 2 failed: corrupted share unexpectedly matched")
            results["2_lost_computer"] = "PASS (2-of-3 share 1+3 recovered, corrupt rejected)"

            # Adversary 3: Switching AI provider (portable MCP config + clean handoff excerpt)
            code, raw_mcp = req("GET", "/api/mcp-config")
            mcp = json.loads(raw_mcp)
            srv = mcp.get("mcpServers", {}).get("xyz-memory", {})
            if code != 200 or not srv.get("command") or "mcp" not in srv.get("args", []):
                raise AssertionError(f"Adversary 3 failed: invalid MCP config {code} {raw_mcp}")
            code, excerpt = req("POST", "/api/excerpt", {"ids": [rec_id]})
            if code != 200 or "照亮别人" not in excerpt:
                raise AssertionError(f"Adversary 3 failed: excerpt export failed {code}")
            results["3_ai_switch"] = "PASS (MCP config + portable handoff excerpt OK)"

            # Adversary 4: Zero-code first-time relative (auth guard + friendly bad-flag handling)
            code_unauth, _ = req("GET", "/api/search?q=test", auth=False)
            if code_unauth != 401:
                raise AssertionError(f"Adversary 4 failed: unauthenticated search returned {code_unauth}, want 401")
            bad_cli = subprocess.run(
                [str(binary), "--not-a-real-flag"],
                env=env,
                capture_output=True,
                text=True,
                encoding="utf-8",
                errors="replace",
                timeout=8,
            )
            combined = bad_cli.stdout + bad_cli.stderr
            if bad_cli.returncode == 0 or "panic:" in combined.lower():
                raise AssertionError(f"Adversary 4 failed: bad CLI exited {bad_cli.returncode}: {combined}")
            results["4_first_time_user"] = "PASS (401 unauth guard + panic-free friendly CLI error)"

            # Stop Studio cleanly before tampering with disk volume
            proc.terminate()
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait(timeout=5)

            # Adversary 5: Silent 1-bit tamper on .xyze volume must fail closed on verify
            key_files = list(Path(td).rglob("owner.key"))
            vol_files = list(Path(td).rglob("*.xyze"))
            if not key_files or not vol_files:
                raise AssertionError(f"Adversary 5 failed: missing key ({key_files}) or volume ({vol_files})")
            key_path, vol_path = key_files[0], vol_files[0]

            ok_verify = subprocess.run(
                [str(binary), "verify", "--key", str(key_path), "--in", str(vol_path)],
                env=env,
                capture_output=True,
                text=True,
                encoding="utf-8",
                errors="replace",
                timeout=8,
            )
            if ok_verify.returncode != 0:
                raise AssertionError(f"Adversary 5 failed: clean volume failed verify: {ok_verify.stdout} {ok_verify.stderr}")

            raw = bytearray(vol_path.read_bytes())
            raw[-5] ^= 0x01
            vol_path.write_bytes(bytes(raw))

            bad_verify = subprocess.run(
                [str(binary), "verify", "--key", str(key_path), "--in", str(vol_path)],
                env=env,
                capture_output=True,
                text=True,
                encoding="utf-8",
                errors="replace",
                timeout=8,
            )
            if bad_verify.returncode == 0:
                raise AssertionError("Adversary 5 failed: 1-bit tampered .xyze volume passed verify!")
            results["5_one_bit_tamper"] = "PASS (clean verify OK, 1-bit flip rejected fail-closed)"
            return results
        finally:
            if proc.poll() is None:
                proc.terminate()
                try:
                    proc.wait(timeout=3)
                except subprocess.TimeoutExpired:
                    proc.kill()
                    proc.wait(timeout=3)
            if proc.stdout:
                proc.stdout.close()


def main(argv: list[str]) -> int:
    if len(argv) != 2:
        print("usage: five_adversaries_check.py <path-to-xyz-memory-binary>", file=sys.stderr)
        return 2
    res = run_five_adversaries(Path(argv[1]))
    for k, v in res.items():
        print(f"  [OK] {k}: {v}")
    print("FIVE_ADVERSARIES_PASS: 5/5 real-world failure shields verified")
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
