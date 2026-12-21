#!/usr/bin/env python3
"""Safe, verify-gated Encrypted Vault Compactor (Python 3.9+, stdlib only).

Merges fragmented vol-*.xyze volumes into one deduplicated vol-0001.xyze using
only `xyz-memory merge` and `xyz-memory verify`. Never prints private text and
never deletes original volumes: on --apply, old volumes are moved to
--archive-dir only after the compacted volume passes `verify`.
"""
from __future__ import annotations

import argparse
import json
from pathlib import Path
import re
import shutil
import subprocess as sp
import sys
import tempfile

CANONICAL_VOL = re.compile(r"^vol-\d{4,}\.xyze$")


def verify_volume(exe: Path, key: Path, vol: Path) -> int:
    proc = sp.run(
        [str(exe), "verify", "--key", str(key), "--in", str(vol)],
        capture_output=True,
        text=True,
        timeout=30,
    )
    if proc.returncode != 0 or not proc.stdout.strip().isdigit():
        raise RuntimeError(f"verify failed for {vol.name}")
    return int(proc.stdout.strip())


def list_volumes(vault_dir: Path) -> list[Path]:
    return sorted(
        (p for p in vault_dir.iterdir() if p.is_file() and CANONICAL_VOL.match(p.name)),
        key=lambda p: p.name,
    )


def compact_vault(
    exe: Path,
    key: Path,
    vault_dir: Path,
    archive_dir: Path | None = None,
    apply: bool = False,
) -> dict[str, object]:
    if not exe.is_file():
        raise RuntimeError(f"xyz-memory binary not found: {exe}")
    if not key.is_file():
        raise RuntimeError(f"key file not found: {key}")
    if not vault_dir.is_dir():
        raise RuntimeError(f"vault directory not found: {vault_dir}")

    vols = list_volumes(vault_dir)
    if len(vols) < 2:
        total = verify_volume(exe, key, vols[0]) if vols else 0
        return {
            "applied": False,
            "volumes_before": len(vols),
            "volumes_after": len(vols),
            "records_before": total,
            "records_after": total,
            "deduped": 0,
            "note": "already compact (fewer than 2 volumes)",
        }

    records_before = sum(verify_volume(exe, key, v) for v in vols)

    with tempfile.TemporaryDirectory(prefix="xyz-compact-") as tmp:
        stage = Path(tmp)
        cur = vols[0]
        for idx, nxt in enumerate(vols[1:], start=1):
            merged = stage / f"merged-{idx:04d}.xyze"
            proc = sp.run(
                [str(exe), "merge", "--key", str(key), "--in", str(cur), "--with", str(nxt), "--out", str(merged)],
                capture_output=True,
                text=True,
                timeout=60,
            )
            if proc.returncode != 0:
                raise RuntimeError(f"merge failed on {nxt.name}")
            cur = merged

        records_after = verify_volume(exe, key, cur)
        if records_after <= 0 or records_after > records_before:
            raise RuntimeError(f"unexpected record count after merge: {records_after} vs {records_before}")

        if apply:
            if archive_dir is None:
                raise RuntimeError("--archive-dir is required when --apply is set")
            archive_dir.mkdir(parents=True, exist_ok=True)
            staged_target = vault_dir / ".vol-0001.compacting.xyze"
            shutil.copy2(cur, staged_target)
            if verify_volume(exe, key, staged_target) != records_after:
                raise RuntimeError("post-copy verify mismatch; aborting swap")
            for v in vols:
                dest = archive_dir / v.name
                if dest.exists():
                    raise RuntimeError(f"archive destination already exists: {dest}")
                shutil.move(str(v), str(dest))
            staged_target.replace(vault_dir / "vol-0001.xyze")

    return {
        "applied": apply,
        "volumes_before": len(vols),
        "volumes_after": 1 if apply else len(vols),
        "projected_volumes_after": 1,
        "records_before": records_before,
        "records_after": records_after,
        "deduped": records_before - records_after,
    }


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description="Safely compact fragmented vol-*.xyze volumes.")
    parser.add_argument("--bin", required=True, help="path to xyz-memory binary")
    parser.add_argument("--key", required=True, help="path to owner.key")
    parser.add_argument("--dir", required=True, help="path to vault directory")
    parser.add_argument("--archive-dir", help="directory to move old volumes into when --apply is set")
    parser.add_argument("--apply", action="store_true", help="perform swap (default is dry-run)")
    args = parser.parse_args(argv)

    rep = compact_vault(
        Path(args.bin).resolve(),
        Path(args.key).resolve(),
        Path(args.dir).resolve(),
        Path(args.archive_dir).resolve() if args.archive_dir else None,
        apply=args.apply,
    )
    print(json.dumps(rep, ensure_ascii=False, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
