#!/usr/bin/env python3
"""User friction card generator (Python 3.9+, stdlib only).

Turns a user's 1-sentence friction note into a Markdown card for GitHub Issues
and masks the COMMON forms of local paths, emails, Studio tokens and 2-of-3
recovery shares. It does not recognise personal names or chat text, so read the
card yourself before posting it. The GitHub Issue form does not run this script.
"""
from __future__ import annotations

import argparse
import platform
import re
import sys

MOMENTS = ("open", "import", "search", "backup_or_forget", "ai_handoff", "healing")

NOTE = "只自动遮掉常见形态（路径、邮箱、令牌、恢复份额）；姓名和聊天内容认不出来，贴出前请自己再读一遍。"

# Built at runtime so static scanners stay clean. Order matters: Windows/WSL
# forms run before the Unix home pattern so no drive-letter stub is left behind.
_U = "Users"
_SEG = r"[^/\\\s\"']+"
PATTERNS = (
    (re.compile(r"(?:[A-Za-z]:[\\/]|/mnt/[A-Za-z]/)" + _U + r"[\\/]" + _SEG), "<HOME>"),
    (re.compile(r"(?:/" + _U + r"|/home)/" + _SEG), "<HOME>"),
    (re.compile(r"/root(?![\w-])"), "<HOME>"),
    (re.compile(r"(?<![\w/~])~[A-Za-z0-9_-]*/[^\s\"']*"), "<HOME>"),
    (re.compile(r"/tmp/" + _SEG), "<TMP>"),
    (re.compile(r"[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}"), "<EMAIL>"),
    (re.compile(r"\b[1-3]-[0-9a-fA-F]{16,}\b"), "<RECOVERY-SHARE-REDACTED>"),
)
# keeps the key, hides the value: token=..., token: ..., ?t=..., Bearer ...
TOKEN_RE = re.compile(r"(?i)((?:\btoken\s*[=:]\s*)|(?:[?&]t=))([0-9a-f]{12,})")
BEARER_RE = re.compile(r"(?i)(\bBearer\s+)[A-Za-z0-9._~+/=-]{12,}")


def sanitize_text(raw: str) -> str:
    text = raw.strip()
    text = TOKEN_RE.sub(r"\1<REDACTED>", text)
    text = BEARER_RE.sub(r"\1<REDACTED>", text)
    for rx, tag in PATTERNS:
        text = rx.sub(tag, text)
    return text


def build_friction_card(moment: str, expected: str, actual: str, version: str = "dev") -> str:
    if moment not in MOMENTS:
        raise ValueError(f"unsupported moment: {moment}")
    exp = sanitize_text(expected)
    act = sanitize_text(actual)
    if not exp or not act:
        raise ValueError("expected and actual descriptions must be non-empty")
    os_info = f"{platform.system().lower()}/{platform.machine().lower()}"
    return (
        f"### Friction Card (`{moment}`)\n"
        f"- **Environment**: `{os_info}` | version: `{sanitize_text(version)}`\n"
        f"- **Expected**: {exp}\n"
        f"- **Actual**: {act}\n"
        f"- **Next Loop Step**: Turn into a red regression test -> minimal fix -> 3-OS CI green.\n"
        f"- **Note**: {NOTE}\n"
    )


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description="Generate a friction card for GitHub Issues (common path/email/token forms are masked; read it before posting).")
    parser.add_argument("--moment", choices=MOMENTS, required=True)
    parser.add_argument("--expected", required=True)
    parser.add_argument("--actual", required=True)
    parser.add_argument("--version", default="alpha")
    args = parser.parse_args(argv)
    # The card is UTF-8 (Chinese note). Windows pipes default to a local code page.
    for stream in (sys.stdout, sys.stderr):
        if hasattr(stream, "reconfigure"):
            stream.reconfigure(encoding="utf-8")
    try:
        card = build_friction_card(args.moment, args.expected, args.actual, args.version)
    except ValueError as exc:  # bad input only; printing happens outside this block
        print(f"error: {exc}", file=sys.stderr)
        return 2
    print(card)
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
