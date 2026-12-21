#!/usr/bin/env python3
"""Check a built xyz-memory binary on a throwaway vault (a hand-run check script).

Python 3.9+, stdlib only. Runs offline in a temporary directory with made-up
data and checks four things:
  1. It opens and can make keys (--version, init-key)
  2. It imports a made-up DeepSeek export and search finds the text (import-dir, search)
  3. A wrong key cannot open the volume (verify)
  4. After forget, the record no longer shows up in search (forget --yes)

Search only runs on a terminal, so steps 2 and 4 need a pseudo-terminal
(macOS, Linux). Where there is none (Windows) those two steps are reported as
"skipped", all_passed is false and the exit code is 1: the check never says
"all passed" for something it did not look at.
"""
from __future__ import annotations

import json
import os
from pathlib import Path
import subprocess as sp
import sys
import tempfile

try:
    import pty
except ImportError:
    pty = None  # Windows fallback

SCRIPT_DIR = Path(__file__).resolve().parent
IMPORT_PY = SCRIPT_DIR / "memory" / "memory_import.py"
SENTINEL_KEEP = "TURTLE-KEEP-山谷晨光-2026"
SENTINEL_FORGET = "TURTLE-FORGET-旧伤放下-2026"


def run(cmd: list[str], stdin_bytes: bytes | None = None, expect_ok: bool = True) -> sp.CompletedProcess[bytes]:
    proc = sp.run(cmd, input=stdin_bytes, capture_output=True, timeout=30)
    if expect_ok and proc.returncode != 0:
        raise RuntimeError(f"command failed ({proc.returncode}): {' '.join(cmd)}\n{proc.stderr.decode('utf-8', 'replace')}")
    if not expect_ok and proc.returncode == 0:
        raise RuntimeError(f"expected failure but succeeded: {' '.join(cmd)}")
    return proc


def run_tty(cmd: list[str]) -> bytes:
    """Run cmd attached to a pseudo-terminal on Unix so TTY-guarded search executes."""
    if pty is None:
        raise RuntimeError("no pty on this platform: search cannot be checked")
    master, slave = pty.openpty()
    try:
        proc = sp.Popen(cmd, stdin=slave, stdout=slave, stderr=slave, close_fds=True)
        os.close(slave)
        slave = -1
        chunks = []
        while True:
            try:
                part = os.read(master, 4096)
            except OSError:
                break
            if not part:
                break
            chunks.append(part)
        rc = proc.wait(timeout=30)
        out = b"".join(chunks)
        if rc != 0:
            raise RuntimeError(f"tty command failed ({rc}): {' '.join(cmd)}\n{out.decode('utf-8', 'replace')}")
        return out
    finally:
        if slave >= 0:
            os.close(slave)
        os.close(master)


def check_four_promises(exe: Path) -> dict[str, object]:
    if not exe.is_file():
        raise RuntimeError(f"binary not found: {exe}")
    if not IMPORT_PY.is_file():
        raise RuntimeError(f"memory_import.py not found: {IMPORT_PY}")

    report: dict[str, object] = {
        "binary": exe.name,
        "promise_1_open_and_key": False,
        "promise_2_import_and_search": False,
        "promise_3_wrong_key_rejected": False,
        "promise_4_forget_clean": False,
    }

    with tempfile.TemporaryDirectory(prefix="xyz-turtle-gate-") as tmp:
        root = Path(tmp)
        key = root / "owner.key"
        wrong_key = root / "wrong.key"
        vault = root / "vault"
        vault.mkdir()

        # Promise 1: binary runs cleanly and initializes separate keys.
        ver = run([str(exe), "--version"])
        if not ver.stdout.strip():
            raise RuntimeError("--version printed empty output")
        run([str(exe), "init-key", "--key", str(key)])
        run([str(exe), "init-key", "--key", str(wrong_key)])
        report["promise_1_open_and_key"] = True

        # Promise 2: import a made-up DeepSeek export & search accurately.
        ds_file = root / "deepseek.json"
        ds_file.write_text(
            json.dumps([
                {
                    "id": "conv-ds",
                    "mapping": {
                        "n1": {
                            "parent": None,
                            "message": {"fragments": [{"type": "REQUEST", "content": SENTINEL_KEEP}]},
                        },
                        "n2": {
                            "parent": "n1",
                            "message": {"fragments": [{"type": "RESPONSE", "content": SENTINEL_FORGET}]},
                        },
                    },
                }
            ]),
            encoding="utf-8",
        )
        emitted = run([sys.executable, "-I", "-S", str(IMPORT_PY), "--source", "deepseek", "--emit", str(ds_file)])
        payload = json.loads(emitted.stdout.decode("utf-8"))
        records = payload["records"]
        if len(records) != 2:
            raise RuntimeError(f"expected 2 synthetic records, got {len(records)}")
        forget_id = next(r["id"] for r in records if SENTINEL_FORGET in r["text"])

        run([str(exe), "import-dir", "--key", str(key), "--dir", str(vault)], stdin_bytes=emitted.stdout)
        vols = sorted(vault.glob("vol-*.xyze"))
        if not vols:
            raise RuntimeError("no vol-*.xyze volume written by import-dir")

        # Non-TTY search must refuse plaintext leakage; TTY search must find the keep sentinel.
        run([str(exe), "search", "山谷晨光", "--key", str(key), "--dir", str(vault)], expect_ok=False)
        if pty is not None:
            search_keep = run_tty([str(exe), "search", "山谷晨光", "--key", str(key), "--dir", str(vault)])
            if b"TURTLE-KEEP-" not in search_keep:
                raise RuntimeError("search did not find imported keep sentinel")
        report["promise_2_import_and_search"] = True if pty is not None else "skipped"

        # Promise 3: valid key verifies count; wrong key is strictly refused.
        v_ok = run([str(exe), "verify", "--key", str(key), "--in", str(vols[0])])
        if v_ok.stdout.strip() != b"2":
            raise RuntimeError(f"expected verify count 2, got {v_ok.stdout!r}")
        run([str(exe), "verify", "--key", str(wrong_key), "--in", str(vols[0])], expect_ok=False)
        report["promise_3_wrong_key_rejected"] = True

        # Promise 4: forget removes target cleanly while preserving the other record.
        run([str(exe), "forget", forget_id, "--yes", "--key", str(key), "--dir", str(vault)])
        vols_after = sorted(vault.glob("vol-*.xyze"))
        if not vols_after:
            raise RuntimeError("vault lost remaining record after forget")
        v_after = run([str(exe), "verify", "--key", str(key), "--in", str(vols_after[0])])
        if v_after.stdout.strip() != b"1":
            raise RuntimeError(f"expected verify count 1 after forget, got {v_after.stdout!r}")
        if pty is not None:
            after_forget = run_tty([str(exe), "search", "旧伤放下", "--key", str(key), "--dir", str(vault)])
            if b"TURTLE-FORGET-" in after_forget:
                raise RuntimeError("forgotten sentinel still appeared in search")
            after_keep = run_tty([str(exe), "search", "山谷晨光", "--key", str(key), "--dir", str(vault)])
            if b"TURTLE-KEEP-" not in after_keep:
                raise RuntimeError("unforgotten sentinel disappeared after forget")
        report["promise_4_forget_clean"] = True if pty is not None else "skipped"

    steps = [v for k, v in report.items() if k.startswith("promise_")]
    report["all_passed"] = all(v is True for v in steps)
    if not report["all_passed"]:
        report["skipped_reason"] = "no pseudo-terminal on this platform (Windows): search was not checked"
    return report


def main(argv: list[str]) -> int:
    if len(argv) != 2:
        print("usage: release_turtle_check.py <path-to-xyz-memory-binary>", file=sys.stderr)
        return 2
    try:
        rep = check_four_promises(Path(argv[1]).resolve())
    except Exception as exc:
        print(json.dumps({"all_passed": False, "error": str(exc)}, ensure_ascii=False), file=sys.stderr)
        return 1
    print(json.dumps(rep, ensure_ascii=False, sort_keys=True))
    return 0 if rep["all_passed"] else 1


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
