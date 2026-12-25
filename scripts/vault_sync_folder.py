#!/usr/bin/env python3
"""Key-free, verify-gated two-way folder sync for .xyze vault volumes (CLI script for terminal users; no GUI yet).

Syncs encrypted vol-*.xyze volumes across devices using a shared folder (iCloud Drive,
OneDrive, Dropbox, Syncthing, USB drive) without copying owner.key:
  - REFUSES to run if the key itself, a renamed copy of it, or any *.key file is anywhere
    under the sync folder, or if the sync folder does not exist (USB stick not plugged in).
  - Ignores cloud-sync conflict copies (e.g. "conflicted copy", " (1).xyze", " 2.xyze"),
    symlinks, and forget-receipts.xyze on both sides; a volume the cloud has not downloaded
    yet (.icloud placeholder) is left alone.
  - Note: forget currently does not propagate across devices. A local state file
    (.xyz-sync-state.json, stored only in local_dir) prevents re-pulling a volume that
    was deleted locally (e.g. via forget) while reporting it clearly. If that file is
    damaged the script stops instead of guessing.
  - Before anything is pulled in, the vault is opened once in a private trial folder with
    the new volumes added; a volume that would stop the whole vault from opening stays out.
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
from contextlib import suppress
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

CONFLICT_RE = re.compile(r"(conflict|\(\d+\)|\.sync-conflict-|\s)", re.IGNORECASE)  # real volume names hold no space
STATE_FILENAME = ".xyz-sync-state.json"
STAGE_DIRNAME = ".xyz-sync-stage"
RECEIPTS = ("forget-receipts.xyze", "forget-receipts.jsonl")

# 候选措辞 / candidate wording: every sentence below that the user sees.
FORGET_NOTE = (
    "提醒：忘掉不会自动传到别的设备。要彻底忘掉一条，请在每台设备上各 forget 一次，全部做完再把同步目录里那一卷删掉；"
    "漏了一台，它下次同步会把那一卷再放回来。 / Note: forgetting does not travel to your other devices. To forget something "
    "everywhere, run forget on every device first, then delete that volume from the sync folder; a device you missed puts it back."
)
HELP_EPILOG = (
    "每台设备要用同一把钥匙；钥匙不要放进同步目录，这个脚本也不会替你搬它。 / Every device needs the same key; keep the key out of "
    "the sync folder, this script never moves it.\n\n" + FORGET_NOTE
)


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


def find_leaked_keys(sync_dir: Path, key_path: Path | None = None) -> list[str]:
    if not sync_dir.is_dir():
        return []
    key_bytes = key_path.read_bytes() if key_path is not None else b""
    leaks = []
    for p in sync_dir.rglob("*"):
        if not p.is_file():
            continue
        leaked = p.name == "owner.key" or p.name.lower().endswith(".key")
        if not leaked and key_bytes:
            with suppress(OSError):  # a copy of the key under another name (owner.key.bak, notes.txt)
                leaked = p.stat().st_size == len(key_bytes) and p.read_bytes() == key_bytes
        if leaked:
            leaks.append(str(p.relative_to(sync_dir)))
    return sorted(leaks)


def run_ok(cmd: list[str], timeout_sec: int) -> bool:
    try:
        return subprocess.run(cmd, stdin=subprocess.DEVNULL, capture_output=True, timeout=timeout_sec).returncode == 0
    except (subprocess.TimeoutExpired, OSError):
        return False


def verify_volume(binary: Path, key_path: Path, vol_path: Path, timeout_sec: int = 60) -> bool:
    return run_ok([str(binary), "verify", "--key", str(key_path), "--in", str(vol_path)], timeout_sec)


def vault_opens(binary: Path, key_path: Path, trial: Path) -> bool:
    return run_ok([str(binary), "stats-dir", "--key", str(key_path), "--dir", str(trial)], 600)


def split_safe_pulls(
    binary: Path, key_path: Path, local_dir: Path, staged: list[tuple[str, Path, str]], trial: Path
) -> tuple[list[tuple[str, Path, str]], list[str]]:
    """Try the pulls on a private copy of the vault: two volumes can each verify and still disagree
    about one record (same message, another time), and then the whole vault refuses to open."""
    trial.mkdir(mode=0o700)
    for src in local_dir.iterdir() if local_dir.is_dir() else []:  # all that xyz-memory itself would open
        if src.is_file() and (src.name in RECEIPTS or (src.name.startswith("vol-") and src.suffix == ".xyze")):
            shutil.copy2(src, trial / src.name)
    if not vault_opens(binary, key_path, trial):
        return [], [f"local-vault-does-not-open:{name}" for name, _, _ in staged]
    safe, bad = [], []
    for item in staged:
        shutil.copy2(item[1], trial / item[0])
    if vault_opens(binary, key_path, trial):
        return staged, []
    for name, _, _ in staged:
        (trial / name).unlink()
    for item in staged:  # find which ones break it, one at a time
        shutil.copy2(item[1], trial / item[0])
        if vault_opens(binary, key_path, trial):
            safe.append(item)
        else:
            (trial / item[0]).unlink()
            bad.append(f"would-lock-vault:{item[0]}")
    return safe, bad


def load_sync_state(local_dir: Path) -> dict[str, str]:
    state_path = local_dir / STATE_FILENAME
    if not state_path.exists():
        return {}
    try:
        data = json.loads(state_path.read_text(encoding="utf-8"))
        if isinstance(data, dict):
            return {str(k): str(v) for k, v in data.items()}
    except (OSError, ValueError):
        pass
    # Guessing "nothing was synced before" here would pull forgotten volumes back in.
    raise RuntimeError(
        f"同步记录读不出来，没法分清哪些是你在本机忘掉的，所以什么都没做：{state_path}。确认本机没有忘掉过东西，或愿意让它们回来，再删掉这个文件重试。"
        f" / The sync record cannot be read, so what you forgot on this device is unknown and nothing was done: {state_path}. "
        "Delete this file and retry only if nothing was forgotten here, or if you accept getting it back."
    )


def save_sync_state(local_dir: Path, state: dict[str, str]) -> None:
    state_path = local_dir / STATE_FILENAME
    tmp = local_dir / f".{STATE_FILENAME}.tmp"
    try:
        tmp.write_text(json.dumps(state, indent=2, sort_keys=True), encoding="utf-8")
        if os.name != "nt":
            os.chmod(tmp, 0o600)
        os.replace(tmp, state_path)
    except OSError:
        with suppress(OSError):
            tmp.unlink(missing_ok=True)
        raise


def atomic_copy_volume(src: Path, dst: Path, want_sha: str) -> None:
    tmp = dst.parent / f".{dst.name}.sync.tmp"
    try:
        shutil.copyfile(src, tmp)
        if os.name != "nt":
            with suppress(OSError):  # some USB / network folders have no permissions; the content is encrypted
                os.chmod(tmp, 0o600)
        with tmp.open("rb+") as f:  # reach the stick before the final name appears: people unplug
            os.fsync(f.fileno())
        if sha256_file(tmp) != want_sha:
            raise OSError("volume changed while it was being copied; run the sync again")
        os.replace(tmp, dst)
    except BaseException:
        with suppress(OSError):
            tmp.unlink(missing_ok=True)
        raise


def stage_remote_for_verify(src: Path, stage_dir: Path, name: str) -> Path:
    tmp = stage_dir / name
    shutil.copyfile(src, tmp)
    if os.name != "nt":
        os.chmod(tmp, 0o600)
    return tmp


def scan_volumes(folder: Path, side: str, report: dict[str, list[str]]) -> dict[str, Path]:
    vols: dict[str, Path] = {}
    for p in sorted(folder.iterdir()) if folder.is_dir() else []:
        if not p.is_file():
            continue
        if p.name.startswith(".vol-") and p.name.endswith(".xyze.icloud"):
            report["icloud_placeholders"].append(p.name)
        elif p.name in RECEIPTS:
            report["skipped_receipts"].append(f"{side}:{p.name}")
        elif is_valid_volume_name(p.name) and not p.is_symlink():
            vols[p.name] = p
        elif p.name.endswith(".xyze"):
            report["skipped_conflicts"].append(f"{side}:{p.name}")
    return vols


def check_folders(binary: Path, key_path: Path, local_dir: Path, sync_dir: Path) -> None:
    if not binary.is_file():
        raise FileNotFoundError(f"找不到 xyz-memory 程序 / xyz-memory binary not found: {binary}")
    if not key_path.is_file():
        raise FileNotFoundError(f"找不到钥匙文件 / key file not found: {key_path}")
    if not sync_dir.is_dir():
        raise FileNotFoundError(
            f"同步目录不存在，什么都没做。U 盘插上了吗？云盘登录了吗？第一次用请先自己建好这个文件夹。 / The sync folder does not exist, nothing was done. "
            f"Is the stick plugged in, is the cloud drive signed in? The first time, create the folder yourself: {sync_dir}"
        )
    if local_dir.is_dir() and os.path.samefile(local_dir, sync_dir):
        raise RuntimeError("本机的库和同步目录是同一个文件夹，没有东西可同步。 / The local vault and the sync folder are the same folder; there is nothing to sync.")
    leaked = find_leaked_keys(sync_dir, key_path)
    if leaked:
        raise RuntimeError(
            f"REFUSED: 同步目录里有钥匙文件，什么都没做 / key file(s) detected inside sync folder, nothing was done: {', '.join(leaked)}. "
            "请先把钥匙移到同步目录外面；如果它不是 xyz-memory 的钥匙（比如 Keynote 文稿），请给同步单独建一个文件夹。 / "
            "Move keys out of cloud/shared folders first; if it is something else (a Keynote file), use a separate folder just for this sync."
        )


def sync_vault_folders(
    binary: Path,
    key_path: Path,
    local_dir: Path,
    sync_dir: Path,
    apply: bool = False,
) -> dict[str, list[str]]:
    check_folders(binary, key_path, local_dir, sync_dir)
    if apply:
        local_dir.mkdir(parents=True, exist_ok=True, mode=0o700)
    report: dict[str, list[str]] = {
        "pushed": [],
        "pulled": [],
        "repushed": [],
        "already_synced": [],
        "conflicts": [],
        "rejected": [],
        "local_deleted_remote_kept": [],
        "copy_errors": [],
        "skipped_conflicts": [],
        "skipped_receipts": [],
        "icloud_placeholders": [],
    }
    # Staged copies sit next to the vault so the last step is a rename; a preview stays out of the vault.
    if apply:
        stage_dir = local_dir / STAGE_DIRNAME
        shutil.rmtree(stage_dir, ignore_errors=True)  # left over from a run that was killed
        stage_dir.mkdir(mode=0o700)
    else:
        stage_dir = Path(tempfile.mkdtemp(prefix="xyz-sync-"))
    try:
        _sync_staged(binary, key_path, local_dir, sync_dir, stage_dir, apply, report)
    finally:
        shutil.rmtree(stage_dir, ignore_errors=True)
    return report


def _sync_staged(
    binary: Path, key_path: Path, local_dir: Path, sync_dir: Path, stage_dir: Path, apply: bool, report: dict[str, list[str]]
) -> None:
    local_vols = scan_volumes(local_dir, "local", report)
    remote_vols = scan_volumes(sync_dir, "sync", report)
    has_local_receipt = any(x.startswith("local:") for x in report["skipped_receipts"])
    not_downloaded = {n[1 : -len(".icloud")] for n in report["icloud_placeholders"]}
    state = load_sync_state(local_dir)
    prev_state = dict(state)

    # Verify phase (all-or-nothing: corrupt volumes abort all writes; same-name conflicts
    # keep both sides of that volume untouched while letting clean volumes proceed).
    planned_pushes: list[tuple[str, Path, str]] = []
    staged_pulls: list[tuple[str, Path, str]] = []

    for name, src in local_vols.items():
        lsha = sha256_file(src)
        if name in remote_vols:
            if lsha == sha256_file(remote_vols[name]):
                report["already_synced"].append(name)
                state[name] = lsha
            else:
                report["conflicts"].append(describe_mismatch(binary, key_path, name, remote_vols[name], stage_dir, has_local_receipt))
        elif name in not_downloaded:
            continue  # the cloud has it but has not fetched it; writing beside it would make a duplicate
        elif not verify_volume(binary, key_path, src):
            report["rejected"].append(f"local-verify-failed:{name}")
        else:
            planned_pushes.append((name, src, lsha))

    for name, src in remote_vols.items():
        if name in local_vols:
            continue
        if name in prev_state:
            report["local_deleted_remote_kept"].append(name)
            continue
        try:
            tmp_path = stage_remote_for_verify(src, stage_dir, name)
        except OSError as exc:
            report["rejected"].append(f"remote-stage-failed:{name}:{exc}")
            continue
        if not verify_volume(binary, key_path, tmp_path):
            report["rejected"].append(f"remote-verify-failed:{name}")
            continue
        staged_pulls.append((name, tmp_path, sha256_file(tmp_path)))

    if staged_pulls and not report["rejected"]:
        staged_pulls, bad = split_safe_pulls(binary, key_path, local_dir, staged_pulls, stage_dir / "trial")
        report["conflicts"].extend(bad)

    def record(name: str, sha: str) -> None:  # after every copy, so a run that is killed forgets nothing
        state[name] = sha
        save_sync_state(local_dir, state)

    if apply and state != prev_state:
        save_sync_state(local_dir, state)
    if report["rejected"]:
        return
    for name, src, lsha in planned_pushes:
        try:
            if apply:
                atomic_copy_volume(src, sync_dir / name, lsha)
                record(name, lsha)
            report["repushed" if name in prev_state else "pushed"].append(name)
        except OSError as exc:
            report["copy_errors"].append(f"push-failed:{name}:{exc}")
    for name, tmp_path, rsha in staged_pulls:
        try:
            if apply:
                os.replace(tmp_path, local_dir / name)
                record(name, rsha)
            report["pulled"].append(name)
        except OSError as exc:
            report["copy_errors"].append(f"pull-failed:{name}:{exc}")


def describe_mismatch(binary: Path, key_path: Path, name: str, remote: Path, stage_dir: Path, has_local_receipt: bool) -> str:
    with suppress(OSError):
        if not verify_volume(binary, key_path, stage_remote_for_verify(remote, stage_dir, name)):
            return f"remote-damaged:{name}"
    return f"hash-mismatch:{name}" + (" (likely rewritten by local forget)" if has_local_receipt else "")


CONFLICT_HINTS = {
    "hash-mismatch": "两边内容不一样，都没动。如果是你在本机忘掉过其中一条，同步目录那一份里可能还留着它。 / The two copies differ; neither was touched. If you forgot an entry here, the copy in the sync folder may still hold it.",
    "remote-damaged": "同步目录里那份打不开（没下载完，或坏了），本机这份没动。等云盘下载完再试；还不行，就删掉同步目录里那份，再同步一次。 / The copy in the sync folder does not open (still downloading, or damaged); yours is untouched. Wait for the download and retry; if it stays, delete that copy and sync again.",
    "would-lock-vault": "没有拉进来：里面有一条和本机同一条记录的内容或时间对不上，放进来整个库会打不开。两边都没动。 / Not pulled in: one of its records disagrees with yours (text or time) and would stop the whole vault from opening. Nothing was touched.",
    "local-vault-does-not-open": "没有拉进来：本机的库现在就打不开，先用 xyz-memory stats-dir 看原因。 / Not pulled in: your local vault does not open right now; run xyz-memory stats-dir to see why.",
}


def print_report(rep: dict[str, list[str]], apply: bool) -> None:
    mode = "APPLIED" if apply else "DRY-RUN"
    print(
        f"VAULT_SYNC [{mode}]: pushed={len(rep['pushed']) + len(rep['repushed'])} pulled={len(rep['pulled'])} "
        f"synced={len(rep['already_synced'])} conflicts={len(rep['conflicts'])} "
        f"rejected={len(rep['rejected'])} copy_errors={len(rep['copy_errors'])} "
        f"local_deleted_remote_kept={len(rep['local_deleted_remote_kept'])} "
        f"skipped_conflicts={len(rep['skipped_conflicts'])}"
    )
    if not apply:
        print("  这是预演，什么都没有复制；确认后加 --apply。 / This is a preview, nothing was copied; add --apply to do it.")
    for item in rep["conflicts"]:
        print(f"  CONFLICT (both sides untouched): {item}\n    {CONFLICT_HINTS[item.split(':', 1)[0]]}")
    for item in rep["rejected"]:
        print(f"  REJECTED (verify failed, no writes performed): {item}")
    if rep["rejected"]:
        print(
            "    有一卷打不开，所以这次什么都没复制。常见原因：云盘还没下载完；这台设备用的不是同一把钥匙；这个文件是别人的。"
            "等下载完再试，或把它移出同步目录。 / One volume does not open, so nothing was copied. Usually: the cloud is still downloading, "
            "this device uses a different key, or the file belongs to someone else. Wait and retry, or move it out of the sync folder."
        )
    for item in rep["copy_errors"]:
        print(f"  COPY_ERROR (temp cleaned up): {item}")
    for name in rep["repushed"]:
        print(
            f"  PUT_BACK: {name} （同步目录里原来有这一卷、后来被删了，本机还有，所以又放了回去。如果是在别的设备上忘掉的，请在本机也 forget。"
            " / It was in the sync folder, was deleted there, and this device still has it, so it was put back. If you forgot it elsewhere, run forget here too.)"
        )
    for name in rep["local_deleted_remote_kept"]:
        print(
            f"  LOCAL_DELETED_REMOTE_KEPT: {name} （本机删掉过，多半是 forget，没有重新拉回；同步目录和别的设备上还留着。"
            f"不是你想删的？从本机库里的 {STATE_FILENAME} 删掉这个名字那一行再同步，就会拉回来。"
            " / Deleted on this device, most likely by forget, so not pulled back; the sync folder and your other devices still hold it. "
            f"Did not mean to delete it? Remove its line from {STATE_FILENAME} in your vault folder and sync again.)"
        )
    for name in rep["skipped_conflicts"]:
        print(f"  SKIPPED: {name} （不是正常的分卷名，像云盘的冲突副本，或是个链接 / not a normal volume name: a cloud conflict copy, or a link)")
    if rep["icloud_placeholders"]:
        print(
            f"  ICLOUD_PLACEHOLDERS: {len(rep['icloud_placeholders'])} （还没下载到本机，请先在访达里下载 / volume(s) not yet downloaded locally; download in Finder first)"
        )
    if rep["local_deleted_remote_kept"] or rep["repushed"] or any(x.startswith("local:") for x in rep["skipped_receipts"]):
        print(f"  {FORGET_NOTE}")


def main(argv: list[str]) -> int:
    for stream in (sys.stdout, sys.stderr):
        if hasattr(stream, "reconfigure"):
            stream.reconfigure(errors="replace")  # an old Windows console must not crash half-way through
    ap = argparse.ArgumentParser(
        description="Key-free, verify-gated two-way .xyze folder sync (CLI)",
        epilog=HELP_EPILOG,
        formatter_class=argparse.RawDescriptionHelpFormatter,
    )
    ap.add_argument("--binary", required=True, type=Path, help="Path to xyz-memory binary")
    ap.add_argument("--key", required=True, type=Path, help="Path to local owner.key (never copied)")
    ap.add_argument("--local-dir", required=True, type=Path, help="Local encrypted vault directory")
    ap.add_argument("--sync-dir", required=True, type=Path, help="Shared cloud/USB folder for .xyze copies (must exist)")
    ap.add_argument("--apply", action="store_true", help="Actually copy verified volumes (default: dry-run)")
    args = ap.parse_args(argv)
    try:
        rep = sync_vault_folders(args.binary, args.key, args.local_dir, args.sync_dir, apply=args.apply)
    except (RuntimeError, OSError) as exc:
        print(exc, file=sys.stderr)
        return 2
    print_report(rep, args.apply)
    return 1 if rep["rejected"] or rep["conflicts"] or rep["copy_errors"] else 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
