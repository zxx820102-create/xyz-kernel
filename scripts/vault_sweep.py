#!/usr/bin/env python3
"""Vault health and cloud-sync conflict sweeper.

Python 3.9+, stdlib only. Read-only: it never moves, deletes or writes a file
in the vault, and never prints private message text. Inspects:
  1. owner.key existence, regular-file check, 32-byte length, and Unix 0600 permissions.
  2. Cloud-sync hazards inside the vault directory (iCloud .icloud placeholders,
     Syncthing .sync-conflict-*, "conflicted copy" / Finder-style " 2" copies,
     .tmp/.part partial transfers, and 0-byte volumes).
  3. Every volume xyz-memory itself reads (a file named vol-*.xyze, the same
     rule as listVaultVolumes in cmd/xyz-memory/multivol.go) via `xyz-memory verify`.
Files xyz-memory writes next to the volumes (forget-receipts.xyze,
publish.xyze) are listed as receipt_files and are not volumes: do not delete them.
"""
from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import re
import shutil
import stat
import subprocess as sp
import sys

# Same rule xyz-memory uses to list volumes (multivol.go listVaultVolumes):
# prefix "vol-", extension ".xyze". Any volume name format (vol-0001.xyze,
# vol-<UTC>-<hex>.xyze, ...) is verified; the sweeper does not guess names.
VOLUME_PREFIX = "vol-"
VOLUME_EXT = ".xyze"
# Files xyz-memory writes into the vault dir that are not volumes.
RECEIPT_FILES = ("forget-receipts.xyze", "publish.xyze")
SYNC_CONFLICT_TOKENS = (".sync-conflict-", "conflicted copy", "conflict")
# Finder / Windows style copies: "vol-0001 2.xyze", "vol-0001 (1).xyze", "x - Copy.xyze".
COPY_NAME = re.compile(r"( \d+| \(\d+\)| - copy| copy)\.xyze$")
COPY_NOTE = "name looks like a sync copy: compare it with the original before deleting anything"


def inspect_key(key_path: Path) -> list[str]:
    issues: list[str] = []
    if not key_path.exists():
        return [f"key_missing: {key_path.name}"]
    st = os.lstat(key_path)
    if not stat.S_ISREG(st.st_mode):
        issues.append("key_not_regular_file")
        return issues
    if st.st_size != 32:
        issues.append(f"key_wrong_size:{st.st_size}")
    if os.name != "nt" and (stat.S_IMODE(st.st_mode) & 0o077) != 0:
        issues.append(f"key_perm_too_open:{oct(stat.S_IMODE(st.st_mode))}")
    return issues


def scan_sync_hazards(vault_dir: Path) -> tuple[list[Path], list[dict[str, str]], list[str]]:
    volumes: list[Path] = []
    hazards: list[dict[str, str]] = []
    receipts: list[str] = []
    for entry in sorted(vault_dir.iterdir(), key=lambda p: p.name):
        name = entry.name
        low = name.lower()
        if low.endswith(".icloud"):
            hazards.append({"file": name, "kind": "icloud_evicted_placeholder"})
            continue
        if low.endswith((".tmp", ".part", ".partial")):
            hazards.append({"file": name, "kind": "partial_transfer"})
            continue
        if any(tok in low for tok in SYNC_CONFLICT_TOKENS) or COPY_NAME.search(low):
            hazards.append({"file": name, "kind": "sync_conflict_copy", "note": COPY_NOTE})
            continue
        if name in RECEIPT_FILES:
            receipts.append(name)
            continue
        if name.startswith(VOLUME_PREFIX) and name.endswith(VOLUME_EXT) and not entry.is_dir():
            if entry.is_file() and entry.stat().st_size == 0:
                hazards.append({"file": name, "kind": "zero_byte_volume"})
                continue
            volumes.append(entry)
    return volumes, hazards, receipts


def sweep_vault(exe: Path, key_path: Path, vault_dir: Path) -> dict[str, object]:
    if not exe.is_file():
        raise RuntimeError(f"xyz-memory binary not found: {exe}")
    if not vault_dir.is_dir():
        raise RuntimeError(f"vault directory not found: {vault_dir}")

    key_issues = inspect_key(key_path)
    volumes, sync_hazards, receipts = scan_sync_hazards(vault_dir)
    healthy = 0
    total_records = 0
    damaged: list[dict[str, str]] = []

    # A key the product itself would refuse (or cannot read) makes verify fail
    # for every volume; say "not verified" instead of calling healthy volumes damaged.
    verify_skipped = bool(key_issues)
    if not verify_skipped:
        for vol in volumes:
            try:
                proc = sp.run(
                    [str(exe), "verify", "--key", str(key_path), "--in", str(vol)],
                    capture_output=True,
                    text=True,
                    timeout=30,
                )
            except sp.TimeoutExpired:
                damaged.append({"file": vol.name, "kind": "verify_timeout"})
                continue
            if proc.returncode == 0 and proc.stdout.strip().isdigit():
                healthy += 1
                total_records += int(proc.stdout.strip())
            else:
                damaged.append({"file": vol.name, "kind": "verify_failed"})

    ok = not key_issues and not sync_hazards and not damaged
    return {
        "ok": ok,
        "key_issues": key_issues,
        "volumes_checked": len(volumes),
        "verify_skipped": verify_skipped,
        "healthy_volumes": healthy,
        "total_records": total_records,
        "damaged_volumes": damaged,
        "sync_hazards": sync_hazards,
        "receipt_files": receipts,
    }


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description="Sweep an XYZ encrypted vault for key, volume, and cloud-sync issues.")
    parser.add_argument("--bin", help="path to xyz-memory binary (default: xyz-memory found on PATH)")
    parser.add_argument("--key", required=True, help="path to owner.key")
    parser.add_argument("--dir", required=True, help="path to vault directory")
    parser.add_argument("--json", action="store_true", help="print JSON report")
    args = parser.parse_args(argv)

    exe_name = args.bin or shutil.which("xyz-memory")
    if not exe_name:
        print("vault_sweep: xyz-memory not found; pass --bin PATH", file=sys.stderr)
        return 2
    try:
        rep = sweep_vault(Path(exe_name).resolve(), Path(args.key).resolve(), Path(args.dir).resolve())
    except (RuntimeError, OSError, sp.TimeoutExpired) as exc:
        print(f"vault_sweep: {exc}", file=sys.stderr)
        return 2
    if args.json:
        print(json.dumps(rep, ensure_ascii=False, sort_keys=True))
    else:
        status = "PASS" if rep["ok"] else "WARN"
        print(
            f"XYZ VAULT SWEEP {status}: healthy={rep['healthy_volumes']}/{rep['volumes_checked']} "
            f"records={rep['total_records']} damaged={len(rep['damaged_volumes'])} "
            f"sync_hazards={len(rep['sync_hazards'])} key_issues={len(rep['key_issues'])}"
        )
    return 0 if rep["ok"] else 1


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
