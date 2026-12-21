#!/usr/bin/env python3
"""Key-free, verify-gated two-way folder sync for immutable .xyze vault volumes.

Allows ordinary people to sync encrypted .xyze volumes across devices using any
folder they already trust (iCloud Drive, OneDrive, Dropbox, Syncthing, USB drive)
without ever uploading their owner.key or risking overwrite corruption:
  - NEVER copies owner.key or any .key file into the sync folder (and warns if one exists there).
  - Ignores cloud-sync conflict copies (e.g. "conflicted copy", " (1).xyze").
  - Runs `xyz-memory verify --key <key> --in <vol>` BEFORE pulling any remote volume
    into the local vault or pushing any local volume out.
  - Copies atomically via temp file + os.replace with 0600 permissions on Unix.
  - Defaults to dry-run preview; pass --apply to perform the sync.

Pure Python standard library; cross-platform (macOS / Linux / Windows).
"""

from __future__ import annotations

import argparse
import hashlib
import os
import re
import shutil
import subprocess
import sys
from pathlib import Path

CONFLICT_RE = re.compile(r"(conflict|\(\d+\)|\.sync-conflict-)", re.IGNORECASE)


def sha256_file(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(65536), b""):
            h.update(chunk)
    return h.hexdigest()


def is_valid_volume_name(name: str) -> bool:
    """Match multivol.go listVaultVolumes: vol-*.xyze only, excluding cloud conflict copies."""
    if not (name.startswith("vol-") and name.endswith(".xyze")):
        return False
    if CONFLICT_RE.search(name):
        return False
    return True


def find_leaked_keys(sync_dir: Path) -> list[str]:
    if not sync_dir.is_dir():
        return []
    leaks = []
    for p in sync_dir.iterdir():
        if p.is_file() and (p.name == "owner.key" or p.name.endswith(".key")):
            leaks.append(p.name)
    return sorted(leaks)


def verify_volume(binary: Path, key_path: Path, vol_path: Path) -> bool:
    res = subprocess.run(
        [str(binary), "verify", "--key", str(key_path), "--in", str(vol_path)],
        capture_output=True,
        text=True,
        timeout=15,
    )
    return res.returncode == 0


def atomic_copy_volume(src: Path, dst: Path) -> None:
    tmp = dst.parent / f".{dst.name}.sync.tmp"
    shutil.copyfile(src, tmp)
    if os.name != "nt":
        os.chmod(tmp, 0o600)
    os.replace(tmp, dst)


def sync_vault_folders(
    binary: Path,
    key_path: Path,
    local_dir: Path,
    sync_dir: Path,
    apply: bool = False,
) -> dict[str, list[str]]:
    if not binary.is_file():
        raise FileNotFoundError(f"xyz-memory binary not found: {binary}")
    if not key_path.is_file():
        raise FileNotFoundError(f"key file not found: {key_path}")
    local_dir.mkdir(parents=True, exist_ok=True)
    sync_dir.mkdir(parents=True, exist_ok=True)

    leaked = find_leaked_keys(sync_dir)
    if leaked:
        raise RuntimeError(
            f"REFUSED: key file(s) detected inside sync folder ({', '.join(leaked)}). "
            "Move keys out of cloud/shared folders first."
        )

    report: dict[str, list[str]] = {
        "pushed": [],
        "pulled": [],
        "already_synced": [],
        "rejected": [],
        "skipped_conflicts": [],
        "skipped_receipts": [],
    }

    local_vols: dict[str, Path] = {}
    for p in sorted(local_dir.iterdir()):
        if not p.is_file():
            continue
        if p.name == "forget-receipts.xyze":
            report["skipped_receipts"].append(f"local:{p.name}")
            continue
        if p.name.endswith(".xyze") and not is_valid_volume_name(p.name):
            report["skipped_conflicts"].append(f"local:{p.name}")
            continue
        if is_valid_volume_name(p.name):
            local_vols[p.name] = p

    remote_vols: dict[str, Path] = {}
    for p in sorted(sync_dir.iterdir()):
        if not p.is_file():
            continue
        if p.name == "forget-receipts.xyze":
            report["skipped_receipts"].append(f"sync:{p.name}")
            continue
        if p.name.endswith(".xyze") and not is_valid_volume_name(p.name):
            report["skipped_conflicts"].append(f"sync:{p.name}")
            continue
        if is_valid_volume_name(p.name):
            remote_vols[p.name] = p

    # Plan & verify ALL candidate copies first (R22: fail-closed, touch nothing if any volume fails).
    planned_pushes: list[tuple[str, Path]] = []
    planned_pulls: list[tuple[str, Path]] = []

    for name, src in local_vols.items():
        if name in remote_vols:
            if sha256_file(src) == sha256_file(remote_vols[name]):
                report["already_synced"].append(name)
            else:
                report["rejected"].append(f"hash-mismatch:{name}")
            continue
        if not verify_volume(binary, key_path, src):
            report["rejected"].append(f"local-verify-failed:{name}")
            continue
        planned_pushes.append((name, src))

    for name, src in remote_vols.items():
        if name in local_vols:
            continue
        if not verify_volume(binary, key_path, src):
            report["rejected"].append(f"remote-verify-failed:{name}")
            continue
        planned_pulls.append((name, src))

    # Only mutate disk when zero rejections occurred (all-or-nothing R22 guarantee).
    if not report["rejected"]:
        for name, src in planned_pushes:
            if apply:
                atomic_copy_volume(src, sync_dir / name)
            report["pushed"].append(name)
        for name, src in planned_pulls:
            if apply:
                atomic_copy_volume(src, local_dir / name)
            report["pulled"].append(name)

    return report


def main(argv: list[str]) -> int:
    ap = argparse.ArgumentParser(description="Key-free, verify-gated two-way .xyze folder sync")
    ap.add_argument("--binary", required=True, type=Path, help="Path to xyz-memory binary")
    ap.add_argument("--key", required=True, type=Path, help="Path to local owner.key (never copied)")
    ap.add_argument("--local-dir", required=True, type=Path, help="Local encrypted vault directory")
    ap.add_argument("--sync-dir", required=True, type=Path, help="Shared cloud/USB folder for .xyze copies")
    ap.add_argument("--apply", action="store_true", help="Actually copy verified volumes (default: dry-run)")
    args = ap.parse_args(argv)

    rep = sync_vault_folders(args.binary, args.key, args.local_dir, args.sync_dir, apply=args.apply)
    mode = "APPLIED" if args.apply else "DRY-RUN"
    print(
        f"VAULT_SYNC [{mode}]: pushed={len(rep['pushed'])} pulled={len(rep['pulled'])} "
        f"synced={len(rep['already_synced'])} rejected={len(rep['rejected'])} "
        f"skipped_conflicts={len(rep['skipped_conflicts'])}"
    )
    return 0 if not rep["rejected"] else 1


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
