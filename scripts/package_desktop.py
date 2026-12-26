#!/usr/bin/env python3
"""Build zero-dependency double-clickable desktop ZIP bundles from dist/ binaries.

Python 3.9+, stdlib only. Creates reproducible ZIPs with Unix executable bits
preserved so non-technical users on macOS, Windows, and Linux can unzip and
double-click XYZ without opening a terminal first.
"""
from __future__ import annotations

import os
from pathlib import Path
import stat
import sys
import zipfile

FIXED_ZIP_TIME = (2026, 1, 1, 0, 0, 0)

MAC_PLIST = """<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleDevelopmentRegion</key><string>en</string>
  <key>CFBundleDisplayName</key><string>XYZ</string>
  <key>CFBundleExecutable</key><string>XYZ-launch</string>
  <key>CFBundleIdentifier</key><string>org.xyz-kernel.studio</string>
  <key>CFBundleInfoDictionaryVersion</key><string>6.0</string>
  <key>CFBundleName</key><string>XYZ</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>1.0</string>
  <key>CFBundleVersion</key><string>1</string>
  <key>LSMinimumSystemVersion</key><string>13.0</string>
</dict>
</plist>
"""

MAC_LAUNCH = """#!/bin/sh
set -eu
HERE="$(cd "$(dirname "$0")" && pwd)"
export XYZ_MEMORY_LAUNCHER=1
nohup "$HERE/xyz-memory" start >/dev/null 2>&1 &
"""

MAC_COMMAND = """#!/bin/sh
set -eu
HERE="$(cd "$(dirname "$0")" && pwd)"
export XYZ_MEMORY_LAUNCHER=1
exec "$HERE/XYZ.app/Contents/MacOS/xyz-memory" start
"""

MAC_README = """XYZ — Local Sovereign Memory Studio (macOS)

This is a pre-release. It is not signed or notarized by Apple, so macOS stops it
the first time you open it. XYZ.app is stopped, and Start-XYZ.command is also blocked.

macOS 15 or later:
  1. Double-click Start-XYZ.command (or XYZ.app) once, and click "Done".
  2. Open System Settings -> Privacy & Security, scroll down to the line about XYZ,
     click "Open Anyway", and enter your password.
  3. Open it again. Right-click -> Open does not work on macOS 15 and later.
macOS 13 or 14: right-click Start-XYZ.command (or XYZ.app) -> Open -> Open.
If macOS asks again about the xyz-memory file inside, allow it the same way.

After that, double-click Start-XYZ.command to open your private local memory studio
in your browser. Double-clicking it again re-opens the page; it does not start a second copy.
Keep XYZ.app and Start-XYZ.command in the same folder.

这是预发布版，没有经过 Apple 签名和公证，所以 macOS 第一次打开时会拦下它；
XYZ.app 会被拦，Start-XYZ.command 同样会被系统拦下。

macOS 15 及以后：
  1. 双击一次 Start-XYZ.command（或 XYZ.app），点「完成」。
  2. 打开「系统设置 → 隐私与安全性」，往下找到关于 XYZ 的那一条，点「仍要打开」，输入密码。
  3. 再打开一次。macOS 15 及以后，右键 → 打开 已经绕不过去。
macOS 13、14：右键 Start-XYZ.command（或 XYZ.app）→ 打开 → 打开。
如果系统又问到里面的 xyz-memory，用同样的办法允许。

放行之后，双击 Start-XYZ.command，就会在浏览器里打开你的本地加密记忆室；
再次双击只会重新打开页面，不会重复打开第二个。
请让 XYZ.app 和 Start-XYZ.command 放在同一个文件夹里。
"""

WIN_BAT = (
    "@echo off\r\n"
    "setlocal\r\n"
    "set XYZ_MEMORY_LAUNCHER=1\r\n"
    "\"%~dp0xyz.exe\" start\r\n"
    "if errorlevel 1 (\r\n"
    "  echo.\r\n"
    "  echo XYZ exited with an error. Press any key to close.\r\n"
    "  pause >nul\r\n"
    ")\r\n"
)

WIN_README = (
    "XYZ - Local Sovereign Memory Studio (Windows)\r\n\r\n"
    "Double-click Start-XYZ.bat to open your private local memory studio.\r\n"
    "双击 Start-XYZ.bat 即可打开本地加密记忆室，无需手敲命令行。\r\n\r\n"
    "This is an unsigned pre-release. If Windows SmartScreen says it protected your PC,\r\n"
    "click \"More info\", then \"Run anyway\".\r\n"
    "这是未签名的预发布版。如果 Windows SmartScreen 拦下它，点「更多信息」，再点「仍要运行」。\r\n"
)

LINUX_LAUNCH = """#!/bin/sh
set -eu
HERE="$(cd "$(dirname "$0")" && pwd)"
export XYZ_MEMORY_LAUNCHER=1
exec "$HERE/xyz" start
"""

LINUX_DESKTOP = """[Desktop Entry]
Type=Application
Name=XYZ
Comment=Local Sovereign Memory Studio
Exec=sh -c '"$(dirname "%k")/Start-XYZ.sh"'
Terminal=true
Categories=Utility;
"""

LINUX_README = """XYZ — Local Sovereign Memory Studio (Linux)

Run ./Start-XYZ.sh (or double-click XYZ.desktop if your file manager supports it)
to open your private local memory studio in your browser.
双击或运行 ./Start-XYZ.sh 即可打开本地加密记忆室。
"""


def notice() -> bytes:
    """Whose work is inside the program; it has to travel with every copy."""
    return (Path(__file__).resolve().parents[1] / "NOTICE").read_bytes()


def write_zip_entry(zf: zipfile.ZipFile, arcname: str, data: bytes, mode: int) -> None:
    info = zipfile.ZipInfo(arcname, date_time=FIXED_ZIP_TIME)
    info.compress_type = zipfile.ZIP_DEFLATED
    info.create_system = 3  # Unix permissions respected on macOS/Linux
    info.external_attr = ((stat.S_IFREG | mode) & 0xFFFF) << 16
    zf.writestr(info, data)


def build_macos_bundle(dist: Path, arch: str) -> Path | None:
    src = dist / f"xyz-memory-darwin-{arch}"
    if not src.is_file():
        return None
    out = dist / f"XYZ-macOS-{arch}.zip"
    with zipfile.ZipFile(out, "w", compression=zipfile.ZIP_DEFLATED) as zf:
        write_zip_entry(zf, "XYZ.app/Contents/Info.plist", MAC_PLIST.encode("utf-8"), 0o644)
        write_zip_entry(zf, "XYZ.app/Contents/MacOS/XYZ-launch", MAC_LAUNCH.encode("utf-8"), 0o755)
        write_zip_entry(zf, "XYZ.app/Contents/MacOS/xyz-memory", src.read_bytes(), 0o755)
        write_zip_entry(zf, "Start-XYZ.command", MAC_COMMAND.encode("utf-8"), 0o755)
        write_zip_entry(zf, "README-OPEN.txt", MAC_README.encode("utf-8"), 0o644)
        write_zip_entry(zf, "NOTICE.txt", notice(), 0o644)
    return out


def build_windows_bundle(dist: Path, arch: str) -> Path | None:
    src = dist / f"xyz-memory-windows-{arch}.exe"
    if not src.is_file():
        return None
    out = dist / f"XYZ-Windows-{arch}.zip"
    with zipfile.ZipFile(out, "w", compression=zipfile.ZIP_DEFLATED) as zf:
        write_zip_entry(zf, "XYZ/xyz.exe", src.read_bytes(), 0o755)
        write_zip_entry(zf, "XYZ/Start-XYZ.bat", WIN_BAT.encode("utf-8"), 0o644)
        write_zip_entry(zf, "XYZ/README-OPEN.txt", WIN_README.encode("utf-8"), 0o644)
        write_zip_entry(zf, "XYZ/NOTICE.txt", notice(), 0o644)
    return out


def build_linux_bundle(dist: Path, arch: str) -> Path | None:
    src = dist / f"xyz-memory-linux-{arch}"
    if not src.is_file():
        return None
    out = dist / f"XYZ-Linux-{arch}.zip"
    with zipfile.ZipFile(out, "w", compression=zipfile.ZIP_DEFLATED) as zf:
        write_zip_entry(zf, "XYZ/xyz", src.read_bytes(), 0o755)
        write_zip_entry(zf, "XYZ/Start-XYZ.sh", LINUX_LAUNCH.encode("utf-8"), 0o755)
        write_zip_entry(zf, "XYZ/XYZ.desktop", LINUX_DESKTOP.encode("utf-8"), 0o644)
        write_zip_entry(zf, "XYZ/README-OPEN.txt", LINUX_README.encode("utf-8"), 0o644)
        write_zip_entry(zf, "XYZ/NOTICE.txt", notice(), 0o644)
    return out


def package_all(dist: Path) -> list[Path]:
    built = []
    for arch in ("arm64", "amd64"):
        for fn in (build_macos_bundle, build_windows_bundle, build_linux_bundle):
            res = fn(dist, arch)
            if res is not None:
                built.append(res)
    return built


def main(argv: list[str]) -> int:
    if len(argv) != 2:
        print("usage: package_desktop.py <dist-dir>", file=sys.stderr)
        return 2
    dist = Path(argv[1])
    if not dist.is_dir():
        print(f"dist directory not found: {dist}", file=sys.stderr)
        return 1
    built = package_all(dist)
    if not built:
        print("no xyz-memory-* binaries found in dist directory", file=sys.stderr)
        return 1
    for p in built:
        print(f"PACKED {p.name} ({p.stat().st_size} bytes)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
