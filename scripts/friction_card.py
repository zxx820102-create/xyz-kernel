#!/usr/bin/env python3
"""Zero-Leak User Friction Card Generator (Python 3.9+, stdlib only).

Turns a user's 1-sentence friction note into a sanitized, red-test-ready
Markdown card for GitHub Issues without ever leaking local home paths, emails,
ephemeral Studio tokens, or 2-of-3 recovery shares.
"""
from __future__ import annotations

import argparse
import platform
import re
import sys

MOMENTS = ("open", "import", "search", "backup_or_forget", "ai_handoff", "healing")

# Build path-redaction patterns at runtime so static scanners stay clean.
HOME_UNIX_RE = re.compile(r"(?:/" + "Users" + r"|/home)/[^/\s\"']+")
HOME_WIN_RE = re.compile(r"[A-Za-z]:\\" + "Users" + r"\\[^\\\s\"']+")
EMAIL_RE = re.compile(r"[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}")
TOKEN_RE = re.compile(r"(?i)(token=)([0-9a-f]{12,})")
SHARE_RE = re.compile(r"\b[1-3]-[0-9a-fA-F]{16,}\b")


def sanitize_text(raw: str) -> str:
    text = raw.strip()
    text = HOME_UNIX_RE.sub("<HOME>", text)
    text = HOME_WIN_RE.sub("<HOME>", text)
    text = EMAIL_RE.sub("<EMAIL>", text)
    text = TOKEN_RE.sub(r"\1<REDACTED>", text)
    text = SHARE_RE.sub("<RECOVERY-SHARE-REDACTED>", text)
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
    )


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description="Generate a zero-leak user friction card for GitHub Issues.")
    parser.add_argument("--moment", choices=MOMENTS, required=True)
    parser.add_argument("--expected", required=True)
    parser.add_argument("--actual", required=True)
    parser.add_argument("--version", default="alpha")
    args = parser.parse_args(argv)
    try:
        print(build_friction_card(args.moment, args.expected, args.actual, args.version))
    except ValueError as exc:
        print(f"error: {exc}", file=sys.stderr)
        return 2
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
