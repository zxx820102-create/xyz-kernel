#!/usr/bin/env python3
"""Portable Encrypted Vault Suitcase (Python 3.9+, stdlib only).

Meshes all three core gears into one verify-gated portability workflow:
  1. Privacy separation: NEVER packs owner.key inside the suitcase ZIP (and
     refuses to unpack any suitcase that contains a .key file).
  2. Sweep & integrity: verifies every vol-*.xyze with `xyz-memory verify` and
     rejects cloud-sync conflict/placeholder hazards before packing.
  3. 10-second new-machine restore: unpacks verified volumes into a clean target
     vault directory and re-verifies every volume against SHA-256 + owner.key.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import stat
import subprocess as sp
import sys
import zipfile

CANONICAL_VOL = re.compile(r"^vol-\d{4,}\.xyze$")
FIXED_TIME = (2026, 1, 1, 0, 0, 0)
MANIFEST_NAME = "SUITCASE-MANIFEST.json"
SCHEMA = "xyz.suitcase.v1"


def sha256_bytes(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def verify_vol(exe: Path, key: Path, vol: Path) -> int:
    proc = sp.run(
        [str(exe), "verify", "--key", str(key), "--in", str(vol)],
        capture_output=True,
        text=True,
        timeout=30,
    )
    if proc.returncode != 0 or not proc.stdout.strip().isdigit():
        raise RuntimeError(f"verify failed for {vol.name}")
    return int(proc.stdout.strip())


def pack_suitcase(exe: Path, key: Path, vault_dir: Path, out_zip: Path) -> dict[str, object]:
    if not exe.is_file() or not key.is_file() or not vault_dir.is_dir():
        raise RuntimeError("missing binary, key, or vault directory")

    volumes: list[Path] = []
    for entry in sorted(vault_dir.iterdir(), key=lambda p: p.name):
        low = entry.name.lower()
        if low.endswith((".icloud", ".tmp", ".part")) or ".sync-conflict-" in low or "conflicted copy" in low:
            raise RuntimeError(f"cloud-sync hazard present in vault: {entry.name}")
        if low.endswith(".xyze"):
            if not CANONICAL_VOL.match(entry.name) or entry.stat().st_size == 0:
                raise RuntimeError(f"non-canonical or empty volume: {entry.name}")
            volumes.append(entry)

    if not volumes:
        raise RuntimeError("no vol-*.xyze volumes found to pack")

    manifest_vols = []
    total_records = 0
    with zipfile.ZipFile(out_zip, "w", compression=zipfile.ZIP_DEFLATED) as zf:
        for vol in volumes:
            count = verify_vol(exe, key, vol)
            raw = vol.read_bytes()
            digest = sha256_bytes(raw)
            info = zipfile.ZipInfo(f"vault/{vol.name}", date_time=FIXED_TIME)
            info.compress_type = zipfile.ZIP_DEFLATED
            info.external_attr = ((stat.S_IFREG | 0o600) & 0xFFFF) << 16
            zf.writestr(info, raw)
            manifest_vols.append({"name": vol.name, "sha256": digest, "bytes": len(raw), "records": count})
            total_records += count

        manifest = {
            "schema": SCHEMA,
            "key_included": False,
            "total_volumes": len(manifest_vols),
            "total_records": total_records,
            "volumes": manifest_vols,
        }
        m_bytes = json.dumps(manifest, ensure_ascii=False, indent=2, sort_keys=True).encode("utf-8") + b"\n"
        minfo = zipfile.ZipInfo(MANIFEST_NAME, date_time=FIXED_TIME)
        minfo.compress_type = zipfile.ZIP_DEFLATED
        minfo.external_attr = ((stat.S_IFREG | 0o644) & 0xFFFF) << 16
        zf.writestr(minfo, m_bytes)

    return manifest


def unpack_suitcase(exe: Path, key: Path, in_zip: Path, dest_dir: Path) -> dict[str, object]:
    if not exe.is_file() or not key.is_file() or not in_zip.is_file():
        raise RuntimeError("missing binary, key, or suitcase zip")
    dest_dir.mkdir(parents=True, exist_ok=True)
    if any(dest_dir.glob("vol-*.xyze")):
        raise RuntimeError("destination vault directory is not empty; refusing to overwrite")

    with zipfile.ZipFile(in_zip, "r") as zf:
        names = zf.namelist()
        for name in names:
            if name.startswith("/") or ".." in Path(name).parts or "\\" in name:
                raise RuntimeError(f"unsafe zip member path: {name}")
            if name.lower().endswith(".key") or Path(name).name.lower() == "owner.key":
                raise RuntimeError("refusing suitcase that embeds a raw key file")
        if MANIFEST_NAME not in names:
            raise RuntimeError("missing SUITCASE-MANIFEST.json")
        manifest = json.loads(zf.read(MANIFEST_NAME).decode("utf-8"))
        if manifest.get("schema") != SCHEMA or manifest.get("key_included") is not False:
            raise RuntimeError("unsupported or unsafe suitcase manifest")

        verified_records = 0
        for item in manifest["volumes"]:
            vname = item["name"]
            if not CANONICAL_VOL.match(vname):
                raise RuntimeError(f"invalid volume name in manifest: {vname}")
            raw = zf.read(f"vault/{vname}")
            if sha256_bytes(raw) != item["sha256"]:
                raise RuntimeError(f"sha256 mismatch for {vname}")
            out_vol = dest_dir / vname
            out_vol.write_bytes(raw)
            if os.name != "nt":
                os.chmod(out_vol, 0o600)
            cnt = verify_vol(exe, key, out_vol)
            if cnt != item["records"]:
                raise RuntimeError(f"record count mismatch for {vname}: {cnt} != {item['records']}")
            verified_records += cnt

    return {
        "restored_volumes": len(manifest["volumes"]),
        "verified_records": verified_records,
        "key_kept_separate": True,
    }


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description="Pack or restore a portable encrypted XYZ vault suitcase.")
    sub = parser.add_subparsers(dest="cmd", required=True)

    p_pack = sub.add_parser("pack")
    p_pack.add_argument("--bin", required=True)
    p_pack.add_argument("--key", required=True)
    p_pack.add_argument("--dir", required=True)
    p_pack.add_argument("--out", required=True)

    p_unpack = sub.add_parser("unpack")
    p_unpack.add_argument("--bin", required=True)
    p_unpack.add_argument("--key", required=True)
    p_unpack.add_argument("--in", dest="inp", required=True)
    p_unpack.add_argument("--dir", required=True)

    args = parser.parse_args(argv)
    if args.cmd == "pack":
        rep = pack_suitcase(Path(args.bin).resolve(), Path(args.key).resolve(), Path(args.dir).resolve(), Path(args.out).resolve())
    else:
        rep = unpack_suitcase(Path(args.bin).resolve(), Path(args.key).resolve(), Path(args.inp).resolve(), Path(args.dir).resolve())
    print(json.dumps(rep, ensure_ascii=False, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
