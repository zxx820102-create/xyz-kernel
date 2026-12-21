#!/usr/bin/env python3
"""Key-free, verify-gated two-way folder sync for .xyze vault volumes (CLI script for terminal users; no GUI yet).

Syncs encrypted vol-*.xyze volumes across devices using a shared folder (iCloud Drive,
OneDrive, Dropbox, Syncthing, USB drive) without copying owner.key:
  - REFUSES to run if owner.key or any *.key file exists anywhere under the sync folder.
  - Ignores cloud-sync conflict copies (e.g. "conflicted copy", " (1).xyze") and skips
    forget-receipts.xyze on both sides; warns about undownloaded .icloud placeholders.
  - Note: forget currently does not propagate across devices. A local state file
    (.xyz-sync-state.json, stored only in local_dir) prevents re-pulling a volume that
    was deleted locally (e.g. via forget) while reporting it clearly.
  - Verify phase is all-or-nothing: remote volumes are copied to a local 0600 temp file
    before running `xyz-memory verify` (so 0644 cloud/USB permissions work cleanly). If any
    volume fails verification, neither side is mutated.
  - Same-name hash mismatches leave both sides of that volume untouched and report the
    conflict, while still syncing other clean verified volumes.
  - Copy-phase errors clean up any .sync.tmp file and report cleanly without tracebacks.
  - Defaults to dry-run preview; pass --apply to perform the sync.

Pure Python standard library; cross-platform (macOS / Linux / Windows).
"""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
from pathlib import Path

CONFLICT_RE = re.compile(r"(conflict|\(\d+\)|\.sync-conflict-)", re.IGNORECASE)
STATE_FILENAME = ".xyz-sync-state.json"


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
    for p in sync_dir.rglob("*"):
        if p.is_file() and (p.name == "owner.key" or p.name.lower().endswith(".key")):
            leaks.append(str(p.relative_to(sync_dir)))
    return sorted(leaks)


def verify_volume(binary: Path, key_path: Path, vol_path: Path, timeout_sec: int = 60) -> bool:
    try:
        res = subprocess.run(
            [str(binary), "verify", "--key", str(key_path), "--in", str(vol_path)],
            capture_output=True,
            text=True,
            encoding="utf-8",
            errors="replace",
            timeout=timeout_sec,
        )
        return res.returncode == 0
    except (subprocess.TimeoutExpired, OSError):
        return False


def load_sync_state(local_dir: Path) -> dict[str, str]:
    state_path = local_dir / STATE_FILENAME
    if not state_path.is_file():
        return {}
    try:
        data = json.loads(state_path.read_text(encoding="utf-8"))
        if isinstance(data, dict):
            return {str(k): str(v) for k, v in data.items()}
    except (OSError, json.JSONDecodeError):
        pass
    return {}


def save_sync_state(local_dir: Path, state: dict[str, str]) -> None:
    state_path = local_dir / STATE_FILENAME
    tmp = local_dir / f".{STATE_FILENAME}.tmp"
    try:
        tmp.write_text(json.dumps(state, indent=2, sort_keys=True), encoding="utf-8")
        if os.name != "nt":
            os.chmod(tmp, 0o600)
        os.replace(tmp, state_path)
    except OSError:
        try:
            tmp.unlink(missing_ok=True)
        except OSError:
            pass


def atomic_copy_volume(src: Path, dst: Path) -> None:
    tmp = dst.parent / f".{dst.name}.sync.tmp"
    try:
        shutil.copyfile(src, tmp)
        if os.name != "nt":
            os.chmod(tmp, 0o600)
        os.replace(tmp, dst)
    except BaseException:
        try:
            tmp.unlink(missing_ok=True)
        except OSError:
            pass
        raise


def stage_remote_for_verify(src: Path, local_dir: Path, name: str) -> Path:
    stage_dir = local_dir / ".xyz-sync-stage"
    stage_dir.mkdir(parents=True, exist_ok=True)
    if os.name != "nt":
        os.chmod(stage_dir, 0o700)
    tmp = stage_dir / name
    shutil.copyfile(src, tmp)
    if os.name != "nt":
        os.chmod(tmp, 0o600)
    return tmp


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
        "conflicts": [],
        "rejected": [],
        "local_deleted_remote_kept": [],
        "copy_errors": [],
        "skipped_conflicts": [],
        "skipped_receipts": [],
        "icloud_placeholders": [],
    }

    local_vols: dict[str, Path] = {}
    has_local_receipt = False
    for p in sorted(local_dir.iterdir()):
        if not p.is_file():
            continue
        if p.name in ("forget-receipts.xyze", "forget-receipts.jsonl"):
            has_local_receipt = True
            report["skipped_receipts"].append(f"local:{p.name}")
            continue
        if p.name.endswith(".xyze") and not is_valid_volume_name(p.name):
            report["skipped_conflicts"].append(f"local:{p.name}")
            continue
        if is_valid_volume_name(p.name):
            local_vols[p.name] = p

    remote_vols: dict[str, Path] = {}
    for p in sorted(sync_dir.iterdir()):
        if p.is_file() and p.name.startswith(".vol-") and p.name.endswith(".xyze.icloud"):
            report["icloud_placeholders"].append(p.name)
            continue
        if not p.is_file():
            continue
        if p.name in ("forget-receipts.xyze", "forget-receipts.jsonl"):
            report["skipped_receipts"].append(f"sync:{p.name}")
            continue
        if p.name.endswith(".xyze") and not is_valid_volume_name(p.name):
            report["skipped_conflicts"].append(f"sync:{p.name}")
            continue
        if is_valid_volume_name(p.name):
            remote_vols[p.name] = p

    prev_state = load_sync_state(local_dir)
    new_state = dict(prev_state)

    # Verify phase (all-or-nothing: corrupt volumes abort all writes; same-name conflicts
    # keep both sides of that volume untouched while letting clean volumes proceed).
    planned_pushes: list[tuple[str, Path, str]] = []
    staged_pulls: list[tuple[str, Path, str]] = []

    try:
        for name, src in local_vols.items():
            lsha = sha256_file(src)
            if name in remote_vols:
                if lsha == sha256_file(remote_vols[name]):
                    report["already_synced"].append(name)
                    new_state[name] = lsha
                else:
                    hint = " (likely rewritten by local forget)" if has_local_receipt else ""
                    report["conflicts"].append(f"hash-mismatch:{name}{hint}")
                continue
            if not verify_volume(binary, key_path, src):
                report["rejected"].append(f"local-verify-failed:{name}")
                continue
            planned_pushes.append((name, src, lsha))

        for name, src in remote_vols.items():
            if name in local_vols:
                continue
            if name in prev_state:
                report["local_deleted_remote_kept"].append(name)
                continue
            try:
                tmp_path = stage_remote_for_verify(src, local_dir, name)
            except OSError as exc:
                report["rejected"].append(f"remote-stage-failed:{name}:{exc}")
                continue
            if not verify_volume(binary, key_path, tmp_path):
                tmp_path.unlink(missing_ok=True)
                report["rejected"].append(f"remote-verify-failed:{name}")
                continue
            staged_pulls.append((name, tmp_path, sha256_file(tmp_path)))

        if not report["rejected"]:
            for name, src, lsha in planned_pushes:
                if apply:
                    try:
                        atomic_copy_volume(src, sync_dir / name)
                        report["pushed"].append(name)
                        new_state[name] = lsha
                    except OSError as exc:
                        report["copy_errors"].append(f"push-failed:{name}:{exc}")
                else:
                    report["pushed"].append(name)
            for name, tmp_path, rsha in staged_pulls:
                if apply:
                    try:
                        os.replace(tmp_path, local_dir / name)
                        report["pulled"].append(name)
                        new_state[name] = rsha
                    except OSError as exc:
                        tmp_path.unlink(missing_ok=True)
                        report["copy_errors"].append(f"pull-failed:{name}:{exc}")
                else:
                    tmp_path.unlink(missing_ok=True)
                    report["pulled"].append(name)
            if apply:
                save_sync_state(local_dir, new_state)
        else:
            for _, tmp_path, _ in staged_pulls:
                tmp_path.unlink(missing_ok=True)
    except BaseException:
        for _, tmp_path, _ in staged_pulls:
            tmp_path.unlink(missing_ok=True)
        raise

    return report


def main(argv: list[str]) -> int:
    ap = argparse.ArgumentParser(description="Key-free, verify-gated two-way .xyze folder sync (CLI)")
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
        f"synced={len(rep['already_synced'])} conflicts={len(rep['conflicts'])} "
        f"rejected={len(rep['rejected'])} copy_errors={len(rep['copy_errors'])} "
        f"local_deleted_remote_kept={len(rep['local_deleted_remote_kept'])} "
        f"skipped_conflicts={len(rep['skipped_conflicts'])}"
    )
    for item in rep["conflicts"]:
        print(f"  CONFLICT (both sides untouched): {item}")
    for item in rep["rejected"]:
        print(f"  REJECTED (verify failed, no writes performed): {item}")
    for item in rep["copy_errors"]:
        print(f"  COPY_ERROR (temp cleaned up): {item}")
    for name in rep["local_deleted_remote_kept"]:
        print(
            f"  LOCAL_DELETED_REMOTE_KEPT: {name} "
            "(本机删掉过，多半是 forget，未重新拉回；要在其它设备也忘，请在那台设备对同一 ID 运行 forget，再移出同步目录)"
        )
    if rep["icloud_placeholders"]:
        print(
            f"  ICLOUD_PLACEHOLDERS: {len(rep['icloud_placeholders'])} volume(s) not yet downloaded locally; download in Finder first."
        )
    has_err = bool(rep["rejected"] or rep["conflicts"] or rep["copy_errors"])
    return 1 if has_err else 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
