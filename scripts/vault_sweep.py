#!/usr/bin/env python3
"""Vault Health & Cloud-Sync Conflict Sweeper (Trials #50 & #36).

Python 3.9+, stdlib only, zero external dependencies. Never prints private
message text. Inspects:
  1. owner.key existence, regular-file check, 32-byte length, and Unix 0600 permissions.
  2. Cloud-sync hazards inside the vault directory (iCloud .icloud placeholders,
     Syncthing .sync-conflict-*, conflicted copy / numbered duplicate .xyze files,
     .tmp/.part partial transfers, and 0-byte .xyze files).
  3. Every vol-*.xyze volume via `xyz-memory verify` so a single damaged volume
     is pinpointed without guessing.
"""
from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import re
import stat
import subprocess as sp
import sys

CANONICAL_VOL = re.compile(r"^vol-\d{4,}\.xyze$")
SYNC_CONFLICT_TOKENS = (".sync-conflict-", "conflicted copy", "conflict")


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


def scan_sync_hazards(vault_dir: Path) -> tuple[list[Path], list[dict[str, str]]]:
    volumes: list[Path] = []
    hazards: list[dict[str, str]] = []
    for entry in sorted(vault_dir.iterdir(), key=lambda p: p.name):
        name = entry.name
        low = name.lower()
        if low.endswith(".icloud"):
            hazards.append({"file": name, "kind": "icloud_evicted_placeholder"})
            continue
        if low.endswith((".tmp", ".part", ".partial")):
            hazards.append({"file": name, "kind": "partial_transfer"})
            continue
        if any(tok in low for tok in SYNC_CONFLICT_TOKENS):
            hazards.append({"file": name, "kind": "sync_conflict_copy"})
            continue
        if low.endswith(".xyze"):
            if entry.is_file() and entry.stat().st_size == 0:
                hazards.append({"file": name, "kind": "zero_byte_volume"})
                continue
            if not CANONICAL_VOL.match(name):
                hazards.append({"file": name, "kind": "non_canonical_or_duplicate_volume"})
                continue
            volumes.append(entry)
    return volumes, hazards


def sweep_vault(exe: Path, key_path: Path, vault_dir: Path) -> dict[str, object]:
    if not exe.is_file():
        raise RuntimeError(f"xyz-memory binary not found: {exe}")
    if not vault_dir.is_dir():
        raise RuntimeError(f"vault directory not found: {vault_dir}")

    key_issues = inspect_key(key_path)
    volumes, sync_hazards = scan_sync_hazards(vault_dir)
    healthy = 0
    total_records = 0
    damaged: list[dict[str, str]] = []

    if not any(i.startswith(("key_missing", "key_not_regular_file", "key_wrong_size")) for i in key_issues):
        for vol in volumes:
            proc = sp.run(
                [str(exe), "verify", "--key", str(key_path), "--in", str(vol)],
                capture_output=True,
                text=True,
                timeout=30,
            )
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
        "healthy_volumes": healthy,
        "total_records": total_records,
        "damaged_volumes": damaged,
        "sync_hazards": sync_hazards,
    }


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description="Sweep an XYZ encrypted vault for key, volume, and cloud-sync issues.")
    parser.add_argument("--bin", required=True, help="path to xyz-memory binary")
    parser.add_argument("--key", required=True, help="path to owner.key")
    parser.add_argument("--dir", required=True, help="path to vault directory")
    parser.add_argument("--json", action="store_true", help="print JSON report")
    args = parser.parse_args(argv)

    rep = sweep_vault(Path(args.bin).resolve(), Path(args.key).resolve(), Path(args.dir).resolve())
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
