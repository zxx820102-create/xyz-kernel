#!/usr/bin/env python3
"""Pack dist/ xyz-memory binaries into Claude Desktop extension files (.mcpb).

A .mcpb is a zip with a manifest.json; the person double-clicks it instead of
editing a JSON config. The manifest (MCPB spec 0.3) can tell systems apart but
not chips, so on macOS and Linux a short launcher picks the chip. Windows has
no such launcher, so Windows on ARM gets its own file.

Python 3.9+, stdlib only. Same input, same bytes.
"""
from __future__ import annotations

import json
from pathlib import Path
import re
import sys
import zipfile

sys.path.insert(0, str(Path(__file__).resolve().parent))
from package_desktop import notice, write_zip_entry  # noqa: E402

REPO = "https://github.com/zxx820102-create/xyz-kernel"
SEMVER = re.compile(r"\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?")
UNIX_BINARIES = tuple(f"xyz-memory-{s}-{a}" for s in ("darwin", "linux") for a in ("arm64", "amd64"))
WIN_AMD64 = "xyz-memory-windows-amd64.exe"
WIN_ARM64 = "xyz-memory-windows-arm64.exe"

# The same local audit log Studio's own "connect" config turns on, next to the
# default vault: tool name, time and ok only, never what was read.
AUDIT_LOG = {
    "darwin": "${HOME}/Library/Application Support/xyz-memory/mcp_audit.jsonl",
    "linux": "${HOME}/.config/xyz-memory/mcp_audit.jsonl",
    "win32": "${HOME}/AppData/Roaming/xyz-memory/mcp_audit.jsonl",
}

LAUNCH = """#!/bin/sh
# Become the program built for this system and chip.
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
case "$(uname -s)" in
  Darwin) os=darwin ;;
  *) os=linux ;;
esac
case "$(uname -m)" in
  arm64 | aarch64) arch=arm64 ;;
  x86_64 | amd64) arch=amd64 ;;
  *)
    echo "xyz-memory: 没有这种芯片的程序 / no program for this chip: $(uname -m)" >&2
    exit 1
    ;;
esac
exec "$here/xyz-memory-$os-$arch" "$@"
"""

# Everything a person reads in the install window. Candidate wording (候选措辞).
DESCRIPTION = (
    "让 Claude 搜索你存在这台电脑上的加密记忆；想记的话它只能递给你，你点了才存。 / "
    "Lets Claude search the encrypted memory you keep on this computer. It can hand you a sentence to keep; only you can save it."
)
LONG_DESCRIPTION = f"""**先放点东西进去。** 新的记忆库是空的，这个扩展能搜，但自己存不了东西：它拟好的话会等在记忆室里，你点「存下」才算。对 Claude 说「打开我的记忆室」，浏览器会打开它。在那里写一条，或把聊天记录的导出文件拖进去，存完直接回来问 Claude，不用重启。

想不经过 Claude、自己双击就打开的：在记忆室里点「在桌面放一个图标」；或到[下载页]({REPO}/releases)的同一个版本里下载你电脑用的压缩包（名字以 XYZ-macOS、XYZ-Windows 或 XYZ-Linux 开头），解压后双击 Start-XYZ，系统拦下它时照压缩包里的 README-OPEN 做。两边是同一个库。

**备份钥匙。** 第一次运行会在这台电脑上生成一把钥匙，丢了谁也打不开这些记忆。在记忆室里打开「设置 → 备份与换电脑」，点「生成 3 份恢复份额」，抄下来，放在 3 个不同的地方。

**你的数据去哪。** 记忆文件加密留在这台电脑上。Claude 搜到的条目（每次最多 10 条）会发给它用的 AI 服务，没搜到的不会。

---

**Put something in first.** A new memory is empty, and this extension can search but cannot save anything itself: a sentence it hands you waits in your memory room until you press Keep. Tell Claude "open my memory room" and it opens in the browser. Write a note there, or drop in a chat export, then go straight back and ask Claude; no restart needed.

To open it yourself without Claude, press "Put an icon on my desktop" in the memory room, or get the zip for your computer from the same version on the [download page]({REPO}/releases) (its name starts with XYZ-macOS, XYZ-Windows or XYZ-Linux), unzip it and double-click Start-XYZ; if your system blocks it, follow README-OPEN in the zip. Both use the same memory.

**Back up your key.** The first run creates a key on this computer. If it is lost, nobody can open these memories. In the memory room, open Settings, "Back up and move", and press "Generate 3 Shares", copy them down and keep them in 3 different places.

**Where your data goes.** The memory files stay encrypted on this computer. The entries Claude finds (at most 10 per search) are sent to the AI service it uses; the rest are not.
"""
TOOLS = [
    {
        "name": "xyz_memory_search",
        "description": "按词搜索你的记忆 / Search your memory by words",
    },
    {
        "name": "xyz_memory_read",
        "description": "接着读刚搜到的一条长记忆 / Read on in a long entry it has just found",
    },
    {
        "name": "xyz_memory_stats",
        "description": "数一数存了多少条，不含内容 / Count what is saved, without its text",
    },
    {
        "name": "xyz_memory_propose",
        "description": "拟一句话递给你，你在记忆室点「存下」才存 / Hand you a sentence; saved only when you press Keep",
    },
    {
        "name": "xyz_memory_open",
        "description": "替你在浏览器里打开记忆室 / Open your memory room in the browser",
    },
]


def windows_config(exe: str) -> dict:
    return {
        "command": "${__dirname}/server/" + exe,
        "args": ["mcp"],
        "env": {"XYZ_MCP_AUDIT_LOG": AUDIT_LOG["win32"]},
    }


def manifest(version: str, server: dict, platforms: list[str]) -> bytes:
    data = {
        "manifest_version": "0.3",
        "name": "xyz-memory",
        "display_name": "XYZ 本机记忆 / XYZ Memory",
        "version": version,
        "description": DESCRIPTION,
        "long_description": LONG_DESCRIPTION,
        "author": {"name": "XYZ Contributors", "url": REPO},
        "repository": {"type": "git", "url": REPO + ".git"},
        "support": REPO + "/issues",
        "license": "Apache-2.0",
        "server": {"type": "binary", **server},
        "tools": TOOLS,
        # The xyz_cosmos_* tools appear only when a cosmos.xyz file is there.
        "tools_generated": True,
        "compatibility": {"platforms": platforms},
    }
    return (json.dumps(data, ensure_ascii=False, indent=2) + "\n").encode("utf-8")


def write_bundle(out: Path, manifest_json: bytes, binaries: list[Path], launcher: bool) -> Path:
    with zipfile.ZipFile(out, "w", compression=zipfile.ZIP_DEFLATED) as zf:
        write_zip_entry(zf, "manifest.json", manifest_json, 0o644)
        write_zip_entry(zf, "NOTICE.txt", notice(), 0o644)
        if launcher:
            write_zip_entry(zf, "server/launch.sh", LAUNCH.encode("utf-8"), 0o755)
        for src in binaries:
            write_zip_entry(zf, "server/" + src.name, src.read_bytes(), 0o755)
    return out


def package_all(dist: Path, version: str) -> list[Path]:
    unix = {
        "command": "/bin/sh",
        "args": ["${__dirname}/server/launch.sh", "mcp"],
        "env": {"XYZ_MCP_AUDIT_LOG": AUDIT_LOG["darwin"]},
        "platform_overrides": {
            "linux": {"env": {"XYZ_MCP_AUDIT_LOG": AUDIT_LOG["linux"]}},
            "win32": windows_config(WIN_AMD64),
        },
    }
    main_json = manifest(
        version, {"entry_point": "server/launch.sh", "mcp_config": unix}, ["darwin", "win32", "linux"]
    )
    arm_json = manifest(
        version, {"entry_point": "server/" + WIN_ARM64, "mcp_config": windows_config(WIN_ARM64)}, ["win32"]
    )
    # Not named xyz-memory-*: the release gate expects a short-name copy of those.
    return [
        write_bundle(dist / "XYZ-Memory.mcpb", main_json, [dist / n for n in (*UNIX_BINARIES, WIN_AMD64)], True),
        write_bundle(dist / "XYZ-Memory-Windows-arm64.mcpb", arm_json, [dist / WIN_ARM64], False),
    ]


def main(argv: list[str]) -> int:
    if len(argv) != 3:
        print("usage: package_mcpb.py <dist-dir> <version, such as v1.2.3>", file=sys.stderr)
        return 2
    dist, version = Path(argv[1]), argv[2].removeprefix("v")
    if not SEMVER.fullmatch(version):
        print(f"not a version like v1.2.3 or v1.2.3-alpha.4: {argv[2]}", file=sys.stderr)
        return 2
    missing = [n for n in (*UNIX_BINARIES, WIN_AMD64, WIN_ARM64) if not (dist / n).is_file()]
    if missing:
        print("missing in dist, nothing packed: " + ", ".join(missing), file=sys.stderr)
        return 1
    for p in package_all(dist, version):
        print(f"PACKED {p.name} ({p.stat().st_size} bytes)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
